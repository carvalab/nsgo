---
title: 캔버스와 셰이더
description: 2D 그래픽을 그리고, GPU 셰이더로 뷰를 채웁니다.
group: 핵심 개념
order: 31
---

## 캔버스

`core.Canvas`는 웹 페이지의 `<canvas>`처럼 2D 그래픽을 그립니다. 읽는 시그널이나 캔버스 크기가 바뀌면 `Draw`가 다시 실행됩니다.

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

그리기 API는 웹의 `CanvasRenderingContext2D`를 따릅니다. 경로, 채우기, 선, 그라데이션, 클리핑, 그림자, 텍스트, 이미지입니다.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath`는 SVG 경로 데이터를 읽습니다. `Path`는 측정, 자르기, 샘플링이 가능해 경로를 따라 애니메이션할 수 있습니다.
- `FillFromView`와 `StrokeFromView`는 테마에서 색을 가져옵니다.
- `Em`은 글꼴의 em으로 캔버스 크기를 정해 글자와 함께 커지게 합니다.

### 부드러운 그림자와 그라데이션

화면의 색은 채널당 256단계라서 넓고 옅은 그림자나 그라데이션에는 계단이 보일 수 있습니다. `SetDither(true)`는 한 단계보다 작은 고정 패턴으로 계단을 숨깁니다.

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

기본값은 꺼짐입니다. 디더링하는 대상은 플랫폼마다 다르며, 나머지는 이 설정이 없을 때처럼 그려집니다.

| 플랫폼 | 그림자 | 그라데이션 | 셰이더 채우기 |
| --- | --- | --- | --- |
| Linux | 예 | 예 | 예 |
| Apple 플랫폼 | 예 | 시스템이 이미 합니다 | 예 |
| Windows | 아니요 | 아니요 | 예 |
| 웹 | 아니요 | 브라우저에 따라 다름 | 예 |
| Android, HarmonyOS, 미니 프로그램 | 아니요 | 아니요 | 아니요 |

- 단색은 정확하게 유지됩니다. 그라데이션이나 셰이더가 일정하게 유지하는 반투명 색은 가장 가까운 두 단계를 번갈아 가질 수 있습니다.
- Apple 플랫폼에서는 기본 합성 연산인 source-over일 때만 그림자를 디더링합니다.

## 텍스트와 이미지

- `FillTextBox`는 너비에 맞춰 텍스트를 줄바꿈하고, `MeasureText`는 앱 글꼴로 잽니다.
- `DrawImage`와 `DrawSVGIn`은 이미지를 그립니다.

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)`는 픽셀 아트를 선명하게 유지합니다.
- `DrawAtlas`는 한 이미지에서 여러 스프라이트를, `DrawVertices`는 텍스처 메시를 그리고, `DrawTintedImage`는 이미지에 색을 입힙니다.
- `SetTextRendering(core.TextRenderingGeometricPrecision)`은 움직이는 텍스트를 픽셀에 맞추지 않고 부드럽게 움직입니다.

## 접근성

`Drawing.Node`는 차트의 막대나 슬라이더 같은 그림의 일부에 이름을 붙여 스크린 리더와 테스트가 찾게 합니다.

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

## 해상도

`ResolutionScale`은 게임의 화질 설정처럼 적은 픽셀로 그려 늘립니다.

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## 오프스크린 이미지

`cx.NewOffscreenImage`는 한 번 이미지로 그리고, `Invalidate()`할 때까지 이후 프레임에서 재사용합니다.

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

## 애니메이션 인자

`Drawing.Bind`는 인자를 애니메이션 값에 묶어, `Draw`를 실행하지 않고 플랫폼이 매 프레임 다시 그리게 합니다.

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## 셰이더

`core.Shader`는 Go 문법이나 WGSL로 쓴 GPU 프래그먼트 셰이더로 뷰를 채웁니다. `Uniforms`로 변수를, `Images`로 최대 네 개의 텍스처를 줍니다.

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

- `RenderScale`은 뷰 픽셀의 한 변당 비율(0 초과 1 이하)로 프레임을 그려 상자 위로 늘립니다. 그라데이션이나 구름 같은 부드러운 배경은 절반의 픽셀로도 똑같아 보이고 GPU 작업은 4분의 1이 됩니다.
- `FrameRate`는 WGSL 프로그램의 `nsh.time`이 1초에 진행하는 횟수를 제한해, 느리게 움직이는 배경을 덜 자주 다시 그립니다. 애니메이션 속도는 그대로이고, 크기·uniform·이미지가 바뀌면 바로 다시 그립니다. 시간은 화면 프레임에 맞춰 진행하므로 60Hz 화면에서 24는 1초에 20번 그립니다.
- 캔버스도 셰이더를 쓸 수 있습니다. `d.DrawShader`는 사각형을 칠하고, `d.SetShader`는 그 뒤에 그리는 이미지(거리장 아틀라스의 글리프 등)를 칠합니다.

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

- `core.ShaderEffect`는 자식을 셰이더로 그리고, `core.ShaderTransition`과 `core.TransitionShader`는 내비게이션과 대화상자에서 두 화면 사이를 애니메이션합니다.
- Android, HarmonyOS, watchOS, 미니 프로그램은 캔버스 셰이더를 지원하지 않습니다.

## 그림 내보내기

`cx.RenderDrawing(d, size, scale, done)`은 창 없이 그림을 `image.Image`로 만들어 PNG로 저장할 수 있게 합니다. `cx.Env().CanRenderDrawings()`로 지원 여부를 압니다. 그림은 `cx.NewDrawing()`으로 기록합니다. 캔버스처럼 플랫폼의 글꼴로 텍스트를 재므로, 가운데 정렬하거나 줄바꿈한 텍스트가 화면에서와 같은 자리에 놓입니다.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
