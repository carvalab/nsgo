package driver

import (
	"strings"
	"testing"
)

func TestWindowsDatePicturesReadAsICUPatterns(t *testing.T) {
	for _, tc := range []struct{ picture, pattern string }{
		{"M/d/yyyy", "M/d/y"},
		{"dd.MM.yyyy", "dd.MM.y"},
		{"dd/MM/yy", "dd/MM/yy"},
		{"yyyy-MM-dd", "y-MM-dd"},
		{"yyyy/M/d", "y/M/d"},
		{"d-MMM-yy", "d-MMM-yy"},
		{"dddd, MMMM d, yyyy", "EEEE, MMMM d, y"},
		{"dddd, d MMMM yyyy", "EEEE, d MMMM y"},
		{"ddd d MMMMM y", "EEE d MMMM y"},
		{"dddd ddd dd d", "EEEE EEE dd d"},
		{"d dd ddd dddd ddddd", "d dd EEE EEEE EEEE"},
		{"yyyy. MM. dd.", "y. MM. dd."},
		{"gg yyyy/MM/dd", "G y/MM/dd"},
		{"g gg ggg", "G G G"},
		{"y yy yyy yyyy yyyyy", "y yy y y y"},
		{"M MM MMM MMMM MMMMM", "M MM MMM MMMM MMMM"},
		// Quoted text stays literal; '' is a quote.
		{"d' de 'MMMM' de 'yyyy", "d' de 'MMMM' de 'y"},
		{"yyyy'年'M'月'd'日'", "y'年'M'月'd'日'"},
		{"dd 'o''clock' MM", "dd 'o''clock' MM"},
		{"d 'day''s yyyy' MMMM", "d 'day''s yyyy' MMMM"},
		{"d''MM", "d''''MM"},
		{"y 'y' d", "y 'y' d"},
		// Letters that are not Windows fields are quoted for ICU.
		{"dd h MM", "dd 'h' MM"},
		{"yyyy 'de' MMMM", "y 'de' MMMM"},
		// Non-ASCII text needs no quotes in ICU.
		{"yyyy年M月d日", "y年M月d日"},
		// Refused: empty, over 63 bytes, or a control character.
		{"", ""},
		{"   ", ""},
		{"d\nM", ""},
		{"d\x00M", ""},
		{strings.Repeat("-", 64), ""},
		{strings.Repeat("a", 62), ""},
		{strings.Repeat("a", 61), "'" + strings.Repeat("a", 61) + "'"},
	} {
		if got := WindowsShortDatePattern(tc.picture); got != tc.pattern {
			t.Errorf("WindowsShortDatePattern(%q) = %q, want %q", tc.picture, got, tc.pattern)
		}
	}
}

func TestCleanShortDatePattern(t *testing.T) {
	if got := CleanShortDatePattern("  y-MM-dd "); got != "y-MM-dd" {
		t.Errorf("trimmed = %q, want y-MM-dd", got)
	}
	if got := CleanShortDatePattern("y年M月d日"); got != "y年M月d日" {
		t.Errorf("non-ASCII = %q", got)
	}
	if got := CleanShortDatePattern(strings.Repeat("d", 63)); len(got) != 63 {
		t.Errorf("63 bytes = %q, want 63 bytes", got)
	}
	for _, bad := range []string{"", "  ", "d\nM", "d\x00M", "d\x7fM", "d\u0085M", strings.Repeat("d", 64), strings.Repeat("年", 22)} {
		if got := CleanShortDatePattern(bad); got != "" {
			t.Errorf("CleanShortDatePattern(%q) = %q, want \"\"", bad, got)
		}
	}
}
