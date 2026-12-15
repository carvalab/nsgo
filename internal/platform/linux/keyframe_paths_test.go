package linux

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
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
// not allocated again.
func TestEffectAreaChangeSyncsAfterIt(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "effect.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	syncedBefore := 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || (fn.Name.Name != "endEffect" && fn.Name.Name != "attachEffect") {
			continue
		}
		var areas, synced []token.Pos
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "fxArea" {
						areas = append(areas, x.Pos())
					}
				}
			case *ast.CallExpr:
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "keyframeChanged" {
					synced = append(synced, x.Pos())
				}
			}
			return true
		})
		if len(areas) == 0 || len(synced) == 0 {
			t.Errorf("%s: fxArea assignments %d, keyframeChanged calls %d", fn.Name.Name, len(areas), len(synced))
			continue
		}
		for _, a := range areas {
			later := false
			for _, c := range synced {
				if c > a {
					later = true
					break
				}
			}
			if !later {
				t.Errorf("%s: %s changes fxArea with no keyframeChanged after it", fset.Position(a), fn.Name.Name)
				syncedBefore++
			}
		}
	}
	_ = syncedBefore
}

// TestEffectAreaClearsTheDraw checks the predicate the effect paths drive:
// a host with an effect area draws no keyframe in its snapshot, and clearing
// the area puts it back, so the recorded flag flips once.
func TestEffectAreaClearsTheDraw(t *testing.T) {
	v := &view{widget: 1, kind: driver.KindView, keyframeDrawn: true}
	v.style = driver.DefaultViewStyle
	v.style.Animation = driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	v.fxArea = 1
	if v.drawKeyframe() {
		t.Fatal("a view hosting an effect area should not draw its keyframe in its snapshot")
	}
	if !v.setKeyframeDrawn(v.drawKeyframe()) || v.keyframeDrawn {
		t.Fatal("clearing the draw was not recorded")
	}
	v.fxArea = 0
	if !v.drawKeyframe() {
		t.Fatal("with its effect area gone the view draws its keyframe again")
	}
	if !v.setKeyframeDrawn(v.drawKeyframe()) || !v.keyframeDrawn {
		t.Fatal("the flip back was not recorded")
	}
}
