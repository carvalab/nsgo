package core

import (
	"fmt"
	"strconv"
	"testing"
	"time"
)

type eachBenchRow struct {
	Key    int
	Name   string
	Status string
	Amount string
}

func eachBenchRows(count int) []eachBenchRow {
	out := make([]eachBenchRow, count)
	for i := range out {
		out[i] = eachBenchRow{
			Key:    i,
			Name:   "Customer " + strconv.Itoa(i),
			Status: "Paid",
			Amount: fmt.Sprintf("$%d.%02d", i%500, i%100),
		}
	}
	return out
}

func eachBenchRowNode(cx *Scope, item func() eachBenchRow, _ func() int) Node {
	return View{Style: Style{Height: Pt(52), FlexShrink: NoShrink, Direction: Row, AlignItems: AlignCenter,
		Padding: Edges{Right: Points(24), Left: Points(24)}, Borders: Edges{Bottom: Points(1)}}, Children: []Node{
		Text{ContentFunc: func() string { return "#" + strconv.Itoa(item().Key) },
			Style: Style{FontSize: 14, Width: Pt(116), WhiteSpace: WhiteSpaceNoWrap}},
		Text{ContentFunc: func() string { return item().Name },
			Style: Style{FontSize: 14, FlexGrow: 1, WhiteSpace: WhiteSpaceNoWrap}},
		Text{ContentFunc: func() string { return item().Status },
			Style: Style{FontSize: 12, Width: Pt(100), WhiteSpace: WhiteSpaceNoWrap}},
		Text{ContentFunc: func() string { return item().Amount },
			Style: Style{FontSize: 14, Width: Pt(120), TextAlign: TextAlignEnd, WhiteSpace: WhiteSpaceNoWrap}},
	}}
}

func eachBenchCommit(root *Scope, tree *Tree) {
	tree.Commit()
	for tree.Pacing() {
		root.RunFrame()
		tree.Commit()
	}
}

// BenchmarkEachScrollSearch sets a search key that filters an Each in a
// culling scroll to no rows and clears it again, as the search box does.
func BenchmarkEachScrollSearch(b *testing.B) {
	const count = 1000
	rows := eachBenchRows(count)
	root := NewRoot(RootOptions{Post: func(func()) {}, Clock: NewManualClock(time.Unix(0, 0)), RequestFrame: func() {}})
	tree := NewTree(root, ApproxTextEngine{})
	tree.Resize(Size{Width: 1280, Height: 800}, Geometry{})
	var query *Signal[string]
	tree.Mount(func(cx *Scope) Node {
		query = NewSignal(cx, "")
		return Scroll{Style: Style{Width: Pct(100), Height: Pct(100)}, Children: []Node{
			Each(func() []eachBenchRow {
				if query.Get() != "" {
					return nil
				}
				return rows
			}, func(r eachBenchRow) int { return r.Key }, eachBenchRowNode),
		}}
	})
	eachBenchCommit(root, tree)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		query.Set("z")
		eachBenchCommit(root, tree)
		query.Set("")
		eachBenchCommit(root, tree)
	}
}

// BenchmarkEachScrollMount mounts an Each of 1000 rows in a culling scroll
// in a 1280x800 surface and commits its first frames.
func BenchmarkEachScrollMount(b *testing.B) {
	const count = 1000
	rows := eachBenchRows(count)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		root := NewRoot(RootOptions{Post: func(func()) {}, Clock: NewManualClock(time.Unix(0, 0)), RequestFrame: func() {}})
		tree := NewTree(root, ApproxTextEngine{})
		tree.Resize(Size{Width: 1280, Height: 800}, Geometry{})
		tree.Mount(func(cx *Scope) Node {
			return Scroll{Style: Style{Width: Pct(100), Height: Pct(100)}, Children: []Node{
				Each(func() []eachBenchRow { return rows },
					func(r eachBenchRow) int { return r.Key }, eachBenchRowNode),
			}}
		})
		eachBenchCommit(root, tree)
	}
}
