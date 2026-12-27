---
title: Canvas e shaders
description: Desenhe gráficos 2D e preencha uma view com um shader de GPU.
group: Conceitos principais
order: 31
---

## Um canvas

`core.Canvas` desenha gráficos 2D, como o `<canvas>` de uma página web. `Draw` roda de novo quando um sinal que ele lê ou o tamanho do canvas muda.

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

A API de desenho segue o `CanvasRenderingContext2D` da web: caminhos, preenchimentos, traços, gradientes, recorte, sombras, texto e imagens.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` lê dados de caminho SVG. Um `Path` pode se medir, cortar e amostrar, para animar ao longo dele.
- `FillFromView` e `StrokeFromView` pegam cores do tema.
- `Em` dimensiona um canvas em ems da fonte, para ele acompanhar o texto.

### Sombras e gradientes suaves

Uma sombra ou um gradiente largo e tênue pode mostrar degraus, pois as cores de uma tela têm 256 níveis por canal. `SetDither(true)` os esconde com um padrão fixo de menos de um nível:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

Vem desativado por padrão. O que ele pontilha depende da plataforma; o resto é desenhado como sem ele:

| Plataforma | Sombras | Gradientes | Preenchimentos com shader |
| --- | --- | --- | --- |
| Linux | Sim | Sim | Sim |
| Plataformas da Apple | Sim | O sistema já faz | Sim |
| Windows | Não | Não | Sim |
| Web | Não | Depende do navegador | Sim |
| Android, HarmonyOS, miniprogramas | Não | Não | Não |

- Cores sólidas continuam exatas. Uma cor translúcida que um gradiente ou shader mantém constante pode alternar entre seus dois níveis mais próximos.
- Nas plataformas da Apple, uma sombra só é pontilhada na operação de composição padrão, source-over.

## Texto e imagens

- `FillTextBox` quebra o texto em uma largura; `MeasureText` o mede com as fontes do app.
- `DrawImage` e `DrawSVGIn` desenham imagens:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` mantém pixel art nítida.
- `DrawAtlas` desenha muitos sprites a partir de uma imagem; `DrawVertices` desenha uma malha texturizada; `DrawTintedImage` tinge uma.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` faz o texto em movimento deslizar em vez de pular entre pixels.

## Acessibilidade

`Drawing.Node` nomeia uma parte do desenho, como a barra de um gráfico ou um controle deslizante, para leitores de tela e testes a encontrarem:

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

## Resolução

`ResolutionScale` desenha com menos pixels e os estica, como a configuração de qualidade de um jogo:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Imagens fora da tela

`cx.NewOffscreenImage` desenha uma vez em uma imagem que os quadros seguintes reutilizam, até `Invalidate()`:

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

`Drawing.Bind` liga um argumento a um valor animado, para a plataforma redesenhá-lo a cada quadro sem executar `Draw`:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shaders

`core.Shader` preenche uma view com um fragment shader de GPU, escrito em sintaxe Go ou WGSL. `Uniforms` define suas variáveis, e `Images` lhe dá até quatro texturas.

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

- `RenderScale` desenha os quadros com uma fração dos pixels da view por lado, de acima de 0 a 1, esticados sobre a caixa: um fundo suave, como um degradê ou nuvens, fica igual com metade dos pixels por um quarto do trabalho da GPU.
- `FrameRate` limita quantas vezes por segundo o `nsh.time` de um programa WGSL avança, para que um fundo lento seja redesenhado menos vezes: a animação mantém a velocidade, e uma mudança de tamanho, uniforms ou imagens continua a ser desenhada de imediato. O tempo avança nos quadros da tela, então 24 desenha 20 vezes por segundo em uma tela de 60 Hz.
- Um canvas também pode sombrear: `d.DrawShader` sombreia um retângulo, e `d.SetShader` sombreia as imagens desenhadas depois, como glifos de um atlas de campo de distância:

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

- `core.ShaderEffect` desenha seus filhos através de um shader; `core.ShaderTransition` e `core.TransitionShader` animam entre duas imagens, para navegação e diálogos.
- Android, HarmonyOS, watchOS e miniprogramas não sombreiam canvas.

## Exportar um desenho

`cx.RenderDrawing(d, size, scale, done)` transforma um desenho em `image.Image` sem janela, pronto para salvar como PNG. `cx.Env().CanRenderDrawings()` diz se a plataforma oferece suporte. Grave o desenho com `cx.NewDrawing()`, que mede o texto com as fontes da plataforma como um canvas faz, para que o texto centralizado ou quebrado fique onde ficaria na tela.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
