package richeditor

import (
	"slices"
	"strconv"
	"testing"
)

func searchDecorations(s *State) []Decoration {
	for _, p := range s.Plugins {
		if p.Key == "search" {
			return p.Decorations(s)
		}
	}
	return nil
}

func TestSearchStepsAndDecoratesAcrossMarks(t *testing.T) {
	v := kitSession(t, SessionConfig{Markdown: "🚲 ca**fé** and CAFÉ\n\ncafé"}, Search(SearchOptions{MatchClass: "match", ActiveMatchClass: "active"}))
	if v.Can(FindNext) || v.Can(ReplaceAll) {
		t.Fatal("empty query enabled commands")
	}
	doc := v.State().Doc
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "café", Replace: "tea"}, nil))
	search := SearchStateOf(v.State())
	if got := searchDecorations(v.State()); len(got) != 3 || got[0].From != 4 || got[0].To != 8 || got[0].Class != "match" {
		t.Fatalf("decorations: %+v", got)
	}
	if !v.Can(FindNext) || v.State().Selection.From() != 1 {
		t.Fatal("Can moved the selection")
	}
	for _, step := range []struct {
		cmd   Command
		index int
	}{{FindNext, 0}, {FindPrev, 2}, {FindNext, 0}, {FindNext, 1}} {
		if !v.Run(step.cmd) {
			t.Fatal("no match")
		}
		if got := searchDecorations(v.State()); len(got) != 3 || got[step.index].Class != "active" {
			t.Fatalf("active %d: %+v", step.index, got)
		}
	}
	if SearchStateOf(v.State()) != search || v.State().Doc != doc || UndoDepth(v.State()) != 0 {
		t.Fatal("stepping changed the document, history or match index")
	}
	if !v.Run(ReplaceCurrent) || v.State().Selection.To()-v.State().Selection.From() != 3 || v.Text() != "🚲 café and tea\n\ncafé" {
		t.Fatalf("current: %q", v.Text())
	}
	if v.Run(ReplaceCurrent) {
		t.Fatal("replaced unrelated selection")
	}
	if !v.Run(ReplaceAll) || v.Text() != "🚲 tea and tea\n\ntea" || UndoDepth(v.State()) != 2 {
		t.Fatalf("all: %q depth %d", v.Text(), UndoDepth(v.State()))
	}
	if !v.Run(Undo) || v.Text() != "🚲 café and tea\n\ncafé" || !v.Run(Undo) || !v.State().Doc.Eq(doc) {
		t.Fatal("undo lost marks or grouped replacements")
	}
}

func TestSearchRangeAndBoundaries(t *testing.T) {
	v := kitSession(t, SessionConfig{Markdown: "red red red"}, Search(SearchOptions{}))
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "red", Replace: "blue"}, &SearchRange{From: 5, To: 8}))
	v.Dispatch(v.State().Tr().InsertText("🦊", 1, 1))
	if !v.Run(FindNext) || v.State().Selection.From() != 7 || !v.Run(ReplaceAll) || v.Text() != "🦊red blue red" {
		t.Fatalf("mapped range: %q", v.Text())
	}
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{}, nil))
	if v.Can(FindNext) || v.Can(ReplaceAll) {
		t.Fatal("clearing query retained matches")
	}
	v = kitSession(t, SessionConfig{HTML: "<p>red<br>blue</p><p>green</p>"}, Search(SearchOptions{}))
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "red.*blue|blue.*green", Regexp: true}, nil))
	if v.Can(FindNext) {
		t.Fatal("matched across a leaf or block")
	}
	v = kitSession(t, SessionConfig{Markdown: "aaa"}, Search(SearchOptions{}))
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "aa"}, &SearchRange{From: 2, To: 4}))
	if !v.Run(ReplaceAll) || v.Text() != "a" {
		t.Fatalf("overlapping match outside scope hid a match inside: %q", v.Text())
	}
}

func TestSearchQueryAndReplacement(t *testing.T) {
	v := kitSession(t, SessionConfig{Markdown: "**猫** 猫咪 Cat CAT c.t"}, Search(SearchOptions{MatchClass: "match"}))
	set := func(q SearchQuery) *SearchState {
		v.Dispatch(SetSearchState(v.State().Tr(), q, nil))
		return SearchStateOf(v.State())
	}
	if st := set(SearchQuery{Text: "[", Regexp: true}); st.Err == nil || v.Can(FindNext) {
		t.Fatal("invalid expression accepted")
	}
	if st := set(SearchQuery{Text: "c.t"}); len(st.Matches) != 1 {
		t.Fatal("plain query treated as regexp")
	}
	if st := set(SearchQuery{Text: "Cat", CaseSensitive: true}); len(st.Matches) != 1 {
		t.Fatal("case folded")
	}
	if st := set(SearchQuery{Text: "猫", WholeWord: true, Replace: "虎"}); len(st.Matches) != 1 || !v.Run(ReplaceAll) || v.State().Doc.Child(0).Child(0).Text != "虎" || len(v.State().Doc.Child(0).Child(0).Marks) != 1 {
		t.Fatalf("whole word or marks: %s", v.Markdown())
	}
	set(SearchQuery{Text: "(c)(at)", Regexp: true, Replace: "$2-$1"})
	if !v.Run(ReplaceAll) || v.Text() != "虎 猫咪 at-C AT-C c.t" {
		t.Fatalf("groups: %q", v.Text())
	}
	set(SearchQuery{Text: "^", Regexp: true, Replace: "Prefix "})
	if len(searchDecorations(v.State())) != 0 || !v.Run(ReplaceAll) || v.Text() != "Prefix 虎 猫咪 at-C AT-C c.t" {
		t.Fatalf("empty match: %q", v.Text())
	}
}

func searchParagraphSession(t *testing.T, text string, ext Extension) *Session {
	t.Helper()
	return kitSession(t, SessionConfig{
		JSON: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":` + strconv.Quote(text) + `}]}]}`,
	}, ext)
}

func TestSearchQueryErr(t *testing.T) {
	q := SearchQuery{}
	if q.Err() != nil || q.Valid() {
		t.Errorf("empty query: Err=%v Valid=%v", q.Err(), q.Valid())
	}
	q = SearchQuery{Text: "("}
	if q.Err() != nil || !q.Valid() {
		t.Errorf("plain query: Err=%v Valid=%v", q.Err(), q.Valid())
	}
	q = SearchQuery{Text: "(", Regexp: true}
	if q.Err() == nil || q.Valid() {
		t.Errorf("invalid regexp: Err=%v Valid=%v", q.Err(), q.Valid())
	}
	q = SearchQuery{Text: "a", Regexp: true}
	if q.Err() != nil || !q.Valid() {
		t.Errorf("valid regexp: Err=%v Valid=%v", q.Err(), q.Valid())
	}
}

func TestSearchQueryLiteralAndUnquote(t *testing.T) {
	p := Search(SearchOptions{})
	found := func(text string, q SearchQuery) int {
		v := searchParagraphSession(t, text, p)
		v.Dispatch(SetSearchState(v.State().Tr(), q, nil))
		return len(SearchStateOf(v.State()).Matches)
	}
	if got := found("a\nb", SearchQuery{Text: `a\nb`}); got != 1 {
		t.Errorf("\\n matched %d, want 1", got)
	}
	if got := found("a\nb", SearchQuery{Text: `a\nb`, Literal: true}); got != 0 {
		t.Errorf("literal \\n matched %d, want 0", got)
	}
	if got := found("a\nb", SearchQuery{Text: `a\rb`}); got != 1 {
		t.Errorf("\\r matched %d, want 1", got)
	}
	if got := found("a\nb", SearchQuery{Text: `a\rb`, Literal: true}); got != 0 {
		t.Errorf("literal \\r matched %d, want 0", got)
	}
	if got := found("a\tb", SearchQuery{Text: `a\tb`}); got != 1 {
		t.Errorf("\\t matched %d, want 1", got)
	}
	if got := found("a\tb", SearchQuery{Text: `a\tb`, Literal: true}); got != 0 {
		t.Errorf("literal \\t matched %d, want 0", got)
	}
	if got := found(`a\b`, SearchQuery{Text: `a\\b`}); got != 1 {
		t.Errorf("\\\\ matched %d, want 1", got)
	}
	if got := found(`a\b`, SearchQuery{Text: `a\\b`, Literal: true}); got != 0 {
		t.Errorf("literal \\\\ matched %d, want 0", got)
	}
	if got := found(`a\b`, SearchQuery{Text: `a\b`, Literal: true}); got != 1 {
		t.Errorf("literal query as written matched %d, want 1", got)
	}
	if got := found(`ab\`, SearchQuery{Text: `b\`}); got != 1 {
		t.Errorf("trailing backslash matched %d, want 1", got)
	}
	// A regular expression is not unquoted, so `\\t` is a backslash and a t.
	if got := found(`a\tb`, SearchQuery{Text: `\\t`, Regexp: true}); got != 1 {
		t.Errorf("regexp \\\\t matched %d, want 1", got)
	}
}

func TestSearchReplacementLiteralAndUnquote(t *testing.T) {
	p := Search(SearchOptions{})
	replace := func(literal bool) string {
		v := searchParagraphSession(t, "x", p)
		v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "x", Replace: `a\nb\rc\\d\`, Literal: literal}, nil))
		if !v.Run(ReplaceAll) {
			t.Fatal("replaceAll did not apply")
		}
		return v.State().Doc.TextContent()
	}
	if got, want := replace(false), "a\nb\rc\\d\\"; got != want {
		t.Errorf("replacement = %q, want %q", got, want)
	}
	if got, want := replace(true), `a\nb\rc\\d\`; got != want {
		t.Errorf("literal replacement = %q, want %q", got, want)
	}
}

func TestSearchReplacementExpansion(t *testing.T) {
	p := Search(SearchOptions{})
	run := func(text string, q SearchQuery) string {
		v := searchParagraphSession(t, text, p)
		v.Dispatch(SetSearchState(v.State().Tr(), q, nil))
		if !v.Run(ReplaceAll) {
			t.Fatal("replaceAll did not apply")
		}
		return v.State().Doc.TextContent()
	}
	q := SearchQuery{Text: `([a-z])(\d+)`, Regexp: true, Replace: `$2-$1 [$&] $$ $9`}
	if got, want := run("a1 b22", q), "1-a [a1] $ $9 22-b [b22] $ $9"; got != want {
		t.Errorf("regexp expansion = %q, want %q", got, want)
	}
	q = SearchQuery{Text: `aa`, Replace: `<$&> $$ $1`}
	if got, want := run("aa", q), "<aa> $ $1"; got != want {
		t.Errorf("plain expansion = %q, want %q", got, want)
	}
	q = SearchQuery{Text: `(a)?(b)`, Regexp: true, Replace: `$1-$2`}
	if got, want := run("b", q), "-b"; got != want {
		t.Errorf("unmatched group = %q, want %q", got, want)
	}
}

func TestSearchMatchClasses(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts SearchOptions
		want []string
	}{
		{"empty draws nothing", SearchOptions{}, nil},
		{"custom", SearchOptions{MatchClass: "m", ActiveMatchClass: "a"}, []string{"a", "m"}},
		{"active falls back to match", SearchOptions{MatchClass: "m"}, []string{"m", "m"}},
		{"active only", SearchOptions{ActiveMatchClass: "a"}, []string{"a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := kitSession(t, SessionConfig{Markdown: "ab ab"}, Search(tc.opts))
			v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "ab"}, nil))
			searchSelect(t, v, 1, 1)
			if !v.Run(FindNext) {
				t.Fatal("findNext did not apply")
			}
			got := searchDecorations(v.State())
			var classes []string
			for _, d := range got {
				classes = append(classes, d.Class)
			}
			if !slices.Equal(classes, tc.want) {
				t.Fatalf("decoration classes = %v, want %v", classes, tc.want)
			}
		})
	}
}

func TestSearchInitialQueryAndRange(t *testing.T) {
	p := Search(SearchOptions{
		InitialQuery: SearchQuery{Text: "two"},
		InitialRange: &SearchRange{From: 1, To: 9},
	})
	v := kitSession(t, SessionConfig{Markdown: "one two one\n\ntwo"}, p)
	st := SearchStateOf(v.State())
	if st == nil || st.Range == nil || *st.Range != (SearchRange{From: 1, To: 9}) || len(st.Matches) != 1 || st.Matches[0] != (SearchRange{5, 8}) {
		t.Fatalf("initial state = %+v", st)
	}
	if !v.Run(FindNext) || searchSelected(v) != [2]int{5, 8} {
		t.Fatalf("findNext selected %v", searchSelected(v))
	}
	bad := kitSession(t, SessionConfig{Markdown: "ab"}, Search(SearchOptions{InitialQuery: SearchQuery{Text: "(", Regexp: true}}))
	if st := SearchStateOf(bad.State()); st == nil || st.Err == nil || len(st.Matches) != 0 {
		t.Fatalf("invalid initial state = %+v", st)
	}
}

func TestSearchQueryWholeWordUnicode(t *testing.T) {
	p := Search(SearchOptions{})
	count := func(text string, q SearchQuery) int {
		v := searchParagraphSession(t, text, p)
		v.Dispatch(SetSearchState(v.State().Tr(), q, nil))
		return len(SearchStateOf(v.State()).Matches)
	}
	for _, tc := range []struct {
		text string
		want int
	}{
		{"e", 1},
		{"x", 1},
		{"a", 1},
	} {
		q := SearchQuery{Text: tc.text, WholeWord: true}
		if got := count("e\u0301x a٣ a a_b", q); got != tc.want {
			t.Errorf("whole-word %q matched %d, want %d", tc.text, got, tc.want)
		}
	}
	// U+093E is a Devanagari vowel sign: Other_Alphabetic, neither a letter nor a number.
	if got := count("e\u093Ex", SearchQuery{Text: "e", WholeWord: true}); got != 0 {
		t.Errorf("whole-word e before U+093E matched %d, want 0", got)
	}
	if got := count("a\u093Eb", SearchQuery{Text: "\u093E", WholeWord: true}); got != 0 {
		t.Errorf("whole-word U+093E matched %d, want 0", got)
	}
}

func searchSelect(t *testing.T, v *Session, from, to int) {
	t.Helper()
	v.Dispatch(v.State().Tr().SetSelection(TextSelectionAt(v.State().Doc, from, to)))
}

func searchSelected(v *Session) [2]int {
	sel := v.State().Selection
	return [2]int{sel.From(), sel.To()}
}

func TestSearchFindNoWrapAndLoneMatch(t *testing.T) {
	p := Search(SearchOptions{})
	v := kitSession(t, SessionConfig{Markdown: "one two one\n\ntwo"}, p)
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "two"}, nil))
	searchSelect(t, v, 1, 1)
	steps := []struct {
		name string
		cmd  Command
		ok   bool
		want [2]int
	}{
		{"findNext", FindNext, true, [2]int{5, 8}},
		{"findNext again", FindNext, true, [2]int{14, 17}},
		{"findNext wraps", FindNext, true, [2]int{5, 8}},
		{"findPrev wraps", FindPrev, true, [2]int{14, 17}},
		{"findPrev", FindPrev, true, [2]int{5, 8}},
		{"findPrevNoWrap stops", FindPrevNoWrap, false, [2]int{5, 8}},
		{"findNextNoWrap", FindNextNoWrap, true, [2]int{14, 17}},
		{"findNextNoWrap stops", FindNextNoWrap, false, [2]int{14, 17}},
	}
	for _, step := range steps {
		if got := v.Run(step.cmd); got != step.ok {
			t.Fatalf("%s applied = %v, want %v", step.name, got, step.ok)
		}
		if got := searchSelected(v); got != step.want {
			t.Fatalf("%s selected %v, want %v", step.name, got, step.want)
		}
	}
	// A selected match is not found again, even with wrapping.
	v = kitSession(t, SessionConfig{Markdown: "one two one"}, p)
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "two"}, nil))
	searchSelect(t, v, 1, 1)
	if !v.Run(FindNext) || searchSelected(v) != [2]int{5, 8} {
		t.Fatalf("selection = %v", searchSelected(v))
	}
	if v.Run(FindNext) || v.Run(FindPrev) {
		t.Fatal("found the selected match again")
	}
	// An invalid query applies no command.
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "(", Regexp: true}, nil))
	for name, cmd := range map[string]Command{"findNext": FindNext, "replaceNext": ReplaceNext, "replaceAll": ReplaceAll} {
		if v.Run(cmd) {
			t.Errorf("%s applied with an invalid query", name)
		}
	}
}

func TestSearchWrapWithSelectionOutsideRange(t *testing.T) {
	v := kitSession(t, SessionConfig{Markdown: "red red red"}, Search(SearchOptions{}))
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "red"}, &SearchRange{From: 5, To: 9}))
	if st := SearchStateOf(v.State()); len(st.Matches) != 1 || st.Matches[0] != (SearchRange{5, 8}) {
		t.Fatalf("range matches = %+v", st.Matches)
	}
	searchSelect(t, v, 11, 11)
	if !v.Run(FindNext) || searchSelected(v) != [2]int{5, 8} {
		t.Fatalf("after range findNext selected %v", searchSelected(v))
	}
	searchSelect(t, v, 1, 1)
	if !v.Run(FindPrev) || searchSelected(v) != [2]int{5, 8} {
		t.Fatalf("before range findPrev selected %v", searchSelected(v))
	}
}

func TestSearchReplaceNextAndCurrent(t *testing.T) {
	p := Search(SearchOptions{})
	v := searchParagraphSession(t, "cat cat cat", p)
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "cat", Replace: "dog"}, nil))
	searchSelect(t, v, 2, 2)
	if !v.Run(ReplaceNext) || v.Text() != "cat cat cat" || searchSelected(v) != [2]int{5, 8} {
		t.Fatalf("first replaceNext: %q %v", v.Text(), searchSelected(v))
	}
	if !v.Run(ReplaceNext) || v.Text() != "cat dog cat" || searchSelected(v) != [2]int{9, 12} {
		t.Fatalf("second replaceNext: %q %v", v.Text(), searchSelected(v))
	}
	if !v.Run(ReplaceNext) || v.Text() != "cat dog dog" || searchSelected(v) != [2]int{1, 4} {
		t.Fatalf("third replaceNext: %q %v", v.Text(), searchSelected(v))
	}
	if !v.Run(ReplaceCurrent) || v.Text() != "dog dog dog" || searchSelected(v) != [2]int{1, 4} {
		t.Fatalf("replaceCurrent: %q %v", v.Text(), searchSelected(v))
	}
	if v.Run(ReplaceCurrent) {
		t.Fatal("replaceCurrent applied to an unrelated selection")
	}
}

func TestSearchReplaceNextNoWrapAndMapping(t *testing.T) {
	p := Search(SearchOptions{})
	v := searchParagraphSession(t, "cat cat", p)
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "cat", Replace: "dog"}, nil))
	searchSelect(t, v, 5, 5)
	if !v.Run(FindNextNoWrap) || !v.Run(ReplaceNextNoWrap) || v.Text() != "cat dog" || searchSelected(v) != [2]int{5, 8} {
		t.Fatalf("no wrap: %q %v", v.Text(), searchSelected(v))
	}
	v = searchParagraphSession(t, "aa aa aa", p)
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "aa", Replace: "b"}, nil))
	searchSelect(t, v, 1, 1)
	if !v.Run(FindNext) || searchSelected(v) != [2]int{1, 3} {
		t.Fatalf("selection = %v", searchSelected(v))
	}
	if !v.Run(ReplaceNext) || v.Text() != "b aa aa" || searchSelected(v) != [2]int{3, 5} {
		t.Fatalf("first replacement: %q %v", v.Text(), searchSelected(v))
	}
	if !v.Run(ReplaceNext) || v.Text() != "b b aa" || searchSelected(v) != [2]int{5, 7} {
		t.Fatalf("second replacement: %q %v", v.Text(), searchSelected(v))
	}
}

func TestSearchCommandsRegisteredByName(t *testing.T) {
	p := Search(SearchOptions{})
	v := searchParagraphSession(t, "one two one two", p)
	for _, name := range []string{
		"setSearchState", "findNext", "findNextNoWrap", "findPrev", "findPrevNoWrap",
		"replaceNext", "replaceNextNoWrap", "replaceCurrent", "replaceAll",
	} {
		if v.Command(name, nil) == nil {
			t.Errorf("command %q is not registered", name)
		}
	}
	if !v.RunNamed("setSearchState", Attrs{"query": SearchQuery{Text: "two", Replace: "2"}}) {
		t.Fatal("named setSearchState did not apply")
	}
	steps := []struct {
		name string
		ok   bool
		sel  [2]int
	}{
		{"findNext", true, [2]int{5, 8}},
		{"findNext", true, [2]int{13, 16}},
		{"findNext", true, [2]int{5, 8}},
		{"findNextNoWrap", true, [2]int{13, 16}},
		{"findNextNoWrap", false, [2]int{13, 16}},
		{"findPrev", true, [2]int{5, 8}},
		{"findPrev", true, [2]int{13, 16}},
		{"findPrevNoWrap", true, [2]int{5, 8}},
		{"findPrevNoWrap", false, [2]int{5, 8}},
	}
	searchSelect(t, v, 1, 1)
	for _, step := range steps {
		if got := v.RunNamed(step.name, nil); got != step.ok {
			t.Fatalf("%s applied = %v, want %v", step.name, got, step.ok)
		}
		if got := searchSelected(v); got != step.sel {
			t.Fatalf("%s selected %v, want %v", step.name, got, step.sel)
		}
	}
	if !v.RunNamed("setSearchState", Attrs{
		"query": map[string]any{"search": "one"},
		"range": map[string]any{"from": 0, "to": 4},
	}) {
		t.Fatal("named setSearchState with a map did not apply")
	}
	searchSelect(t, v, 1, 1)
	if !v.RunNamed("findNext", nil) || searchSelected(v) != [2]int{1, 4} {
		t.Fatalf("named findNext after map setSearchState selected %v", searchSelected(v))
	}
	for name, rng := range map[string]any{
		"pointer": &SearchRange{From: 0, To: 4},
		"value":   SearchRange{From: 0, To: 4},
	} {
		if !v.RunNamed("setSearchState", Attrs{"query": SearchQuery{Text: "one"}, "range": rng}) {
			t.Fatalf("named setSearchState with %s range did not apply", name)
		}
		searchSelect(t, v, 1, 1)
		if !v.RunNamed("findNext", nil) || searchSelected(v) != [2]int{1, 4} {
			t.Fatalf("named findNext after %s range selected %v", name, searchSelected(v))
		}
	}
	for _, name := range []string{"replaceNext", "replaceNextNoWrap", "replaceCurrent"} {
		v := searchParagraphSession(t, "cat cat", p)
		if !v.RunNamed("setSearchState", Attrs{"query": SearchQuery{Text: "cat", Replace: "dog"}}) {
			t.Fatal("named setSearchState for replacement did not apply")
		}
		searchSelect(t, v, 1, 4)
		if !v.RunNamed(name, nil) || v.Text() != "dog cat" {
			t.Fatalf("named %s: %q", name, v.Text())
		}
	}
	v = searchParagraphSession(t, "cat cat", p)
	if !v.RunNamed("setSearchState", Attrs{"query": SearchQuery{Text: "cat", Replace: "dog"}}) {
		t.Fatal("named setSearchState for replaceAll did not apply")
	}
	if !v.RunNamed("replaceAll", nil) || v.Text() != "dog dog" {
		t.Fatalf("named replaceAll: %q", v.Text())
	}
}

func TestSearchNamedSetSearchStateRejectsBadArgs(t *testing.T) {
	p := Search(SearchOptions{})
	v := searchParagraphSession(t, "one two one", p)
	if !v.RunNamed("setSearchState", Attrs{"query": map[string]any{"search": "one"}}) {
		t.Fatal("valid setSearchState did not apply")
	}
	if got := len(SearchStateOf(v.State()).Matches); got != 2 {
		t.Fatalf("matches = %d, want 2", got)
	}
	bad := map[string]Attrs{
		"no query":               nil,
		"flat search":            {"search": "one"},
		"invalid query":          {"query": 1},
		"non-string search":      {"query": map[string]any{"search": 1}},
		"non-string replace":     {"query": map[string]any{"search": "two", "replace": 1}},
		"missing range to":       {"query": map[string]any{"search": "two"}, "range": map[string]any{"from": 1}},
		"missing range from":     {"query": map[string]any{"search": "two"}, "range": map[string]any{"to": 2}},
		"negative range from":    {"query": map[string]any{"search": "two"}, "range": map[string]any{"from": -1, "to": 2}},
		"negative range to":      {"query": map[string]any{"search": "two"}, "range": map[string]any{"from": 1, "to": -2}},
		"negative pointer range": {"query": SearchQuery{Text: "two"}, "range": &SearchRange{From: -1, To: 2}},
		"range past int":         {"query": map[string]any{"search": "two"}, "range": map[string]any{"from": 1, "to": 0x1p63}},
		"non-integer from":       {"query": map[string]any{"search": "two"}, "range": map[string]any{"from": 1.5, "to": 2}},
		"non-integer to":         {"query": map[string]any{"search": "two"}, "range": map[string]any{"from": 1, "to": 2.5}},
		"range not a map":        {"query": map[string]any{"search": "two"}, "range": "1..2"},
	}
	for name, args := range bad {
		if v.RunNamed("setSearchState", args) {
			t.Errorf("setSearchState applied with %s", name)
		}
		if got := len(SearchStateOf(v.State()).Matches); got != 2 {
			t.Errorf("setSearchState with %s changed highlights: %d matches, want 2", name, got)
		}
	}
}
