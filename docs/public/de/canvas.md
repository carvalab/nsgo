---
title: Leinwand und Shader
description: 2D-Grafik zeichnen und eine View mit einem GPU-Shader füllen.
group: Kernkonzepte
order: 31
---

## Eine Leinwand

`core.Canvas` zeichnet 2D-Grafik, wie das `<canvas>` einer Webseite. `Draw` läuft erneut, wenn sich ein gelesenes Signal oder die Größe der Leinwand ändert.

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

Die Zeichen-API folgt dem `CanvasRenderingContext2D` des Webs: Pfade, Füllungen, Konturen, Verläufe, Beschneidung, Schatten, Text und Bilder.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` liest SVG-Pfaddaten. Ein `Path` kann sich vermessen, kürzen und abtasten, um entlang zu animieren.
- `FillFromView` und `StrokeFromView` nehmen Farben aus dem Theme.
- `Em` bemisst eine Leinwand in Em der Schrift, sodass sie mit dem Text skaliert.

### Weiche Schatten und Verläufe

Ein breiter, schwacher Schatten oder Verlauf kann Stufen zeigen, da die Farben eines Bildschirms 256 Stufen je Kanal haben. `SetDither(true)` verbirgt sie mit einem festen Muster von weniger als einer Stufe:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

Standardmäßig ist es aus. Was gerastert wird, hängt von der Plattform ab; der Rest wird wie ohne die Einstellung gezeichnet:

| Plattform | Schatten | Verläufe | Shader-Füllungen |
| --- | --- | --- | --- |
| Linux | Ja | Ja | Ja |
| Apple-Plattformen | Ja | Macht das System bereits | Ja |
| Windows | Nein | Nein | Ja |
| Web | Nein | Entscheidet der Browser | Ja |
| Android, HarmonyOS, Miniprogramme | Nein | Nein | Nein |

- Volltonfarben bleiben exakt. Eine durchscheinende Farbe, die ein Verlauf oder Shader konstant hält, kann zwischen ihren zwei nächsten Stufen wechseln.
- Auf Apple-Plattformen wird ein Schatten nur unter der Standard-Kompositionsoperation source-over gerastert.

## Text und Bilder

- `FillTextBox` bricht Text bei einer Breite um; `MeasureText` misst ihn mit den Schriften der App.
- `DrawImage` und `DrawSVGIn` zeichnen Bilder:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` hält Pixel-Art scharf.
- `DrawAtlas` zeichnet viele Sprites aus einem Bild; `DrawVertices` zeichnet ein texturiertes Netz; `DrawTintedImage` tönt eines.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` lässt bewegten Text gleiten, statt an Pixeln einzurasten.

## Barrierefreiheit

`Drawing.Node` benennt einen Teil der Zeichnung, etwa den Balken eines Diagramms oder einen Schieberegler, damit Screenreader und Tests ihn finden:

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

## Auflösung

`ResolutionScale` zeichnet mit weniger Pixeln und streckt sie, wie die Qualitätseinstellung eines Spiels:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Offscreen-Bilder

`cx.NewOffscreenImage` zeichnet einmal in ein Bild, das spätere Frames wiederverwenden, bis `Invalidate()`:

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

## Animierte Argumente

`Drawing.Bind` bindet ein Argument an einen animierten Wert, sodass die Plattform es in jedem Frame neu zeichnet, ohne `Draw` auszuführen:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shader

`core.Shader` füllt eine View mit einem GPU-Fragment-Shader, geschrieben in Go-Syntax oder WGSL. `Uniforms` setzt seine Variablen, und `Images` gibt ihm bis zu vier Texturen.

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

- `RenderScale` zeichnet die Frames mit einem Anteil der Pixel der Ansicht je Seite, über 0 bis 1, über die Box gestreckt: Ein weicher Hintergrund, etwa ein Verlauf oder Wolken, sieht mit halb so vielen Pixeln gleich aus, für ein Viertel der GPU-Arbeit.
- `FrameRate` begrenzt, wie oft pro Sekunde `nsh.time` eines WGSL-Programms fortschreitet, damit ein langsamer Hintergrund seltener neu zeichnet: Die Animation behält ihr Tempo, und eine Änderung von Größe, Uniforms oder Bildern wird weiterhin sofort gezeichnet. Die Zeit schreitet mit den Display-Frames fort, daher zeichnet 24 auf einem 60-Hz-Bildschirm 20-mal pro Sekunde.
- Auch eine Leinwand kann schattieren: `d.DrawShader` schattiert ein Rechteck, und `d.SetShader` schattiert die danach gezeichneten Bilder, etwa Glyphen aus einem Distanzfeld-Atlas:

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

- `core.ShaderEffect` zeichnet seine Kinder durch einen Shader; `core.ShaderTransition` und `core.TransitionShader` animieren zwischen zwei Bildern, für Navigation und Dialoge.
- Android, HarmonyOS, watchOS und Miniprogramme schattieren keine Leinwände.

## Eine Zeichnung exportieren

`cx.RenderDrawing(d, size, scale, done)` macht aus einer Zeichnung ohne Fenster ein `image.Image`, bereit zum Speichern als PNG. `cx.Env().CanRenderDrawings()` sagt, ob die Plattform es unterstützt. Nimm die Zeichnung mit `cx.NewDrawing()` auf, das Text wie eine Leinwand mit den Schriften der Plattform misst, damit zentrierter und umbrochener Text dort landet, wo er auf dem Bildschirm stünde.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
