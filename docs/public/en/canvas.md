---
title: Canvas and shaders
description: Draw 2D graphics, and fill a view with a GPU shader.
group: Core concepts
order: 31
---

## A canvas

`core.Canvas` draws 2D graphics, like a web page's `<canvas>`. `Draw` runs again when a signal it reads or the canvas's size changes.

```go
core.Canvas{
	Style: core.Style{Height: core.Pt(220)},
	Draw: func(d *core.Drawing, size core.Size) {
		d.SetFillColor(core.RGB(0xf1f5f9)).FillRect(0, 0, float32(size.Width), float32(size.Height))
		d.SetStrokeColor(core.RGB(0x007aff)).SetLineWidth(2).SetLineCap(core.CapRound)
		d.BeginPath().MoveTo(24, 160).LineTo(90, 80).LineTo(160, 120).LineTo(230, 40).Stroke()
	},
}
```

The drawing API follows the web's `CanvasRenderingContext2D`: paths, fills, strokes, gradients, clipping, shadows, text and images.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` reads SVG path data. A `Path` can measure, trim and sample itself, to animate along it.
- `FillFromView` and `StrokeFromView` take colors from the theme.
- `Em` sizes a canvas in the font's ems, so it scales with text.

### Soft shadows and gradients

A wide, faint shadow or gradient can show steps, as a screen's colors have 256 levels a channel. `SetDither(true)` hides them with a fixed pattern of less than one level:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

It is off by default. What it dithers depends on the platform; the rest is drawn as without it:

| Platform | Shadows | Gradients | Shader paints |
| --- | --- | --- | --- |
| Linux | Yes | Yes | Yes |
| Apple platforms | Yes | The system does already | Yes |
| Windows | No | No | Yes |
| Web | No | Up to the browser | Yes |
| Android, HarmonyOS, mini programs | No | No | No |

- Solid colors stay exact. A translucent color that a gradient or shader keeps constant may alternate between its two nearest levels.
- On Apple platforms, a shadow is dithered only under the default composite operation, source-over.

## Text and images

- `FillTextBox` wraps text at a width; `MeasureText` measures it with the app's fonts.
- `DrawImage` and `DrawSVGIn` draw pictures:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` keeps pixel art sharp.
- `cx.Env().CanvasBackend()` names the 2D API that draws the canvas: `core.CanvasBackendCoreGraphics` on Apple's platforms, `CanvasBackendDirect2D` on Windows, `CanvasBackendCairo` on Linux, `CanvasBackendSkia` on Android, `CanvasBackendCanvas2D` on the web, mini programs and HarmonyOS, and `CanvasBackendTerminal` in a terminal.
- `ImageSource.ColorSpace` and `Drawing.SetColorSpace` tag pixel buffers and canvas image draws as `core.ImageColorSpaceSRGB` (the default), `core.ImageColorSpaceDisplayP3` or `core.ImageColorSpaceExtendedLinearSRGB` on Apple, Windows, Android and the web; Linux (Cairo) draws sRGB only. Check `cx.Env().WideColor()` to see whether the current surface can display colors outside sRGB.
- `DrawAtlas` draws many sprites from one image with per-sprite 2×3 affine transforms (`core.AtlasTransform`, including mirroring) and multiply tint colors (`core.AtlasSprite`); `DrawVertices` draws a textured mesh; `DrawTintedImage` tints one. Transparent black, such as `core.RGBA(0x000000, 0)` or `core.ParseColor("transparent")`, is the zero `core.Color`, which `AtlasSprite.Color` and `CanvasVertex.Color` take as opaque white: use `core.RGBA(0xffffff, 0)` to draw nothing.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` lets moving text glide instead of snapping to pixels.

## Accessibility

`Drawing.Node` names a part of the drawing, such as a chart's bar or a slider, so screen readers and tests can find it:

```go
d.Node(core.CanvasNode{
	ID:        "volume",
	Bounds:    core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}},
	Role:      core.RoleAdjustable,
	Label:     "Volume",
	Hint:      "Swipe up or down to adjust",
	Value:     level,
	Min:       0,
	Max:       100,
	Step:      10,
	ValueText: fmt.Sprintf("%.0f%%", level),
})
```

## Resolution

`ResolutionScale` draws with fewer pixels and stretches them, like a game's quality setting:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Offscreen images

`cx.NewOffscreenImage` draws once into an image that later frames reuse, until `Invalidate()`:

```go
tiles := cx.NewOffscreenImage(core.Size{Width: 512, Height: 512}, 0, func(d *core.Drawing) {
	// Drawn once into the offscreen image until tiles.Invalidate() is called.
	for y := range 16 {
		for x := range 16 {
			d.SetFillColor(tileColor(x, y)).FillRect(float32(x*32), float32(y*32), 32, 32)
		}
	}
})

core.Canvas{
	Style: core.Style{Width: core.Pt(320), Height: core.Pt(240)},
	Draw: func(d *core.Drawing, _ core.Size) {
		// Reuses the cached surface in a single DrawImage operation per frame.
		d.DrawImage(tiles.Source(), -cameraX.Get(), -cameraY.Get())
	},
}
```

## Animated arguments

`Drawing.Bind` ties an argument to an animated value, so the platform redraws it each frame without running `Draw`:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shaders

`core.Shader` fills a view with a GPU fragment shader, written in Go syntax or WGSL. `Uniforms` sets its variables, and `Images` gives it up to four textures.

```go
var program = core.MustCompileShader(`
package main

var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
	v := 0.5 + 0.5*sin(pos.x/40)
	return Tint * vec4(v, v, v, 1)
}
`)

core.Shader{
	Program:  program,
	Uniforms: core.Uniforms{"Tint": core.RGB(0x007aff)},
	Style:    core.Style{Height: core.Pt(220), CornerRadius: 16},
}
```

- `RenderScale` draws the frames at a share of the view's pixels a side, from above 0 to 1, stretched over the box: a soft background, such as a gradient or clouds, looks the same at half the pixels for a quarter of the GPU's work.
- `FrameRate` caps how many times a second a WGSL program's `nsh.time` moves, so a slow background redraws less often: the animation keeps its speed, and a change of size, uniforms or images still draws at once. It steps on display frames, so 24 draws 20 times a second on a 60 Hz screen.
- A canvas can shade too: `d.DrawShader` shades a rectangle, and `d.SetShader` shades the images drawn after it, such as glyphs from a distance-field atlas:

```go
var sdf = core.MustCompileShader(`
package main

var Color vec4
var Glow float

func Fragment(dst vec4, pos vec2) vec4 {
	d := image0At(dst.xy).a
	w := fwidth(d)
	return vec4(Color.rgb*Color.a, Color.a) * smoothstep(0.5-w-Glow, 0.5+w, d)
}
`)

d.SetShader(sdf.Paint(core.Uniforms{"Color": core.RGB(0xff3b30), "Glow": pulse}))
d.DrawAtlas(glyphs, sprites)
d.ClearShader()
```

- `core.ShaderEffect` and `core.ScreenEffect` draw children or the whole surface through a Kage (`core.CompileShader`) or WGSL (`core.CompileWGSL`) program: WGSL samples `sample_content(uv)`, while Kage samples the captured picture as `image0At`, auxiliary `Images` as `image1At` to `image3At`, and an optional `var Progress float` from `Progress`. `core.ShaderTransition`, `core.ScreenTransition` and `core.TransitionShader` animate between two pictures (`sample_from`/`sample_to` in WGSL, `image0At`/`image1At` and `var Progress float` in Kage) for value changes, navigation and dialogs, and report unavailable or incompatible programs through `OnError`.
- Android, HarmonyOS, watchOS and mini programs do not shade canvases, nor does a browser without WebGL 2 or a device without the GPU API the platform shades with: they draw shaded images plain and `DrawShader` nothing. `cx.Env().SupportsCanvasShaders()` reports it, so draw the effect another way where it is false, and test that path headless with `nsgotest.NoCanvasShaders()`.

`core.CompileWGSL` takes up to 64 KiB of WGSL source for views and effects. For full render or compute pipelines, `gpu.CompileWGSL` takes up to 256 KiB to leave room for composed shader libraries. Both limits count all source bytes, including comments, whitespace and unused helpers.

WGSL refuses some operators beside each other without parentheses, and so does NSGo on every platform: write `(a && b) || c`, `(flags & 1u) == 0u` and `(x + 1u) << 2u`.

### Precompiling shaders

Compiling Kage shaders from source at run time links Go's `go/parser`, `go/ast` and `go/scanner` into the binary. To avoid that cost on the web and skip startup parsing, precompile `.kage` or `.wgsl` files to binary IR with `nsgo shader` and embed the `.nsgoir` output:

```go
//go:generate go tool nsgo shader tint.kage

//go:embed tint.nsgoir
var tintIR []byte

var tintProgram = core.MustLoadShaderIR(tintIR)
```

Use `core.LoadShaderIR` / `core.MustLoadShaderIR` for view, canvas and effect shaders, and `gpu.LoadShaderIR` / `gpu.MustLoadShaderIR` for GPU render and compute pipelines. When a release build (`nsgo build`) has no runtime Kage compilation calls (`core.CompileShader`, `core.MustCompileShader`, `gpu.CompileKage`), the tool passes `nsgo_nokage` automatically so `go/parser`, `go/ast`, `go/scanner` and `internal/shader` are left out, while `nsgo dev`, `nsgo test` and editors keep source compilation for hot reload.

## Exporting a drawing

`cx.RenderDrawing(d, size, scale, done)` turns a drawing into an `image.Image` without a window, ready to save as PNG. `cx.Env().CanRenderDrawings()` says whether the platform supports it. Record the drawing with `cx.NewDrawing()`, which measures text with the platform's fonts as a canvas does, so centered and wrapped text lands where it would on screen.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
