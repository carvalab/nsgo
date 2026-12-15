package linux

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// TestPaintPathsPlaceWithoutTheDrawnKeyframe fails if a function that places
// or composes a view for GTK's allocation, a backdrop, a tray icon or the
// snapshot composes v.placement (which carries the keyframe) instead of
// placedMatrix, which leaves the keyframe out for a view that draws it in its
// own snapshot (drawKeyframe). Snapshot paths would then draw the keyframe
// twice, and placeWith would keep it in the allocation.
func TestPaintPathsPlaceWithoutTheDrawnKeyframe(t *testing.T) {
	checked := map[string]bool{
		"placeWith": true, "placedMatrix": true, "snapshotView": true, "snapshotChildWidget": true,
		"snapshotScrollLayerChildren": true, "snapshotScrollContent": true, "snapshotSurface": true,
		"snapshotBehind": true, "snapshotBackdrop": true, "backdropPath": true, "walkChild": true,
		"walkView": true, "snapshotCaption": true, "snapshotPerf": true,
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	seen := 0
	for _, name := range files {
		if filepath.Ext(name) != ".go" || len(name) > 8 && name[len(name)-8:] == "_test.go" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !checked[fn.Name.Name] {
				continue
			}
			seen++
			var stack []ast.Node
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return false
				}
				stack = append(stack, n)
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "placement" {
					return true
				}
				// facingAway only needs the rotation's direction, keyframe included.
				for _, p := range stack {
					if pc, ok := p.(*ast.CallExpr); ok {
						if ps, ok := pc.Fun.(*ast.Ident); ok && ps.Name == "facingAway" {
							return true
						}
					}
				}
				t.Errorf("%s: %s composes placement instead of placedMatrix (keyframe drawn twice or kept in the allocation)", fset.Position(call.Pos()), fn.Name.Name)
				return true
			})
		}
	}
	if seen < 8 {
		t.Fatalf("found %d of the placement and paint functions; the test is stale", seen)
	}
}

// TestEffectAreaChangeSyncsAfterIt fails if an effect path records the
// drawn-keyframe flag before it changes the fxArea that drawKeyframe reads
// (endEffect, attachEffect): the flip then goes unnoticed and the parent is
// not allocated again. Each `X.fxArea = ...` write needs a later
// keyframeChanged(X) on the same view in the same function.
func TestEffectAreaChangeSyncsAfterIt(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "effect.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var name func(ast.Expr) string
	name = func(e ast.Expr) string {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.SelectorExpr:
			return name(x.X) + "." + x.Sel.Name
		}
		return ""
	}
	checked := 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || (fn.Name.Name != "endEffect" && fn.Name.Name != "attachEffect") {
			continue
		}
		type write struct {
			view string
			pos  token.Pos
		}
		type call struct {
			view string
			pos  token.Pos
		}
		var writes []write
		var calls []call
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "fxArea" {
						writes = append(writes, write{name(sel.X), x.Pos()})
					}
				}
			case *ast.CallExpr:
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "keyframeChanged" && len(x.Args) == 1 {
					calls = append(calls, call{name(x.Args[0]), x.Pos()})
				}
			}
			return true
		})
		checked += len(writes)
		for _, w := range writes {
			found := false
			for _, c := range calls {
				if c.view == w.view && c.pos > w.pos {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: %s changes %s.fxArea with no keyframeChanged(%s) after it", fset.Position(w.pos), fn.Name.Name, w.view, w.view)
			}
		}
	}
	if checked < 3 {
		t.Fatalf("found %d fxArea writes in endEffect and attachEffect; the test is stale", checked)
	}
}
