//go:build !nsgo_noshader

package nsgotest

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/shaderir"
)

func TestTranslateShaderKage(t *testing.T) {
	prog := core.MustCompileShader(`package main

var Time float
var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
	tex := image0At(pos)
	v := 0.5 + 0.5*sin(pos.x/20.0+Time)
	return tex * Tint * vec4(v, v, 1.0, 1.0)
}
`)
	src, err := TranslateShader(prog)
	if err != nil {
		t.Fatalf("TranslateShader(Kage) error: %v", err)
	}
	if !strings.Contains(src.MSL, "#include <metal_stdlib>") || !strings.Contains(src.MSL, "float4 nsgoShader(") {
		t.Errorf("unexpected MSL output:\n%s", src.MSL)
	}
	if !strings.Contains(src.HLSL, "cbuffer Uniforms : register(b0)") || !strings.Contains(src.HLSL, "float4 nsgoShader(") {
		t.Errorf("unexpected HLSL output:\n%s", src.HLSL)
	}
	if !strings.Contains(src.GLSL, "layout(std140) uniform NsgoUniforms") || !strings.Contains(src.GLSL, "vec4 nsgoShader(") {
		t.Errorf("unexpected GLSL output:\n%s", src.GLSL)
	}
	if !strings.Contains(src.GLES, "layout(std140) uniform NsgoUniforms") || !strings.Contains(src.GLES, "vec4 nsgoShader(") {
		t.Errorf("unexpected GLES output:\n%s", src.GLES)
	}
	if src.GLSL == src.GLES || !strings.HasPrefix(src.GLSL, "#version 330 core") || !strings.HasPrefix(src.GLES, "#version 300 es") {
		t.Errorf("GLSL and GLES outputs must carry their target headers:\nGLSL=%s\nGLES=%s", src.GLSL, src.GLES)
	}
}

func TestTranslateShaderWGSL(t *testing.T) {
	prog := core.MustCompileWGSL(`
struct Uniforms {
	strength: f32,
	tint: vec4f,
};

fn shade(uv: vec2f) -> vec4f {
	let c = sample_content(uv);
	let wave = 0.5 + 0.5 * sin(uv.x * 6.28318 + nsh.time);
	return mix(c, uniforms.tint * wave, uniforms.strength);
}
`)
	src, err := TranslateShader(prog)
	if err != nil {
		t.Fatalf("TranslateShader(WGSL) error: %v", err)
	}
	for name, s := range map[string]string{
		"MSL":  src.MSL,
		"HLSL": src.HLSL,
		"GLSL": src.GLSL,
		"GLES": src.GLES,
	} {
		if s == "" || !strings.Contains(s, "nsgoShader(") {
			t.Errorf("%s output missing nsgoShader:\n%s", name, s)
		}
	}
}

func TestTranslateShaderErrorsAndPanicRecovery(t *testing.T) {
	if _, err := TranslateShader(nil); err == nil {
		t.Fatal("TranslateShader(nil) = nil, want error")
	}

	// Struct uniform triggers a panic in hlsl.UniformVariableOffsetsInDwords while MSL and GLSL succeed.
	structUniformIR := &shaderir.Program{
		UniformNames: []string{"bad"},
		Uniforms: []shaderir.Type{{
			Main: shaderir.Struct,
			Sub:  []shaderir.Type{{Main: shaderir.Float}},
		}},
		FragmentFunc: shaderir.FragmentFunc{
			Block: &shaderir.Block{
				Stmts: []shaderir.Stmt{{
					Type: shaderir.Return,
					Exprs: []shaderir.Expr{{
						Type: shaderir.Call,
						Exprs: []shaderir.Expr{
							{Type: shaderir.BuiltinFuncExpr, BuiltinFunc: shaderir.Vec4F},
							{Type: shaderir.NumberExpr},
						},
					}},
				}},
			},
		},
	}
	src, err := translateFragmentIR(structUniformIR)
	if err == nil {
		t.Fatal("translateFragmentIR(struct uniform) = nil, want HLSL panic error")
	}
	if !strings.Contains(err.Error(), "HLSL") {
		t.Fatalf("expected error naming HLSL, got: %v", err)
	}
	if src.HLSL != "" {
		t.Errorf("expected empty HLSL after panic, got %q", src.HLSL)
	}

	// Unsupported uniform type panics in all fragment translators.
	badTypeIR := &shaderir.Program{
		UniformNames: []string{"bad"},
		Uniforms:     []shaderir.Type{{Main: shaderir.None}},
		FragmentFunc: shaderir.FragmentFunc{Block: &shaderir.Block{}},
	}
	src, err = translateFragmentIR(badTypeIR)
	if err == nil {
		t.Fatal("translateFragmentIR(bad type) = nil, want error")
	}
	for _, backend := range []string{"MSL", "HLSL", "GLSL", "GLES"} {
		if !strings.Contains(err.Error(), backend) {
			t.Errorf("error %q missing backend %s", err.Error(), backend)
		}
	}
	if src != (ShaderSources{}) {
		t.Errorf("expected all sources empty after panics, got %+v", src)
	}

	// Missing fragment entry returns errors naming every backend.
	if _, err := translateFragmentIR(&shaderir.Program{}); err == nil {
		t.Fatal("translateFragmentIR(empty) = nil, want error")
	} else {
		for _, backend := range []string{"MSL", "HLSL", "GLSL", "GLES"} {
			if !strings.Contains(err.Error(), backend) {
				t.Errorf("empty program error %q missing backend %s", err.Error(), backend)
			}
		}
	}
}

func TestKageEffectsAndTransitionsInHost(t *testing.T) {
	paletteProg := core.MustCompileShader(`package main

var Amount float

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0At(pos * image0Size() / rectSize())
	lut := image1At(vec2(c.r * image1Size().x, 0.5))
	return mix(c, lut, Amount)
}
`)
	navProg := core.MustCompileShader(`package main

var Progress float

func Fragment(dst vec4, pos vec2) vec4 {
	uv := pos / rectSize()
	return mix(image0At(uv * image0Size()), image1At(uv * image1Size()), Progress)
}
`)
	for name, prog := range map[string]*core.ShaderProgram{"palette": paletteProg, "nav": navProg} {
		src, err := TranslateShader(prog)
		if err != nil {
			t.Fatalf("TranslateShader(%s) error: %v", name, err)
		}
		if src.MSL == "" || src.HLSL == "" || src.GLSL == "" || src.GLES == "" {
			t.Fatalf("TranslateShader(%s) produced empty backend output", name)
		}
	}

	pal := image.NewRGBA(image.Rect(0, 0, 4, 1))
	var pages *core.Signal[[]string]
	app := Start(t, func(cx *core.Scope) core.Node {
		pages = core.NewSignalFunc(cx, []string{"home"}, nil)
		return core.View{Children: []core.Node{
			core.ShaderEffect{
				Program:  paletteProg,
				Uniforms: core.Uniforms{"Amount": 1.0},
				Images:   []core.ImageSource{{Pixels: pal, Version: 1}},
				TestID:   "fx",
				Children: []core.Node{core.Text{Content: "hello"}},
			},
			core.Stack{
				Style:  core.Style{Width: core.Pct(100), Height: core.Pt(100)},
				TestID: "stack",
				Children: []core.Node{core.Each(pages.Get, func(p string) string { return p },
					func(cx *core.Scope, p func() string, _ func() int) core.Node {
						return core.Screen{
							Title:            p(),
							TransitionShader: &core.TransitionShader{Program: navProg},
							Children:         []core.Node{core.Text{Content: p()}},
						}
					})},
			},
		}}
	})

	fxView := app.Find("id:fx")
	if fxView == nil || fxView.Shader == nil {
		t.Fatal("ShaderEffect has no mounted shader")
	}
	if fxView.Shader.WGSL || fxView.Shader.Role != ShaderEffect || fxView.Shader.Pictures != PictureContent {
		t.Fatalf("fx shader = %+v", fxView.Shader)
	}
	if len(fxView.Shader.Images) != 2 || !fxView.Shader.Images[0].Empty() || fxView.Shader.Images[1].Version != 1 {
		t.Fatalf("fx images = %+v, want [empty, palette v1]", fxView.Shader.Images)
	}

	pages.Set([]string{"home", "detail"})
	app.Settle()
	stackView := app.Find("id:stack")
	if stackView == nil || stackView.Shader == nil {
		t.Fatal("Stack has no mounted Kage TransitionShader")
	}
	if stackView.Shader.WGSL || stackView.Shader.Role != ShaderNav || !stackView.Shader.Running || stackView.Shader.Backwards ||
		stackView.Shader.Pictures != PictureFrom|PictureTo {
		t.Fatalf("stack push shader = %+v", stackView.Shader)
	}
	pages.Set([]string{"home"})
	app.Settle()
	stackView = app.Find("id:stack")
	if stackView.Shader == nil || !stackView.Shader.Running || !stackView.Shader.Backwards {
		t.Fatalf("stack pop shader = %+v", stackView.Shader)
	}
}

func TestShaderRenderScale(t *testing.T) {
	prog := core.MustCompileShader(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(pos.x/rectSize().x, 0, 0, 1)
}
`)
	for _, c := range []struct {
		scale, want float64
	}{{0, 0}, {0.5, 0.5}, {1, 0}, {2, 0}, {-1, 0}} {
		app := Start(t, func(*core.Scope) core.Node {
			return core.Shader{Program: prog, RenderScale: c.scale, TestID: "bg",
				Style: core.Style{Width: core.Pt(100), Height: core.Pt(100)}}
		})
		v := app.Find("id:bg")
		if v == nil || v.Shader == nil {
			t.Fatal("Shader has no mounted shader")
		}
		if v.Shader.RenderScale != c.want {
			t.Errorf("RenderScale %v sent %v, want %v", c.scale, v.Shader.RenderScale, c.want)
		}
	}
}

func TestShaderFrameRateCapsItsClock(t *testing.T) {
	prog := core.MustCompileWGSL(`
struct Uniforms { x: f32 };
fn shade(uv: vec2f) -> vec4f { return vec4f(uniforms.x, fract(nsh.time), 0.0, 1.0); }
`)
	for _, c := range []struct {
		name  string
		rate  float64
		moves int     // the frames of a second at 60 Hz that move nsh.time
		pace  float64 // the rate platforms may slow their frame clock to
	}{
		{"the display's", 0, 60, 0},
		{"10", 10, 10, 10},
		{"30", 30, 30, 30},
		{"between two display rates", 24, 20, 24},
		{"above the display's", 120, 60, 120},
		{"negative", -10, 60, 0},
		{"not a number", math.NaN(), 60, 0},
		{"infinite", math.Inf(1), 60, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var x *core.Signal[float64]
			var paused *core.Signal[bool]
			app := Start(t, func(cx *core.Scope) core.Node {
				x, paused = core.NewSignal(cx, 0.0), core.NewSignal(cx, false)
				return core.Shader{
					Program:      prog,
					FrameRate:    c.rate,
					PausedFunc:   func() bool { return paused.Get() },
					UniformsFunc: func() core.Uniforms { return core.Uniforms{"x": x.Get()} },
					Style:        core.Style{Width: core.Pt(100), Height: core.Pt(100)},
					TestID:       "shader",
				}
			})
			node := app.Find("shader").Shader.Nodes[0].Node
			clock := func() float64 {
				v, _, _ := app.anim.Value(node)
				return v
			}
			second := func() (moves int, passed float64) {
				start := clock()
				last := start
				for range 60 {
					app.Advance(driver.FrameInterval)
					if v := clock(); v != last {
						moves, last = moves+1, v
					}
				}
				return moves, last - start
			}
			check := func(when string) {
				t.Helper()
				moves, passed := second()
				if moves < c.moves-1 || moves > c.moves+1 {
					t.Errorf("%s: nsh.time moved %d times in a second, want %d", when, moves, c.moves)
				}
				if math.Abs(passed-1) > 0.1 {
					t.Errorf("%s: nsh.time passed %.3f s in a second", when, passed)
				}
			}
			check("running")
			if got := app.anim.FrameRate(); got != c.pace {
				t.Errorf("animations need %v frames a second, want %v", got, c.pace)
			}

			// A uniform's change does not wait for the clock's next frame.
			x.Set(0.5)
			app.Settle()
			if got := app.Find("shader").Shader.Lanes[driver.ShaderBuiltinLanes]; got != 0.5 {
				t.Errorf("uniform x = %v before the next frame, want 0.5", got)
			}

			paused.Set(true)
			app.Settle()
			if moves, _ := second(); moves != 0 {
				t.Errorf("paused: nsh.time moved %d times", moves)
			}
			paused.Set(false)
			app.Settle()
			check("resumed")
		})
	}
}
