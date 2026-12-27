---
title: キャンバスとシェーダー
description: 2D グラフィックスを描き、GPU シェーダーでビューを塗る。
group: コアコンセプト
order: 31
---

## キャンバス

`core.Canvas` は Web ページの `<canvas>` のように 2D グラフィックスを描きます。読んでいるシグナルかキャンバスのサイズが変わると `Draw` が再実行されます。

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

描画 API は Web の `CanvasRenderingContext2D` に倣っています。パス、塗り、線、グラデーション、クリップ、影、テキスト、画像です。

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` は SVG のパスデータを読みます。`Path` は計測、切り取り、サンプリングができ、パスに沿ったアニメーションに使えます。
- `FillFromView` と `StrokeFromView` はテーマから色を取ります。
- `Em` はフォントの em でキャンバスのサイズを決め、文字と一緒に拡大縮小させます。

### なめらかな影とグラデーション

画面の色は 1 チャンネル 256 段階なので、広く淡い影やグラデーションには段差が見えることがあります。`SetDither(true)` は 1 段階未満の固定パターンで段差を隠します。

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

既定ではオフです。ディザリングの対象はプラットフォームによって異なり、それ以外はこの設定がないときと同じように描かれます。

| プラットフォーム | 影 | グラデーション | シェーダー塗り |
| --- | --- | --- | --- |
| Linux | はい | はい | はい |
| Apple プラットフォーム | はい | システムがすでに行います | はい |
| Windows | いいえ | いいえ | はい |
| Web | いいえ | ブラウザーによります | はい |
| Android、HarmonyOS、ミニプログラム | いいえ | いいえ | いいえ |

- 単色は正確なままです。グラデーションやシェーダーが一定に保つ半透明の色は、最も近い 2 つの段階を交互にとることがあります。
- Apple プラットフォームでは、既定の合成操作 source-over のときだけ影をディザリングします。

## テキストと画像

- `FillTextBox` は幅でテキストを折り返し、`MeasureText` はアプリのフォントで測ります。
- `DrawImage` と `DrawSVGIn` は画像を描きます。

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` はピクセルアートをくっきり保ちます。
- `DrawAtlas` は 1 枚の画像から多数のスプライトを、`DrawVertices` はテクスチャ付きメッシュを描き、`DrawTintedImage` は画像に色を付けます。
- `SetTextRendering(core.TextRenderingGeometricPrecision)` は動くテキストをピクセルにスナップさせず滑らかにします。

## アクセシビリティ

`Drawing.Node` はグラフの棒やスライダーなど描画の一部に名前を付け、スクリーンリーダーとテストから見つけられるようにします。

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

## 解像度

`ResolutionScale` はゲームの画質設定のように、少ないピクセルで描いて引き伸ばします。

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## オフスクリーン画像

`cx.NewOffscreenImage` は一度だけ画像に描き、`Invalidate()` するまで後のフレームで再利用します。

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

## アニメーションする引数

`Drawing.Bind` は引数をアニメーション値に結び付け、`Draw` を実行せずにプラットフォームが毎フレーム再描画します。

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## シェーダー

`core.Shader` は Go の構文か WGSL で書いた GPU のフラグメントシェーダーでビューを塗ります。`Uniforms` で変数を設定し、`Images` で最大 4 枚のテクスチャを渡します。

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

- `RenderScale` はビューのピクセルの一辺あたりの割合（0 より大きく 1 以下）でフレームを描き、ボックスに引き伸ばします。グラデーションや雲のような柔らかい背景なら、半分のピクセルでも見た目は同じで、GPU の仕事は 4 分の 1 になります。
- `FrameRate` は WGSL プログラムの `nsh.time` が 1 秒間に進む回数の上限を決め、ゆっくり動く背景の再描画を減らします。アニメーションの速さは変わらず、サイズ、uniform、画像の変更はすぐに描画されます。時間はディスプレイのフレームに合わせて進むため、60 Hz の画面で 24 を指定すると毎秒 20 回の描画になります。
- キャンバスでもシェーダーを使えます。`d.DrawShader` は矩形を塗り、`d.SetShader` はそのあとに描く画像（距離場アトラスのグリフなど）を塗ります。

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

- `core.ShaderEffect` は子をシェーダーを通して描き、`core.ShaderTransition` と `core.TransitionShader` はナビゲーションやダイアログで 2 つの画面の間をアニメーションします。
- Android、HarmonyOS、watchOS、ミニプログラムはキャンバスのシェーダーに対応しません。

## 描画の書き出し

`cx.RenderDrawing(d, size, scale, done)` はウィンドウなしで描画を `image.Image` にし、PNG で保存できます。`cx.Env().CanRenderDrawings()` で対応状況がわかります。描画は `cx.NewDrawing()` で記録します。キャンバスと同じくプラットフォームのフォントでテキストを測るので、中央揃えや折り返したテキストが画面上と同じ位置に来ます。

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
