package richeditor

import (
	"strconv"
	"testing"
)

func TestSearchStepsAndDecoratesAcrossMarks(t *testing.T) {
	p := Search(SearchOptions{MatchClass: "match", ActiveMatchClass: "active"})
	v := kitSession(t, SessionConfig{Markdown: "🚲 ca**fé** and CAFÉ\n\ncafé", Plugins: []*Plugin{p}})
	if v.Can(FindNext) || v.Can(ReplaceAll) {
		t.Fatal("empty query enabled commands")
	}
	doc := v.State().Doc
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "café", Replace: "tea"}, nil))
	search := SearchStateOf(v.State())
	if got := p.Decorations(v.State()); len(got) != 3 || got[0].From != 4 || got[0].To != 8 || got[0].Class != "match" {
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
		if got := p.Decorations(v.State()); len(got) != 3 || got[step.index].Class != "active" {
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
	v := kitSession(t, SessionConfig{Markdown: "red red red", Plugins: []*Plugin{Search(SearchOptions{})}})
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "red", Replace: "blue"}, &SearchRange{From: 5, To: 8}))
	v.Dispatch(v.State().Tr().InsertText("🦊", 1, 1))
	if !v.Run(FindNext) || v.State().Selection.From() != 7 || !v.Run(ReplaceAll) || v.Text() != "🦊red blue red" {
		t.Fatalf("mapped range: %q", v.Text())
	}
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{}, nil))
	if v.Can(FindNext) || v.Can(ReplaceAll) {
		t.Fatal("clearing query retained matches")
	}
	v = kitSession(t, SessionConfig{HTML: "<p>red<br>blue</p><p>green</p>", Plugins: []*Plugin{Search(SearchOptions{})}})
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "red.*blue|blue.*green", Regexp: true}, nil))
	if v.Can(FindNext) {
		t.Fatal("matched across a leaf or block")
	}
	v = kitSession(t, SessionConfig{Markdown: "aaa", Plugins: []*Plugin{Search(SearchOptions{})}})
	v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "aa"}, &SearchRange{From: 2, To: 4}))
	if !v.Run(ReplaceAll) || v.Text() != "a" {
		t.Fatalf("overlapping match outside scope hid a match inside: %q", v.Text())
	}
}

func TestSearchQueryAndReplacement(t *testing.T) {
	p := Search(SearchOptions{MatchClass: "match"})
	v := kitSession(t, SessionConfig{Markdown: "**猫** 猫咪 Cat CAT c.t", Plugins: []*Plugin{p}})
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
	if len(p.Decorations(v.State())) != 0 || !v.Run(ReplaceAll) || v.Text() != "Prefix 虎 猫咪 at-C AT-C c.t" {
		t.Fatalf("empty match: %q", v.Text())
	}
}

func searchParagraphSession(t *testing.T, text string, p *Plugin) *Session {
	t.Helper()
	return kitSession(t, SessionConfig{
		JSON:    `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":` + strconv.Quote(text) + `}]}]}`,
		Plugins: []*Plugin{p},
	})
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

func TestSearchDefaultMatchClasses(t *testing.T) {
	for _, tc := range []struct {
		name          string
		opts          SearchOptions
		match, active string
	}{
		{"default", SearchOptions{}, "bg-amber-400/30", "bg-amber-400/70"},
		{"custom", SearchOptions{MatchClass: "m", ActiveMatchClass: "a"}, "m", "a"},
		{"match only", SearchOptions{MatchClass: "m"}, "m", "bg-amber-400/70"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Search(tc.opts)
			v := kitSession(t, SessionConfig{Markdown: "ab ab", Plugins: []*Plugin{p}})
			v.Dispatch(SetSearchState(v.State().Tr(), SearchQuery{Text: "ab"}, nil))
			v.Dispatch(v.State().Tr().SetSelection(TextSelectionAt(v.State().Doc, 1, 1)))
			if !v.Run(FindNext) {
				t.Fatal("findNext did not apply")
			}
			got := p.Decorations(v.State())
			if len(got) != 2 || got[0].Class != tc.active || got[1].Class != tc.match {
				t.Fatalf("decorations = %+v, want active %q and match %q", got, tc.active, tc.match)
			}
		})
	}
}

func TestSearchQueryWholeWordUnicode(t *testing.T) {
	p := Search(SearchOptions{})
	count := func(q SearchQuery) int {
		v := searchParagraphSession(t, "e\u0301x a٣ a a_b", p)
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
		if got := count(q); got != tc.want {
			t.Errorf("whole-word %q matched %d, want %d", tc.text, got, tc.want)
		}
	}
}
