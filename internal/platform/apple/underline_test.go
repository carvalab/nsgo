//go:build darwin

package apple

import (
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
