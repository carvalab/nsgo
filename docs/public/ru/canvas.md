---
title: Холст и шейдеры
description: Рисуйте 2D-графику и заполняйте представление GPU-шейдером.
group: Основные концепции
order: 31
---

## Холст

`core.Canvas` рисует 2D-графику, как `<canvas>` веб-страницы. `Draw` выполняется снова, когда меняется прочитанный им сигнал или размер холста.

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

API рисования следует веб-интерфейсу `CanvasRenderingContext2D`: контуры, заливки, обводки, градиенты, обрезка, тени, текст и изображения.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` читает данные контура SVG. `Path` умеет измерять, обрезать и опрашивать себя, чтобы анимировать движение вдоль него.
- `FillFromView` и `StrokeFromView` берут цвета из темы.
- `Em` задаёт размер холста в em шрифта, чтобы он масштабировался с текстом.

### Мягкие тени и градиенты

На широкой бледной тени или градиенте могут быть видны ступени, ведь у цветов экрана 256 уровней на канал. `SetDither(true)` скрывает их постоянным узором меньше одного уровня:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

По умолчанию выключено. Что именно сглаживается, зависит от платформы; остальное рисуется как без этой настройки:

| Платформа | Тени | Градиенты | Заливки шейдером |
| --- | --- | --- | --- |
| Linux | Да | Да | Да |
| Платформы Apple | Да | Уже делает система | Да |
| Windows | Нет | Нет | Да |
| Веб | Нет | Зависит от браузера | Да |
| Android, HarmonyOS, мини-программы | Нет | Нет | Нет |

- Сплошные цвета остаются точными. Полупрозрачный цвет, который градиент или шейдер держит постоянным, может чередоваться между двумя ближайшими уровнями.
- На платформах Apple тень сглаживается только при операции наложения по умолчанию, source-over.

## Текст и изображения

- `FillTextBox` переносит текст по ширине; `MeasureText` измеряет его шрифтами приложения.
- `DrawImage` и `DrawSVGIn` рисуют изображения:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` сохраняет чёткость пиксель-арта.
- `DrawAtlas` рисует много спрайтов из одного изображения; `DrawVertices` рисует текстурированную сетку; `DrawTintedImage` тонирует изображение.
- `SetTextRendering(core.TextRenderingGeometricPrecision)` позволяет движущемуся тексту скользить, а не прыгать по пикселям.

## Доступность

`Drawing.Node` называет часть рисунка, например столбец графика или ползунок, чтобы её находили экранные дикторы и тесты:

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

## Разрешение

`ResolutionScale` рисует меньшим числом пикселей и растягивает их, как настройка качества в игре:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Внеэкранные изображения

`cx.NewOffscreenImage` один раз рисует в изображение, которое следующие кадры переиспользуют до `Invalidate()`:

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

## Анимированные аргументы

`Drawing.Bind` привязывает аргумент к анимированному значению, чтобы платформа перерисовывала его каждый кадр без вызова `Draw`:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Шейдеры

`core.Shader` заполняет представление фрагментным шейдером GPU, написанным в синтаксисе Go или на WGSL. `Uniforms` задаёт его переменные, а `Images` даёт ему до четырёх текстур.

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

- `RenderScale` рисует кадры с долей пикселей представления по каждой стороне, от больше 0 до 1, растянутые по рамке: мягкий фон, например градиент или облака, выглядит так же при половине пикселей за четверть работы GPU.
- `FrameRate` ограничивает, сколько раз в секунду продвигается `nsh.time` WGSL-программы, чтобы медленный фон перерисовывался реже: анимация сохраняет скорость, а изменение размера, uniform-переменных или изображений по-прежнему отрисовывается сразу. Время продвигается по кадрам дисплея, поэтому при значении 24 на экране 60 Гц получается 20 отрисовок в секунду.
- Холст тоже умеет затенять: `d.DrawShader` затеняет прямоугольник, а `d.SetShader` — изображения, нарисованные после него, например глифы из атласа поля расстояний:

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

- `core.ShaderEffect` рисует своих детей через шейдер; `core.ShaderTransition` и `core.TransitionShader` анимируют переход между двумя картинками, для навигации и диалогов.
- Android, HarmonyOS, watchOS и мини-программы не затеняют холсты.

## Экспорт рисунка

`cx.RenderDrawing(d, size, scale, done)` превращает рисунок в `image.Image` без окна, готовый к сохранению в PNG. `cx.Env().CanRenderDrawings()` сообщает, поддерживает ли это платформа. Записывайте рисунок через `cx.NewDrawing()`: он измеряет текст шрифтами платформы, как холст, поэтому центрированный и перенесённый текст оказывается там же, где на экране.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
