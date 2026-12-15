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

// TestStepFlipMovesTheParent fails if the keyframe draw flip in step calls
// changed (a draw alone) instead of moved, which allocates the parent again
// when the view's placement takes or leaves the keyframe.
func TestStepFlipMovesTheParent(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "animate.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "step" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok || sw.Body == nil {
				return true
			}
			call, ok := sw.Tag.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "keyframeDraw" {
				return true
			}
			for _, st := range sw.Body.List {
				cc, ok := st.(*ast.CaseClause)
				if !ok || len(cc.List) != 1 {
					continue
				}
				id, ok := cc.List[0].(*ast.Ident)
				if !ok || id.Name != "keyframeReallocate" {
					continue
				}
				found = true
				moved := false
				for _, bs := range cc.Body {
					ast.Inspect(bs, func(m ast.Node) bool {
						c, ok := m.(*ast.CallExpr)
						if !ok {
							return true
						}
						if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "moved" {
							moved = true
						}
						return true
					})
				}
				if !moved {
					t.Errorf("%s: the keyframeReallocate case does not call moved, so the parent is not allocated on a flip", fset.Position(cc.Pos()))
				}
			}
			return true
		})
	}
	if !found {
		t.Fatal("step has no switch on keyframeDraw with a keyframeReallocate case")
	}
}
