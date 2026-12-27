package base_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTreeReportsEveryRowPress(t *testing.T) {
	var log []string
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return base.Tree{
			Items: func() []base.TreeItem {
				return []base.TreeItem{
					{ID: "src", Label: "src", Children: []base.TreeItem{{ID: "lib.go", Label: "lib.go"}}},
					{ID: "README.md", Label: "README.md"},
				}
			},
			OnSelectedChange: func(id string) { log = append(log, "selected "+id) },
			OnExpand:         func(id string) { log = append(log, "expand "+id) },
			OnAction:         func(id string) { log = append(log, "action "+id) },
			OnItemPress: func(id string, e core.PressEvent) {
				press := fmt.Sprintf("press %s %d", id, e.Clicks)
				if e.Modifiers.Shift {
					press += " shift"
				}
				log = append(log, press)
			},
			ItemStyle: core.Style{Height: core.Pt(20)},
			Style:     core.Style{Height: core.Pt(200)},
		}
	}, nsgotest.Size(300, 200))
	app.Settle()
	check := func(step string, want ...string) {
		t.Helper()
		app.Settle()
		if !slices.Equal(log, want) {
			t.Errorf("%s reported %q, want %q", step, log, want)
		}
		log = nil
	}
	// A press reports after the selection and expansion it makes.
	app.Press("role:treeitem src")
	check("a folder's press", "selected src", "expand src", "press src 1")
	app.Advance(time.Second)
	app.Press("role:treeitem lib.go")
	check("a leaf's press", "selected lib.go", "press lib.go 1")
	app.Advance(time.Second)
	// The selected row reports too.
	app.Press("role:treeitem lib.go")
	check("a press on the selected row", "press lib.go 1")
	app.Advance(time.Second)
	app.PressWith("role:treeitem lib.go", driver.Modifiers{Shift: true})
	check("a shift press", "press lib.go 1 shift")
	app.Advance(time.Second)
	// A double press: its second press reports 2 clicks, then acts.
	app.DoublePress("role:treeitem README.md")
	check("a double press", "selected README.md", "press README.md 1", "press README.md 2", "action README.md")
	// The keys select and act, and report no press.
	app.Key("up")
	app.Key("enter")
	check("the keys", "selected lib.go", "action lib.go")
}

// An app may change Items as it hears of a press: what follows acts on the item pressed, not on the one now at its place.
func TestTreePressActsOnTheItemAsItemsChange(t *testing.T) {
	var log []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		items := core.NewSignal(cx, 0)
		prepend := func() { items.Update(func(n int) int { return n + 1 }) }
		return base.Tree{
			Items: func() []base.TreeItem {
				var out []base.TreeItem
				for i := range items.Get() {
					out = append(out, base.TreeItem{ID: fmt.Sprint("new", i), Label: fmt.Sprint("new", i), Children: []base.TreeItem{{ID: fmt.Sprint("child", i), Label: "child"}}})
				}
				return append(out,
					base.TreeItem{ID: "src", Label: "src", Children: []base.TreeItem{{ID: "lib.go", Label: "lib.go"}}},
					base.TreeItem{ID: "README.md", Label: "README.md"})
			},
			OnSelectedChange: func(id string) {
				if id == "src" {
					prepend()
				}
			},
			OnExpand: func(id string) { log = append(log, "expand "+id) },
			OnAction: func(id string) { log = append(log, "action "+id) },
			OnItemPress: func(_ string, e core.PressEvent) {
				if e.Clicks == 2 {
					prepend()
				}
			},
			ItemStyle: core.Style{Height: core.Pt(20)},
			Style:     core.Style{Height: core.Pt(200)},
		}
	}, nsgotest.Size(300, 200))
	app.Settle()
	app.Press("role:treeitem src")
	app.Settle()
	if want := []string{"expand src"}; !slices.Equal(log, want) {
		t.Errorf("a folder's press, as OnSelectedChange adds rows, reported %q, want %q", log, want)
	}
	log = nil
	app.Advance(time.Second)
	app.DoublePress("role:treeitem README.md")
	app.Settle()
	if want := []string{"action README.md"}; !slices.Equal(log, want) {
		t.Errorf("a double press, as OnItemPress adds rows, reported %q, want %q", log, want)
	}
}
