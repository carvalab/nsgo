package android

import (
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// argb is c as Java's int, which DynamicColors.java writes.
func argb(c driver.Color) uint32 { return uint32(c)>>8 | uint32(c)<<24 }

func TestReadDynamicColorsRoles(t *testing.T) {
	var w writer
	w.byte(dynamicColorsRoles)
	for i := range 2 * schemeRoles {
		w.u32(argb(driver.RGB(uint32(0x101010 + i))))
	}
	r := reader{w.buf}
	got := readDynamicColors(&r)
	if got == nil {
		t.Fatal("no dynamic colors")
	}
	if got.Light.Primary != driver.RGB(0x101010) || got.Light.OutlineVariant != driver.RGB(0x101010+schemeRoles-1) ||
		got.Dark.Primary != driver.RGB(0x101010+schemeRoles) || got.Dark.OutlineVariant != driver.RGB(0x101010+2*schemeRoles-1) {
		t.Fatalf("roles %+v", got)
	}
	if len(r.buf) != 0 {
		t.Fatalf("%d bytes left over", len(r.buf))
	}
	// Each role takes one color of its own, in ColorScheme's order.
	if n := reflect.TypeFor[driver.ColorScheme]().NumField(); n != schemeRoles {
		t.Fatalf("ColorScheme has %d roles, the protocol %d", n, schemeRoles)
	}
	scheme := reflect.ValueOf(got.Light)
	for i := range schemeRoles {
		if c := scheme.Field(i).Interface().(driver.Color); c != driver.RGB(uint32(0x101010+i)) {
			t.Fatalf("%s = %08x, want role %d's", scheme.Type().Field(i).Name, c, i)
		}
	}
}

func TestReadDynamicColorsNone(t *testing.T) {
	for _, tail := range [][]byte{nil, {dynamicColorsNone}, {dynamicColorsRoles, 1, 2}, {dynamicColorsPalettes}, {9}} {
		r := reader{tail}
		if got := readDynamicColors(&r); got != nil {
			t.Errorf("tail %v: %+v, want none", tail, got)
		}
	}
}

// Android 12 and 13 give the palettes: the roles are their shades at Material's tones, or the nearest shade at the tone's lightness.
func TestReadDynamicColorsPalettes(t *testing.T) {
	var palettes [5]tonalPalette
	var w writer
	w.byte(dynamicColorsPalettes)
	for i := range palettes {
		for j, shade := range paletteShades {
			// A gray of the shade's tone, tinted by the palette.
			v := uint32(math.Round(255 * float64(1000-shade) / 1000))
			palettes[i][j] = driver.RGB(v<<16 | v<<8 | min(v+uint32(i), 255))
			w.u32(argb(palettes[i][j]))
		}
	}
	r := reader{w.buf}
	got := readDynamicColors(&r)
	if got == nil {
		t.Fatal("no dynamic colors")
	}
	accent1, accent2, neutral1 := palettes[0], palettes[1], palettes[3]
	if got.Light.Primary != accent1[8] || got.Light.OnPrimary != accent1[0] || got.Dark.Primary != accent1[4] ||
		got.Light.SecondaryContainer != accent2[3] || got.Light.OnSurface != neutral1[11] {
		t.Fatalf("light %+v, dark %+v do not take the palettes' shades", got.Light, got.Dark)
	}
	// Between shades the tone keeps the order of lightness.
	if !(lightness(got.Light.SurfaceContainerLow) > lightness(got.Light.SurfaceContainer) &&
		lightness(got.Light.SurfaceContainer) > lightness(got.Light.SurfaceContainerHigh) &&
		lightness(got.Dark.SurfaceContainerLow) < lightness(got.Dark.SurfaceContainerHigh)) {
		t.Fatalf("surface containers out of order: light %+v, dark %+v", got.Light, got.Dark)
	}
}

func TestLab(t *testing.T) {
	for _, c := range []driver.Color{driver.RGB(0x6750a4), driver.RGB(0x1d1b20), driver.RGB(0xffffff), driver.RGB(0x000000), driver.RGB(0xf7f2fa)} {
		if got := fromLab(toLab(c)); got != c {
			t.Errorf("%08x through CIELAB = %08x", c, got)
		}
		if l, _, _ := toLab(c); math.Abs(l-lightness(c)) > 1e-9 {
			t.Errorf("%08x: L* %v, want %v", c, l, lightness(c))
		}
	}
}

// A tone between two shades takes their hue at its own lightness.
func TestToneBetweenShades(t *testing.T) {
	var p tonalPalette
	for i, shade := range paletteShades {
		p[i] = fromLab(100-float64(shade)/10, 4, -8)
	}
	for _, tone := range []float64{98, 96, 94, 92, 87, 24, 22, 17, 12, 6, 4} {
		l, a, b := toLab(p.tone(tone))
		// Near white the shades themselves lose their hue to sRGB's gamut.
		if math.Abs(l-tone) > 0.5 || tone < 95 && (math.Abs(a-4) > 1 || math.Abs(b+8) > 1) {
			t.Errorf("tone %v = L* %.1f a* %.1f b* %.1f", tone, l, a, b)
		}
	}
	if p.tone(40) != p[8] || p.tone(100) != p[0] || p.tone(0) != p[12] {
		t.Error("a shade's own tone is not the shade")
	}
}

// lightness is c's CIELAB L*.
func lightness(c driver.Color) float64 {
	r, g, b, _ := c.Components()
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	y := 0.2126729*lin(r) + 0.7151522*lin(g) + 0.0721750*lin(b)
	if y > 216.0/24389 {
		return 116*math.Cbrt(y) - 16
	}
	return 24389.0 / 27 * y
}

// The runtime writes the roles in ColorScheme's order, after the seventh capability byte, with Protocol.java's kinds.
func TestDynamicColorsJavaMatches(t *testing.T) {
	protocol, err := os.ReadFile("java/dev/oneo/nsgo/Protocol.java")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		want int
	}{{"DYNAMIC_COLORS_NONE", dynamicColorsNone}, {"DYNAMIC_COLORS_ROLES", dynamicColorsRoles}, {"DYNAMIC_COLORS_PALETTES", dynamicColorsPalettes}} {
		m := regexp.MustCompile(`static final int ` + c.name + ` = (\d+);`).FindSubmatch(protocol)
		if m == nil || string(m[1]) != strconv.Itoa(c.want) {
			t.Fatalf("Protocol.java's %s is %q, Go has %d", c.name, m, c.want)
		}
	}
	java, err := os.ReadFile("java/dev/oneo/nsgo/DynamicColors.java")
	if err != nil {
		t.Fatal(err)
	}
	scheme := reflect.TypeFor[driver.ColorScheme]()
	for _, appearance := range []string{"LIGHT", "DARK"} {
		block := regexp.MustCompile(`(?s)int\[\] ` + appearance + ` = \{(.*?)\};`).FindSubmatch(java)
		if block == nil {
			t.Fatalf("DynamicColors.java has no %s roles", appearance)
		}
		suffix := "_" + strings.ToLower(appearance)
		names := regexp.MustCompile(`android\.R\.color\.system_(\w+)`).FindAllSubmatch(block[1], -1)
		if len(names) != scheme.NumField() {
			t.Fatalf("%s has %d roles, ColorScheme %d", appearance, len(names), scheme.NumField())
		}
		for i, m := range names {
			if want := snake(scheme.Field(i).Name) + suffix; string(m[1]) != want {
				t.Fatalf("%s role %d is %s, ColorScheme's is %s", appearance, i, m[1], want)
			}
		}
	}
	palettes := regexp.MustCompile(`android\.R\.color\.system_(accent|neutral)\d_\d+`).FindAll(java, -1)
	if len(palettes) != 5*len(paletteShades) {
		t.Fatalf("DynamicColors.java writes %d palette shades, Go reads %d", len(palettes), 5*len(paletteShades))
	}
	view, err := os.ReadFile("java/dev/oneo/nsgo/NsgoView.java")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`d\.writeByte\(Protocol\.CAP_FOLDER_WRITE[^)]*\);\s*DynamicColors\.write\(getContext\(\), d\);\s*Protocol\.writeString\(d, first\.shortDatePattern\(formatLocale\)\);`).Match(view) {
		t.Fatal("NsgoView.java must write dynamic colors then the short date after the seventh capability byte")
	}
}

// snake is a Go field's name as Android's color names write it: SurfaceContainerLow is surface_container_low.
func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Dynamic colors and the short date follow the seventh capability byte. Earlier runtimes report neither.
func TestReadEnvironmentDynamicColors(t *testing.T) {
	payload := func(tail ...byte) []byte {
		var w writer
		writeBaseEnvironment(&w, "en-US")
		w.byte(1)    // first day of the week
		w.str("h23") // hour cycle, measurement system, temperature unit, region
		w.str("metric")
		w.str("celsius")
		w.str("US")
		w.byte(0) // third capability byte
		w.byte(0) // no display
		w.str("") // opened URL
		w.byte(0) // fourth
		w.byte(0) // fifth
		w.byte(0) // interface orientation
		w.byte(0) // accessibility
		w.byte(0) // other audio
		w.byte(0) // sixth
		w.byte(capFolderWrite)
		w.buf = append(w.buf, tail...)
		return w.buf
	}
	r := reader{payload()}
	if env := readEnvironment(&r); env.DynamicColors != nil {
		t.Fatalf("a runtime without dynamic colors reported %+v", env.DynamicColors)
	}
	var roles writer
	roles.byte(dynamicColorsRoles)
	for i := range 2 * schemeRoles {
		roles.u32(argb(driver.RGB(uint32(0x203040 + i))))
	}
	r = reader{payload(roles.buf...)}
	env := readEnvironment(&r)
	if env.DynamicColors == nil || env.DynamicColors.Light.Primary != driver.RGB(0x203040) || env.DynamicColors.Dark.OutlineVariant != driver.RGB(0x203040+2*schemeRoles-1) {
		t.Fatalf("dynamic colors %+v", env.DynamicColors)
	}
	if env.AccentColor != env.DynamicColors.Light.Primary || env.LocaleSettings.ShortDatePattern != "" {
		t.Fatal("incorrect accent or date pattern for an older runtime")
	}
	for _, tc := range []struct{ pattern, want string }{
		{"dd.MM.y", "dd.MM.y"},
		{"dd\nMM", ""},
		{strings.Repeat("d", 64), ""},
	} {
		var roles writer
		roles.byte(dynamicColorsRoles)
		for i := range 2 * schemeRoles {
			roles.u32(argb(driver.RGB(uint32(0x203040 + i))))
		}
		roles.str(tc.pattern)
		r = reader{roles.buf}
		env = driver.Environment{Dark: true}
		readEnvironmentAppearance(&r, &env)
		if env.AccentColor != driver.RGB(0x203040+schemeRoles) || env.LocaleSettings.ShortDatePattern != tc.want || len(r.buf) != 0 {
			t.Fatalf("pattern %q: dark accent = %v, date = %q, remaining bytes = %d", tc.pattern, env.AccentColor, env.LocaleSettings.ShortDatePattern, len(r.buf))
		}
	}
}
