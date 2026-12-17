package richeditor

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultMatchClass and DefaultActiveMatchClass are the decorations' classes when SearchOptions leaves them empty.
const (
	DefaultMatchClass       = "bg-amber-400/30"
	DefaultActiveMatchClass = "bg-amber-400/70"
)

// SearchOptions gives the inline classes of a match and the selected match, defaulting to DefaultMatchClass and DefaultActiveMatchClass.
type SearchOptions struct {
	MatchClass, ActiveMatchClass string
}

// SearchQuery matches literal text unless Regexp is set. Replace expands $& (the match), $1..$9 (a regular expression's groups) and $$ (a dollar sign).
type SearchQuery struct {
	Text, Replace                    string
	CaseSensitive, WholeWord, Regexp bool
	// Literal reads Text and Replace as written: \n, \r, \t and \\ are not the characters they stand for.
	Literal bool
}

// SearchRange is a half-open range of document positions, in UTF-16 units.
type SearchRange struct{ From, To int }

// SearchState is the search plugin's read-only field. Matches are non-overlapping and in document order. Err reports an invalid regular expression.
type SearchState struct {
	Query   SearchQuery
	Range   *SearchRange
	Matches []SearchRange
	Err     error

	re       *regexp.Regexp
	captures []searchCapture
}

type searchCapture struct {
	text    string
	indices []int
}

type searchMeta struct{}

// SetSearchState sets the query on tr. A nil scope searches the whole document. An empty query clears the highlights.
func SetSearchState(tr *Transaction, q SearchQuery, scope *SearchRange) *Transaction {
	if scope != nil {
		copyRange := *scope
		scope = &copyRange
	}
	return tr.SetMeta(searchMeta{}, &SearchState{Query: q, Range: scope})
}

// SearchStateOf returns nil when the search plugin is absent.
func SearchStateOf(s *State) *SearchState {
	st, _ := s.PluginState("search").(*SearchState)
	return st
}

// Search highlights matches across adjacent text nodes, stopping at inline leaves and block boundaries. Add the plugin to SessionConfig.Plugins.
func Search(o SearchOptions) *Plugin {
	if o.MatchClass == "" {
		o.MatchClass = DefaultMatchClass
	}
	if o.ActiveMatchClass == "" {
		o.ActiveMatchClass = DefaultActiveMatchClass
	}
	return &Plugin{
		Key:  "search",
		Init: func(*State) any { return &SearchState{} },
		Apply: func(tr *Transaction, value any, _, next *State) any {
			prev := value.(*SearchState)
			change, _ := tr.Meta(searchMeta{}).(*SearchState)
			if change == nil && (!tr.DocChanged() || prev.Query.Text == "" && prev.Range == nil) {
				return prev
			}
			var st SearchState
			if change != nil {
				st = *change
				if q := st.Query; q.Text != "" {
					expr := q.Text
					if !q.Regexp {
						if !q.Literal {
							expr = unquote(expr)
						}
						// Lines end with '\n' only: a pasted "\r\n" still finds the line breaks it was copied from.
						expr = strings.ReplaceAll(expr, "\r\n", "\n")
						expr = strings.ReplaceAll(expr, "\r", "\n")
						expr = regexp.QuoteMeta(expr)
					}
					if !q.CaseSensitive {
						expr = "(?i)" + expr
					}
					st.re, st.Err = regexp.Compile("(?m)" + expr)
				}
			} else {
				st.Query, st.re, st.Err = prev.Query, prev.re, prev.Err
				if r := prev.Range; r != nil {
					st.Range = &SearchRange{tr.Mapping.Map(r.From, -1), tr.Mapping.Map(r.To, 1)}
				}
			}
			if st.re != nil {
				st.scan(next.Doc)
			}
			return &st
		},
		Decorations: func(s *State) []Decoration {
			st := SearchStateOf(s)
			if st == nil || len(st.Matches) == 0 {
				return nil
			}
			out := make([]Decoration, 0, len(st.Matches))
			for _, m := range st.Matches {
				class := o.MatchClass
				if m.From == s.Selection.From() && m.To == s.Selection.To() {
					class = o.ActiveMatchClass
				}
				if class != "" && m.From < m.To {
					out = append(out, Decoration{From: m.From, To: m.To, Class: class})
				}
			}
			return out
		},
	}
}

func (st *SearchState) scan(doc *Node) {
	doc.Descendants(func(n *Node, pos int, _ *Node, _ int) bool {
		if !n.IsTextblock() {
			return true
		}
		var text strings.Builder
		start := pos + 1
		for _, child := range n.Content.Content {
			if child.IsText() {
				text.WriteString(child.Text)
				continue
			}
			st.scanRun(text.String(), start)
			start += utf16Len(text.String()) + child.NodeSize()
			text.Reset()
		}
		st.scanRun(text.String(), start)
		return false
	})
}

// unquote reads \n, \r, \t and \\ as the characters they stand for.
func unquote(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			out.WriteByte(text[i])
			continue
		}
		if i+1 >= len(text) {
			out.WriteByte('\\')
			break
		}
		switch text[i+1] {
		case 'n':
			out.WriteByte('\n')
			i++
		case 'r':
			out.WriteByte('\r')
			i++
		case 't':
			out.WriteByte('\t')
			i++
		case '\\':
			out.WriteByte('\\')
			i++
		default:
			out.WriteByte('\\')
		}
	}
	return out.String()
}

// expandReplacement expands $&, $1..$9 and $$ in replace from groups, as
// prosemirror-search's parseReplacement does, one digit for a group.
func expandReplacement(replace string, groups []string) string {
	var out strings.Builder
	for i := 0; i < len(replace); {
		if replace[i] == '$' && i+1 < len(replace) {
			switch c := replace[i+1]; {
			case c == '$':
				out.WriteByte('$')
				i += 2
				continue
			case c == '&':
				if len(groups) > 0 {
					out.WriteString(groups[0])
				}
				i += 2
				continue
			case c >= '1' && c <= '9':
				n := int(c - '0')
				if n < len(groups) {
					out.WriteString(groups[n])
					i += 2
					continue
				}
			}
		}
		_, size := utf8.DecodeRuneInString(replace[i:])
		if size == 0 {
			size = 1
		}
		out.WriteString(replace[i : i+size])
		i += size
	}
	return out.String()
}

func (c searchCapture) groups() []string {
	groups := make([]string, 1+(len(c.indices)-2)/2)
	groups[0] = c.text[c.indices[0]:c.indices[1]]
	for i := 2; i < len(c.indices); i += 2 {
		if c.indices[i] >= 0 {
			groups[1+(i-2)/2] = c.text[c.indices[i]:c.indices[i+1]]
		}
	}
	return groups
}

// isWholeWord says a match starts and ends at a word boundary where its ends are word characters.
func isWholeWord(text string, start, end int) bool {
	matched := text[start:end]
	if matched == "" {
		return true
	}
	left, right := true, true
	if start > 0 {
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		first, _ := utf8.DecodeRuneInString(matched)
		left = !isWord(before) || !isWord(first)
	}
	if end < len(text) {
		after, _ := utf8.DecodeRuneInString(text[end:])
		last, _ := utf8.DecodeLastRuneInString(matched)
		right = !isWord(after) || !isWord(last)
	}
	return left && right
}

// isWord matches Unicode alphanumerics and '_', as NSH's is_word does.
func isWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Other_Alphabetic, r)
}

func (st *SearchState) scanRun(text string, start int) {
	if text == "" {
		return
	}
	// Start the scan inside the scope so an earlier match cannot hide one overlapping the boundary. Keep the surrounding text for whole-word checks.
	left, right := 0, len(text)
	if r := st.Range; r != nil {
		if r.To < start || r.From > r.To || r.From > start+utf16Len(text) {
			return
		}
		left, right = byteAt(text, r.From-start), byteAt(text, r.To-start)
		start += utf16Len(text[:left])
	}
	run := text[left:right]
	// Advance through each byte once to translate regexp offsets to document positions.
	prev := 0
	for _, m := range st.re.FindAllStringSubmatchIndex(run, -1) {
		from := start + utf16Len(run[prev:m[0]])
		to := from + utf16Len(run[m[0]:m[1]])
		start, prev = to, m[1]
		if scope := st.Range; scope != nil && (from < scope.From || to > scope.To) {
			continue
		}
		if st.Query.WholeWord && !isWholeWord(text, left+m[0], left+m[1]) {
			continue
		}
		st.Matches = append(st.Matches, SearchRange{from, to})
		st.captures = append(st.captures, searchCapture{run, m})
	}
}

// FindNext and FindPrev select the next or previous match, wrapping at the ends.
var (
	FindNext = findMatch(false)
	FindPrev = findMatch(true)
)

func findMatch(backward bool) Command {
	return func(s *State, dispatch func(*Transaction)) bool {
		st := SearchStateOf(s)
		if st == nil || len(st.Matches) == 0 {
			return false
		}
		n := len(st.Matches)
		var i int
		if backward {
			i = sort.Search(n, func(i int) bool {
				m := st.Matches[i]
				return m.To > s.Selection.From() || m.From == s.Selection.From()
			}) - 1
			if i < 0 {
				i = n - 1
			}
		} else {
			i = sort.Search(n, func(i int) bool {
				m := st.Matches[i]
				return m.From >= s.Selection.To() && m.To > s.Selection.To()
			})
			if i == n {
				i = 0
			}
		}
		if dispatch != nil {
			m := st.Matches[i]
			dispatch(s.Tr().SetSelection(TextSelectionAt(s.Doc, m.From, m.To)).ScrollIntoView())
		}
		return true
	}
}

// ReplaceCurrent changes only an exact selected match and selects its replacement. ReplaceAll changes every match in one undo step.
var (
	ReplaceCurrent = replaceMatches(false)
	ReplaceAll     = replaceMatches(true)
)

func replaceMatches(all bool) Command {
	return func(s *State, dispatch func(*Transaction)) bool {
		st := SearchStateOf(s)
		if st == nil || len(st.Matches) == 0 {
			return false
		}
		lo, hi := 0, len(st.Matches)
		if !all {
			lo = sort.Search(hi, func(i int) bool { return st.Matches[i].From >= s.Selection.From() })
			if lo == hi || st.Matches[lo] != (SearchRange{s.Selection.From(), s.Selection.To()}) {
				return false
			}
			hi = lo + 1
		}
		if dispatch == nil {
			return true
		}
		tr := CloseHistory(s.Tr())
		// Later edits leave every earlier position valid, including a match split by formatting marks.
		for i := hi - 1; i >= lo; i-- {
			m := st.Matches[i]
			replacement := st.Query.Replace
			if !st.Query.Literal {
				replacement = unquote(replacement)
			}
			replacement = expandReplacement(replacement, st.captures[i].groups())
			if replacement == "" {
				tr.Delete(m.From, m.To)
			} else {
				start := s.Doc.Resolve(m.From)
				marks := start.MarksAcross(s.Doc.Resolve(m.To))
				if m.From == m.To {
					marks = start.MarksHere()
				}
				tr.ReplaceWith(m.From, m.To, s.Schema.Text(replacement, marks...))
			}
			if tr.Err != nil {
				return false
			}
			if !all {
				tr.SetSelection(TextSelectionAt(tr.Doc, m.From, m.From+utf16Len(replacement))).ScrollIntoView()
			}
		}
		dispatch(tr)
		return true
	}
}
