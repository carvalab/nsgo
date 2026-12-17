package driver

import (
	"strings"
	"unicode"
)

// CleanShortDatePattern returns pattern, an ICU / CLDR date pattern, trimmed,
// or "" when it is empty, longer than 63 bytes or has a control character.
func CleanShortDatePattern(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || len(pattern) > 63 {
		return ""
	}
	for _, r := range pattern {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return pattern
}

// WindowsShortDatePattern converts a Windows date picture (LOCALE_SSHORTDATE's
// "M/d/yyyy", "dd.MM.yyyy") to an ICU / CLDR date pattern ("M/d/y", "dd.MM.y"):
// d, dd, M to MMMM and ddd / dddd (the weekday: EEE / EEEE) as they are, yy
// its last two digits and y, yyyy (or more) the year (y), g / gg the era (G),
// text in single quotes literal (two single quotes make one), and letters outside quotes
// quoted, as ICU reads them as fields. "" for what CleanShortDatePattern
// refuses.
func WindowsShortDatePattern(picture string) string {
	var out, literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			out.WriteByte('\'')
			out.WriteString(strings.ReplaceAll(literal.String(), "'", "''"))
			out.WriteByte('\'')
			literal.Reset()
		}
	}
	chars := []rune(picture)
	for i := 0; i < len(chars); {
		c := chars[i]
		run := 1
		for i+run < len(chars) && chars[i+run] == c {
			run++
		}
		switch {
		case c == '\'' && i+1 < len(chars) && chars[i+1] == '\'':
			// '' outside quotes is a quote.
			literal.WriteByte('\'')
			i += 2
			continue
		case c == '\'':
			// Quoted text, to the next lone quote; '' a quote.
			j := i + 1
			for j < len(chars) {
				if chars[j] == '\'' {
					if j+1 < len(chars) && chars[j+1] == '\'' {
						literal.WriteByte('\'')
						j += 2
						continue
					}
					break
				}
				literal.WriteRune(chars[j])
				j++
			}
			i = j + 1
			continue
		case c == 'd' || c == 'M' || c == 'y' || c == 'g':
			flush()
			switch {
			case c == 'd' && (run == 1 || run == 2):
				out.WriteString(strings.Repeat("d", run))
			case c == 'd' && run == 3:
				out.WriteString("EEE")
			case c == 'd':
				out.WriteString("EEEE")
			case c == 'M':
				out.WriteString(strings.Repeat("M", min(run, 4)))
			case c == 'y' && run == 2:
				out.WriteString("yy")
			case c == 'y':
				// Windows' single y, the last digit, and yyyy are one year to ICU.
				out.WriteString("y")
			default:
				out.WriteString("G")
			}
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			literal.WriteString(strings.Repeat(string(c), run))
		default:
			flush()
			out.WriteString(strings.Repeat(string(c), run))
		}
		i += run
	}
	flush()
	return CleanShortDatePattern(out.String())
}
