//go:build darwin

package apple

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestLatinDescenderUsesGlyphInk checks that the descender is measured from
// the ink of g j p q y and cached per font.
func TestLatinDescenderUsesGlyphInk(t *testing.T) {
	for _, family := range []string{"Helvetica", "PingFang SC", "Times New Roman"} {
		f := Font(driver.Font{Family: family, Size: 16})
		if f == 0 {
			t.Errorf("%s: no font", family)
			continue
		}
		got := latinDescender(f)
		if got <= 0 {
			t.Errorf("%s: descender %v, want ink below the baseline", family, got)
		}
		if want := measureLatinDescender(f); got != want {
			t.Errorf("%s: cached descender %v, measured %v", family, got, want)
		}
		if again := latinDescender(f); again != got {
			t.Errorf("%s: second call %v, want %v", family, again, got)
		}
		Release(f)
	}
}

// TestUnderlineTakesDeepestRunDescender checks that an underline over a line
// in several fonts (Latin with a CJK fallback) takes the lowest top and the
// thickest line of the runs' fonts, measured by their g j p q y ink.
func TestUnderlineTakesDeepestRunDescender(t *testing.T) {
	const text = "中文 gypsy"
	st := driver.TextStyle{Font: driver.Font{Size: 20}, Color: driver.RGB(0), Decoration: driver.TextDecorationUnderline}
	p := TextEngine{}.Prepare(&driver.AttributedText{Text: text, Style: st})
	defer p.Release()
	l := p.Layout(driver.Size{Width: 200, Height: 40}).(*Layout)
	defer l.Release()
	lines, _, _ := l.placed()
	if len(lines) == 0 {
		t.Fatal("no laid out line")
	}
	line := lines[0]
	runs := ctLineGetGlyphRuns(line)
	n := cfArrayGetCount(runs)
	if n < 2 {
		t.Skip("the system font has no fallback run for this text")
	}
	wantTop, wantThick := math.Inf(-1), 0.0
	for k := range n {
		font := cfDictionaryGetValue(ctRunGetAttributes(cfArrayGetValueAtIndex(runs, k)), attrFont)
		if font == 0 {
			continue
		}
		thick := max(ctFontGetUnderlineThick(font), 1)
		top := st.UnderlineTop(-ctFontGetUnderlinePos(font)-thick/2, thick, latinDescender(font))
		wantTop = max(wantTop, top)
		wantThick = max(wantThick, thick)
	}
	d := decoration{underline: true, textStyle: st, thickness: 1}
	offset, thick := spanUnderline(line, 0, driver.UTF16Len(text), d)
	top := -offset - thick/2
	if math.Abs(top-wantTop) > 1e-9 || thick != wantThick {
		t.Errorf("underline top %v thickness %v, want top %v thickness %v", top, thick, wantTop, wantThick)
	}
}

// TestUnderlineClearsMixedFontDescenders checks that a lowered underline under
// text in several fonts sits below every descender and has no gap across the
// font change.
func TestUnderlineClearsMixedFontDescenders(t *testing.T) {
	st := driver.TextStyle{Font: driver.Font{Size: 24}, LineHeight: 44, Color: driver.RGB(0x0000ff),
		Decoration: driver.TextDecorationUnderline, DecorationColor: driver.RGB(0xff0000)}
	img, _ := render(t, &driver.AttributedText{Text: "中文 gypsy", Style: st}, driver.Size{Width: 180, Height: 56})
	bottomBlue, topRed := -1, img.Rect.Max.Y
	minX, maxX := img.Rect.Max.X, -1
	hasRed := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R > 180 && c.G < 120 && c.B < 120
	}
	for y := 0; y < img.Rect.Max.Y; y++ {
		for x := 0; x < img.Rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.B > 180 && c.R < 120 && c.G < 120 {
				bottomBlue = max(bottomBlue, y)
			}
			if hasRed(x, y) {
				topRed = min(topRed, y)
				minX, maxX = min(minX, x), max(maxX, x)
			}
		}
	}
	if bottomBlue < 0 || topRed == img.Rect.Max.Y {
		t.Fatalf("no blue glyphs (%d) or red underline (%d)", bottomBlue, topRed)
	}
	if topRed <= bottomBlue+1 {
		t.Fatalf("blue glyphs end at row %d, red underline starts at row %d", bottomBlue, topRed)
	}
	if maxX <= minX {
		t.Fatal("underline has no width")
	}
	for x := minX; x <= maxX; x++ {
		found := false
		for y := topRed; y < img.Rect.Max.Y && y <= topRed+6; y++ {
			if hasRed(x, y) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("underline has a gap at column %d of %d..%d", x, minX, maxX)
		}
	}
}
