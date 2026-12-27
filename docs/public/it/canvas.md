---
title: Canvas e shader
description: Disegna grafica 2D e riempi una vista con uno shader GPU.
group: Concetti chiave
order: 31
---

## Un canvas

`core.Canvas` disegna grafica 2D, come il `<canvas>` di una pagina web. `Draw` viene rieseguito quando cambia un segnale che legge o la dimensione del canvas.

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

L'API di disegno segue il `CanvasRenderingContext2D` del web: tracciati, riempimenti, contorni, sfumature, ritagli, ombre, testo e immagini.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` legge dati di tracciato SVG. Un `Path` può misurarsi, accorciarsi e campionarsi, per animare lungo di esso.
- `FillFromView` e `StrokeFromView` prendono i colori dal tema.
- `Em` dimensiona un canvas in em del font, così scala con il testo.

### Ombre e gradienti morbidi

Un'ombra o un gradiente ampio e tenue può mostrare dei gradini, perché i colori di uno schermo hanno 256 livelli per canale. `SetDither(true)` li nasconde con un motivo fisso inferiore a un livello:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

È disattivato per impostazione predefinita. Ciò che viene retinato dipende dalla piattaforma; il resto è disegnato come senza:

| Piattaforma | Ombre | Gradienti | Riempimenti con shader |
| --- | --- | --- | --- |
| Linux | Sì | Sì | Sì |
| Piattaforme Apple | Sì | Lo fa già il sistema | Sì |
| Windows | No | No | Sì |
| Web | No | Dipende dal browser | Sì |
| Android, HarmonyOS, miniprogrammi | No | No | No |

- I colori pieni restano esatti. Un colore traslucido che un gradiente o uno shader mantiene costante può alternarsi tra i suoi due livelli più vicini.
- Sulle piattaforme Apple, un'ombra viene retinata solo con l'operazione di composizione predefinita, source-over.

## Testo e immagini

- `FillTextBox` manda a capo il testo a una larghezza; `MeasureText` lo misura con i font dell'app.
- `DrawImage` e `DrawSVGIn` disegnano immagini:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` mantiene nitida la pixel art.
- `DrawAtlas` disegna molti sprite da un'immagine; `DrawVertices` disegna una mesh con texture; `DrawTintedImage` ne colora una.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` fa scivolare il testo in movimento invece di agganciarlo ai pixel.

## Accessibilità

`Drawing.Node` dà un nome a una parte del disegno, come la barra di un grafico o un cursore, perché screen reader e test la trovino:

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

## Risoluzione

`ResolutionScale` disegna con meno pixel e li allunga, come l'impostazione di qualità di un gioco:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Immagini fuori schermo

`cx.NewOffscreenImage` disegna una volta in un'immagine che i frame successivi riusano, fino a `Invalidate()`:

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

## Argomenti animati

`Drawing.Bind` lega un argomento a un valore animato, così la piattaforma lo ridisegna a ogni frame senza eseguire `Draw`:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shader

`core.Shader` riempie una vista con un fragment shader GPU, scritto in sintassi Go o in WGSL. `Uniforms` imposta le sue variabili, e `Images` gli dà fino a quattro texture.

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

- `RenderScale` disegna i fotogrammi con una frazione dei pixel della vista per lato, da oltre 0 a 1, stirati sul riquadro: uno sfondo morbido, come un gradiente o delle nuvole, appare uguale con metà dei pixel per un quarto del lavoro della GPU.
- `FrameRate` limita quante volte al secondo avanza il `nsh.time` di un programma WGSL, così uno sfondo lento viene ridisegnato meno spesso: l'animazione mantiene la sua velocità e un cambio di dimensione, uniform o immagini viene comunque disegnato subito. Avanza con i fotogrammi dello schermo, quindi 24 disegna 20 volte al secondo su uno schermo a 60 Hz.
- Anche un canvas può applicare shader: `d.DrawShader` ombreggia un rettangolo, e `d.SetShader` le immagini disegnate dopo, come i glifi di un atlante a campo di distanza:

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

- `core.ShaderEffect` disegna i figli attraverso uno shader; `core.ShaderTransition` e `core.TransitionShader` animano tra due immagini, per navigazione e dialoghi.
- Android, HarmonyOS, watchOS e i miniprogrammi non applicano shader ai canvas.

## Esportare un disegno

`cx.RenderDrawing(d, size, scale, done)` trasforma un disegno in un `image.Image` senza finestra, pronto da salvare in PNG. `cx.Env().CanRenderDrawings()` dice se la piattaforma lo supporta. Registra il disegno con `cx.NewDrawing()`, che misura il testo con i font della piattaforma come fa un canvas, così il testo centrato o a capo cade dove cadrebbe sullo schermo.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
