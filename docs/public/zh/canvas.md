---
title: 画布与着色器
description: 绘制 2D 图形，以及用 GPU 着色器填充视图。
group: 核心概念
order: 31
---

## 画布

`core.Canvas` 绘制 2D 图形，类似网页的 `<canvas>`。它读取的 signal 或画布尺寸变化时，`Draw` 会重新运行。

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

绘制 API 参照网页的 `CanvasRenderingContext2D`：路径、填充、描边、渐变、裁剪、阴影、文字和图片。

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` 读取 SVG 路径数据。`Path` 可以测量、截取和采样，用于沿路径做动画。
- `FillFromView` 和 `StrokeFromView` 从主题取色。
- `Em` 以字体的 em 为单位设置画布尺寸，让它随文字缩放。

### 柔和的阴影和渐变

屏幕颜色每个通道只有 256 级，因此又宽又淡的阴影或渐变可能露出色阶。`SetDither(true)` 用不到一级的固定图案把它们藏起来：

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

默认关闭。抖动哪些内容取决于平台，其余部分照常绘制：

| 平台 | 阴影 | 渐变 | 着色器填充 |
| --- | --- | --- | --- |
| Linux | 是 | 是 | 是 |
| Apple 平台 | 是 | 系统已自行抖动 | 是 |
| Windows | 否 | 否 | 是 |
| Web | 否 | 由浏览器决定 | 是 |
| Android、鸿蒙、小程序 | 否 | 否 | 否 |

- 纯色保持精确。渐变或着色器中保持不变的半透明颜色，可能在最接近的两级之间交替。
- 在 Apple 平台上，只有使用默认的合成操作 source-over 时才会抖动阴影。

## 文字与图片

- `FillTextBox` 在指定宽度内换行；`MeasureText` 用应用的字体测量文字。
- `DrawImage` 和 `DrawSVGIn` 绘制图片：

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` 让像素画保持锐利。
- `DrawAtlas` 从一张图中绘制多个精灵；`DrawVertices` 绘制带纹理的网格；`DrawTintedImage` 给图片着色。透明黑（如 `core.RGBA(0x000000, 0)` 或 `core.ParseColor("transparent")`）就是 `core.Color` 的零值，`AtlasSprite.Color` 和 `CanvasVertex.Color` 把它当作不透明白色：要什么都不画，请用 `core.RGBA(0xffffff, 0)`。
- `SetTextRendering(core.TextRenderingGeometricPrecision)` 让移动的文字平滑移动，而不是对齐像素跳动。

## 无障碍

`Drawing.Node` 给绘制的一部分（比如图表的柱子或滑块）命名，让屏幕阅读器和测试找到它：

```go
d.Node(core.CanvasNode{
	ID:        "volume",
	Bounds:    core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}},
	Role:      core.RoleAdjustable,
	Label:     "音量",
	Hint:      "上下滑动调整音量",
	Value:     level,
	Min:       0,
	Max:       100,
	Step:      10,
	ValueText: fmt.Sprintf("%.0f%%", level),
})
```

## 分辨率

`ResolutionScale` 用更少的像素绘制再拉伸，就像游戏的画质设置：

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 低画质时为 0.5
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## 离屏图像

`cx.NewOffscreenImage` 绘制一次图像，之后的帧直接复用，直到 `Invalidate()`：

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

## 动画参数

`Drawing.Bind` 把参数绑定到动画值，平台每帧重绘它，不需要运行 `Draw`：

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## 着色器

`core.Shader` 用 GPU 片段着色器填充视图，用 Go 语法或 WGSL 编写。`Uniforms` 设置变量，`Images` 最多提供四张纹理。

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

- `RenderScale` 以视图每边像素的一定比例（大于 0、至多 1）绘制帧，再拉伸铺满盒子：渐变、云这类柔和的背景，用一半的像素看起来一样，GPU 的工作只有四分之一。
- `FrameRate` 限制 WGSL 程序的 `nsh.time` 每秒前进的次数，让缓慢变化的背景少重绘几次：动画速度不变，尺寸、uniform 或图片的变化仍会立即绘制。时间按屏幕帧前进，因此在 60 Hz 屏幕上设为 24 时每秒绘制 20 次。
- 画布也能使用着色器：`d.DrawShader` 给矩形着色，`d.SetShader` 给之后绘制的图片着色，比如来自距离场图集的字形：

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

- `core.ShaderEffect` 让子元素经过着色器绘制；`core.ShaderTransition` 和 `core.TransitionShader` 在两张画面之间做动画，用于导航和对话框。
- Android、鸿蒙、watchOS 和小程序不支持画布着色。

## 导出绘制

`cx.RenderDrawing(d, size, scale, done)` 不需要窗口就把绘制转成 `image.Image`，可以保存为 PNG。`cx.Env().CanRenderDrawings()` 说明平台是否支持。用 `cx.NewDrawing()` 记录这个绘制，它像画布一样用平台的字体测量文本，居中和换行的文本会落在屏幕上相同的位置。

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
