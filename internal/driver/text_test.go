package driver

import (
	"slices"
	"testing"
)

func TestDecorationDashes(t *testing.T) {
	for _, w := range []float64{1, 5, 6, 7, 8, 9, 10, 12, 13, 17, 139, 140, 250.5} {
		d, g := DecorationDashes(w, 1)
		if w <= 6 {
			if d != w || g != 0 {
				t.Errorf("width %v: expected a solid stroke, got %v + %v", w, d, g)
			}
			continue
		}
		if d != 3 || g <= 0 {
			t.Fatalf("width %v: dash=%v gap=%v", w, d, g)
		}
		n := int((w+g)/(d+g) + 0.5)
		if diff := float64(n)*d + float64(n-1)*g - w; diff < -1e-7 || diff > 1e-7 {
			t.Errorf("width %v ended %v points off", w, diff)
		}
	}
}
func TestDecorationStrokes(t *testing.T) {
	type piece struct {
		key         int
		left, right float64
	}
	strokes := func(pieces []piece) [][3]float64 {
		var out [][3]float64
		DecorationStrokes(pieces,
			func(p piece) (int, float64, float64) { return p.key, p.left, p.right },
			func(run []piece, left, right float64) { out = append(out, [3]float64{float64(len(run)), left, right}) })
		return out
	}
	check := func(name string, pieces []piece, want [][3]float64) {
		t.Helper()
		got := strokes(pieces)
		if !slices.EqualFunc(got, want, func(a, b [3]float64) bool { return a == b }) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	// Span 1 in two fonts, span 2, then span 1 again past a gap (on
	// the other side of a right-to-left word) in two runs a rounding
	// apart.
	check("pieces", []piece{{1, 0, 20}, {1, 20, 35.5}, {2, 35.5, 50}, {1, 60, 70}, {1, 70.2, 80}},
		[][3]float64{{2, 0, 35.5}, {1, 35.5, 50}, {2, 60, 80}})
	// Right to left: the runs come from the right.
	check("right to left", []piece{{1, 30, 50}, {1, 10, 30}, {1, 0, 9}},
		[][3]float64{{2, 10, 50}, {1, 0, 9}})
	check("empty", nil, nil)
}

func TestUnderlineTop(t *testing.T) {
	style := TextStyle{}
	if got := style.UnderlineTop(1, 1, 4); got != 5 {
		t.Errorf("top=%v, want 5", got)
	}
	if got := style.UnderlineTop(8, 1, 4); got != 8 {
		t.Errorf("low underline moved up to %v", got)
	}
	style.UnderlineOffset = Pt(-1)
	if got := style.UnderlineTop(1, 2, 5); got != -1 {
		t.Errorf("explicit offset moved to %v", got)
	}
}

func TestTextBackgroundVerticalBounds(t *testing.T) {
	for _, tc := range []struct {
		name        string
		top, bottom Length
		wantTop     Points
		wantBottom  Points
	}{
		{name: "full", wantBottom: 20},
		{name: "mixed", top: Pct(60), bottom: Pt(2), wantTop: 12, wantBottom: 18},
		{name: "negative", top: Pt(-2), bottom: Pct(-10), wantBottom: 20},
		{name: "overlap", top: Pct(60), bottom: Pct(40), wantTop: 12, wantBottom: 12},
		{name: "outside", top: Pt(25), bottom: Pct(110), wantTop: 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bg := TextBackground{Top: tc.top, Bottom: tc.bottom}
			top, bottom := bg.VerticalBounds(20)
			if top != tc.wantTop || bottom != tc.wantBottom {
				t.Errorf("bounds = (%v, %v), want (%v, %v)", top, bottom, tc.wantTop, tc.wantBottom)
			}
		})
	}
}

func TestKeepAllLanguageAndWords(t *testing.T) {
	for _, tc := range []struct {
		lang string
		keep bool
		want string
	}{
		{"", false, ""},
		{"en-US", false, "en-US"},
		{"ja", false, "ja"},
		{"zh-Hans", false, "zh-Hans"},
		{"kok", false, "kok"},
		{"ko", true, "ko-u-lw-keepall"},
		{"KO", true, "KO-u-lw-keepall"},
		{"ko-KR", true, "ko-KR-u-lw-keepall"},
		{"ko_KR", true, "ko-KR-u-lw-keepall"},
		{"ko-Kore-KR", true, "ko-Kore-KR-u-lw-keepall"},
		{"ko-u-ca-gregory", true, "ko-u-ca-gregory-lw-keepall"},
		{"ko-u-lw-normal", true, "ko-u-lw-normal"},
		{"ko-x-custom", true, "ko-u-lw-keepall-x-custom"},
		{"ko-KR-t-en-x-custom", true, "ko-KR-t-en-u-lw-keepall-x-custom"},
	} {
		if got := KeepAllWords(tc.lang); got != tc.keep {
			t.Errorf("KeepAllWords(%q) = %v, want %v", tc.lang, got, tc.keep)
		}
		if got := KeepAllLanguage(tc.lang); got != tc.want {
			t.Errorf("KeepAllLanguage(%q) = %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestKeepAllWordRanges(t *testing.T) {
	words := func(s string) []string {
		var out []string
		for _, r := range KeepAllWordRanges(s) {
			out = append(out, s[r[0]:r[1]])
		}
		return out
	}
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"hello world", nil},
		{"가", nil},
		{"안녕하세요 반갑습니다 세계입니다", []string{"안녕하세요", "반갑습니다", "세계입니다"}},
		{"NSGo에서 100원입니다", []string{"NSGo에서", "100원입니다"}},
		{"안녕, 세계!", []string{"안녕", "세계"}},
		{"한글-테스트", []string{"한글", "테스트"}},
		{"한국어" + string(AttachmentRune) + "테스트", []string{"한국어", "테스트"}},
	} {
		if got := words(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("KeepAllWordRanges(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
