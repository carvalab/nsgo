---
title: 畫布與著色器
description: 繪製 2D 圖形，以及用 GPU 著色器填充檢視。
group: 核心概念
order: 31
---

## 畫布

`core.Canvas` 繪製 2D 圖形，類似網頁的 `<canvas>`。它讀取的 訊號 或畫布尺寸變化時，`Draw` 會重新執行。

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

繪製 API 參照網頁的 `CanvasRenderingContext2D`：路徑、填充、描邊、漸變、裁剪、陰影、文字和圖片。

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` 讀取 SVG 路徑資料。`Path` 可以測量、擷取和取樣，用於沿路徑做動畫。
- `FillFromView` 和 `StrokeFromView` 從主題取色。
- `Em` 以字型的 em 為單位設定畫布尺寸，讓它隨文字縮放。

### 柔和的陰影和漸層

螢幕顏色每個色版只有 256 級，因此又寬又淡的陰影或漸層可能露出色階。`SetDither(true)` 用不到一級的固定圖案把它們藏起來：

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

預設關閉。抖動哪些內容取決於平台，其餘部分照常繪製：

| 平台 | 陰影 | 漸層 | 著色器填充 |
| --- | --- | --- | --- |
| Linux | 是 | 是 | 是 |
| Apple 平台 | 是 | 系統已自行抖動 | 是 |
| Windows | 否 | 否 | 是 |
| Web | 否 | 由瀏覽器決定 | 是 |
| Android、鴻蒙、小程式 | 否 | 否 | 否 |

- 純色保持精確。漸層或著色器中保持不變的半透明顏色，可能在最接近的兩級之間交替。
- 在 Apple 平台上，只有使用預設的合成操作 source-over 時才會抖動陰影。

## 文字與圖片

- `FillTextBox` 在指定寬度內換行；`MeasureText` 用應用程式的字型測量文字。
- `DrawImage` 和 `DrawSVGIn` 繪製圖片：

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` 讓畫素畫保持銳利。
- `DrawAtlas` 從一張圖中繪製多個精靈；`DrawVertices` 繪製帶紋理的網格；`DrawTintedImage` 給圖片著色。
- `SetTextRendering(core.TextRenderingGeometricPrecision)` 讓移動的文字平滑移動，而不是對齊畫素跳動。

## 無障礙

`Drawing.Node` 給繪製的一部分（比如圖表的柱子或滑桿）命名，讓螢幕閱讀器和測試找到它：

```go
d.Node(core.CanvasNode{
	ID:        "volume",
	Bounds:    core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}},
	Role:      core.RoleAdjustable,
	Label:     "音量",
	Hint:      "上下滑動調整音量",
	Value:     level,
	Min:       0,
	Max:       100,
	Step:      10,
	ValueText: fmt.Sprintf("%.0f%%", level),
})
```

## 解析度

`ResolutionScale` 用更少的畫素繪製再拉伸，就像遊戲的畫質設定：

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 低畫質時為 0.5
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## 離屏影象

`cx.NewOffscreenImage` 繪製一次影象，之後的幀直接複用，直到 `Invalidate()`：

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

## 動畫參數

`Drawing.Bind` 把參數繫結到動畫值，平台每幀重繪它，不需要執行 `Draw`：

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## 著色器

`core.Shader` 用 GPU 片段著色器填充檢視，用 Go 語法或 WGSL 編寫。`Uniforms` 設定變數，`Images` 最多提供四張紋理。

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

- `RenderScale` 以視圖每邊像素的一定比例（大於 0、至多 1）繪製影格，再拉伸鋪滿盒子：漸層、雲這類柔和的背景，用一半的像素看起來一樣，GPU 的工作只有四分之一。
- `FrameRate` 限制 WGSL 程式的 `nsh.time` 每秒前進的次數，讓緩慢變化的背景少重繪幾次：動畫速度不變，尺寸、uniform 或圖片的變化仍會立即繪製。時間按螢幕影格前進，因此在 60 Hz 螢幕上設為 24 時每秒繪製 20 次。
- 畫布也能使用著色器：`d.DrawShader` 給矩形著色，`d.SetShader` 給之後繪製的圖片著色，比如來自距離場圖集的字形：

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

- `core.ShaderEffect` 讓子元素經過著色器繪製；`core.ShaderTransition` 和 `core.TransitionShader` 在兩張畫面之間做動畫，用於導覽和對話框。
- Android、鴻蒙、watchOS 和小程式不支援畫布著色。

## 匯出繪製

`cx.RenderDrawing(d, size, scale, done)` 不需要視窗就把繪製轉成 `image.Image`，可以儲存為 PNG。`cx.Env().CanRenderDrawings()` 說明平台是否支援。用 `cx.NewDrawing()` 記錄這個繪製，它像畫布一樣用平台的字型測量文字，置中和換行的文字會落在螢幕上相同的位置。

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
