---
title: Lienzo y shaders
description: Dibuja gráficos 2D y rellena una vista con un shader de GPU.
group: Conceptos básicos
order: 31
---

## Un lienzo

`core.Canvas` dibuja gráficos 2D, como el `<canvas>` de una página web. `Draw` se vuelve a ejecutar cuando cambia una señal que lee o el tamaño del lienzo.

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

La API de dibujo sigue el `CanvasRenderingContext2D` de la web: trazados, rellenos, trazos, degradados, recortes, sombras, texto e imágenes.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` lee datos de trazado SVG. Un `Path` puede medirse, recortarse y muestrearse, para animar a lo largo de él.
- `FillFromView` y `StrokeFromView` toman los colores del tema.
- `Em` dimensiona un lienzo en ems de la fuente, para que escale con el texto.

### Sombras y degradados suaves

Una sombra o un degradado ancho y tenue puede mostrar escalones, ya que los colores de una pantalla tienen 256 niveles por canal. `SetDither(true)` los oculta con un patrón fijo de menos de un nivel:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

Está desactivado por defecto. Lo que trama depende de la plataforma; el resto se dibuja como sin él:

| Plataforma | Sombras | Degradados | Rellenos con shader |
| --- | --- | --- | --- |
| Linux | Sí | Sí | Sí |
| Plataformas de Apple | Sí | Ya lo hace el sistema | Sí |
| Windows | No | No | Sí |
| Web | No | Depende del navegador | Sí |
| Android, HarmonyOS, miniprogramas | No | No | No |

- Los colores sólidos quedan exactos. Un color translúcido que un degradado o shader mantiene constante puede alternar entre sus dos niveles más cercanos.
- En las plataformas de Apple, una sombra solo se trama con la operación de composición predeterminada, source-over.

## Texto e imágenes

- `FillTextBox` ajusta el texto a un ancho; `MeasureText` lo mide con las fuentes de la app.
- `DrawImage` y `DrawSVGIn` dibujan imágenes:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` mantiene nítido el pixel art.
- `DrawAtlas` dibuja muchos sprites de una imagen; `DrawVertices` dibuja una malla con textura; `DrawTintedImage` tiñe una.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` deja que el texto en movimiento se deslice en vez de saltar entre píxeles.

## Accesibilidad

`Drawing.Node` nombra una parte del dibujo, como una barra de un gráfico o un deslizador, para que los lectores de pantalla y las pruebas la encuentren:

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

## Resolución

`ResolutionScale` dibuja con menos píxeles y los estira, como el ajuste de calidad de un juego:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Imágenes fuera de pantalla

`cx.NewOffscreenImage` dibuja una vez en una imagen que reutilizan los fotogramas siguientes, hasta `Invalidate()`:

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

## Argumentos animados

`Drawing.Bind` vincula un argumento a un valor animado, para que la plataforma lo redibuje en cada fotograma sin ejecutar `Draw`:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shaders

`core.Shader` rellena una vista con un shader de fragmentos de GPU, escrito en sintaxis Go o WGSL. `Uniforms` fija sus variables, e `Images` le da hasta cuatro texturas.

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

- `RenderScale` dibuja los fotogramas con una fracción de los píxeles de la vista por lado, de más de 0 a 1, estirados sobre la caja: un fondo suave, como un degradado o nubes, se ve igual con la mitad de píxeles por una cuarta parte del trabajo de la GPU.
- `FrameRate` limita cuántas veces por segundo avanza el `nsh.time` de un programa WGSL, para que un fondo lento se redibuje menos: la animación mantiene su velocidad y un cambio de tamaño, uniforms o imágenes se sigue dibujando al momento. Avanza con los fotogramas de la pantalla, así que 24 dibuja 20 veces por segundo en una pantalla de 60 Hz.
- Un lienzo también puede sombrear: `d.DrawShader` sombrea un rectángulo, y `d.SetShader` sombrea las imágenes dibujadas después, como glifos de un atlas de campo de distancia:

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

- `core.ShaderEffect` dibuja sus hijos a través de un shader; `core.ShaderTransition` y `core.TransitionShader` animan entre dos imágenes, para la navegación y los diálogos.
- Android, HarmonyOS, watchOS y los miniprogramas no sombrean lienzos.

## Exportar un dibujo

`cx.RenderDrawing(d, size, scale, done)` convierte un dibujo en un `image.Image` sin ventana, listo para guardar como PNG. `cx.Env().CanRenderDrawings()` indica si la plataforma lo admite. Graba el dibujo con `cx.NewDrawing()`, que mide el texto con las fuentes de la plataforma como lo hace un lienzo, para que el texto centrado o ajustado quede donde estaría en pantalla.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
