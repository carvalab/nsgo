---
title: Canevas et shaders
description: Dessiner des graphismes 2D, et remplir une vue avec un shader GPU.
group: Concepts clés
order: 31
---

## Un canevas

`core.Canvas` dessine des graphismes 2D, comme le `<canvas>` d'une page web. `Draw` se réexécute quand un signal qu'il lit ou la taille du canevas change.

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

L'API de dessin suit le `CanvasRenderingContext2D` du web : tracés, remplissages, contours, dégradés, découpe, ombres, texte et images.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` lit des données de tracé SVG. Un `Path` peut se mesurer, se rogner et s'échantillonner, pour animer le long de lui.
- `FillFromView` et `StrokeFromView` prennent les couleurs du thème.
- `Em` dimensionne un canevas en em de la police, pour qu'il suive le texte.

### Ombres et dégradés doux

Une ombre ou un dégradé large et pâle peut laisser voir des paliers, car les couleurs d'un écran ont 256 niveaux par canal. `SetDither(true)` les masque avec un motif fixe de moins d'un niveau :

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

Il est désactivé par défaut. Ce qu'il trame dépend de la plateforme ; le reste est dessiné comme sans lui :

| Plateforme | Ombres | Dégradés | Remplissages par shader |
| --- | --- | --- | --- |
| Linux | Oui | Oui | Oui |
| Plateformes Apple | Oui | Le système le fait déjà | Oui |
| Windows | Non | Non | Oui |
| Web | Non | Selon le navigateur | Oui |
| Android, HarmonyOS, mini-programmes | Non | Non | Non |

- Les couleurs unies restent exactes. Une couleur translucide qu'un dégradé ou un shader garde constante peut alterner entre ses deux niveaux les plus proches.
- Sur les plateformes Apple, une ombre n'est tramée qu'avec l'opération de composition par défaut, source-over.

## Texte et images

- `FillTextBox` passe le texte à la ligne à une largeur ; `MeasureText` le mesure avec les polices de l'application.
- `DrawImage` et `DrawSVGIn` dessinent des images :

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` garde le pixel art net.
- `DrawAtlas` dessine de nombreux sprites depuis une image ; `DrawVertices` dessine un maillage texturé ; `DrawTintedImage` en teinte une.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` laisse le texte en mouvement glisser au lieu de s'accrocher aux pixels.

## Accessibilité

`Drawing.Node` nomme une partie du dessin, comme la barre d'un graphique ou un curseur, pour que lecteurs d'écran et tests la trouvent :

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

## Résolution

`ResolutionScale` dessine avec moins de pixels et les étire, comme le réglage de qualité d'un jeu :

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Images hors écran

`cx.NewOffscreenImage` dessine une fois dans une image que les images suivantes réutilisent, jusqu'à `Invalidate()` :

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

## Arguments animés

`Drawing.Bind` lie un argument à une valeur animée, pour que la plateforme le redessine à chaque image sans exécuter `Draw` :

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shaders

`core.Shader` remplit une vue avec un fragment shader GPU, écrit en syntaxe Go ou en WGSL. `Uniforms` fixe ses variables, et `Images` lui donne jusqu'à quatre textures.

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

- `RenderScale` dessine les images à une part des pixels de la vue par côté, de plus de 0 à 1, étirées sur la boîte : un fond doux, comme un dégradé ou des nuages, a le même aspect avec deux fois moins de pixels par côté pour un quart du travail du GPU.
- `FrameRate` limite le nombre de fois par seconde où le `nsh.time` d'un programme WGSL avance, pour qu'un fond lent soit redessiné moins souvent : l'animation garde sa vitesse, et un changement de taille, d'uniforms ou d'images est toujours dessiné aussitôt. Il avance avec les images de l'écran, donc 24 dessine 20 fois par seconde sur un écran à 60 Hz.
- Un canevas peut aussi ombrer : `d.DrawShader` ombre un rectangle, et `d.SetShader` ombre les images dessinées ensuite, comme les glyphes d'un atlas en champ de distance :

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

- `core.ShaderEffect` dessine ses enfants à travers un shader ; `core.ShaderTransition` et `core.TransitionShader` animent le passage entre deux images, pour la navigation et les dialogues.
- Android, HarmonyOS, watchOS et les mini-programmes n'ombrent pas les canevas.

## Exporter un dessin

`cx.RenderDrawing(d, size, scale, done)` transforme un dessin en `image.Image` sans fenêtre, prête à enregistrer en PNG. `cx.Env().CanRenderDrawings()` dit si la plateforme le prend en charge. Enregistrez le dessin avec `cx.NewDrawing()`, qui mesure le texte avec les polices de la plateforme comme un canevas, pour que le texte centré ou renvoyé à la ligne tombe là où il serait à l'écran.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
