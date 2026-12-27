---
title: Tuval ve shader'lar
description: 2B grafik çizin ve bir görünümü GPU shader'ıyla doldurun.
group: Temel kavramlar
order: 31
---

## Bir tuval

`core.Canvas`, bir web sayfasının `<canvas>`'ı gibi 2B grafik çizer. `Draw`, okuduğu bir sinyal veya tuvalin boyutu değiştiğinde yeniden çalışır.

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

Çizim API'si web'in `CanvasRenderingContext2D`'sini izler: yollar, dolgular, çizgiler, gradyanlar, kırpma, gölgeler, metin ve görseller.

```go
d.SetFillGradient(core.CanvasLinear(0, 0, float32(size.Width), 0,
	core.GradientStop{Offset: 0, Color: core.RGB(0x4da3ff)},
	core.GradientStop{Offset: 1, Color: core.RGB(0x007aff)},
)).FillRect(0, 0, float32(size.Width), 40)
```

- `core.ParsePath` SVG yol verisini okur. Bir `Path` kendini ölçebilir, kırpabilir ve örnekleyebilir; böylece onun boyunca animasyon yapılabilir.
- `FillFromView` ve `StrokeFromView` renkleri temadan alır.
- `Em`, tuvali yazı tipinin em biriminde boyutlandırır; böylece metinle birlikte ölçeklenir.

### Yumuşak gölgeler ve gradyanlar

Bir ekranın renklerinde kanal başına 256 düzey olduğundan geniş ve soluk bir gölgede veya gradyanda basamaklar görülebilir. `SetDither(true)` bunları bir düzeyden küçük sabit bir desenle gizler:

```go
d.Save().SetDither(true).SetShadow(core.RGBA(0x1e1b4b, 0.1), 0, 20, 60).
	SetFillColor(core.RGB(0xffffff)).FillRect(40, 40, 240, 140).Restore()
```

Varsayılan olarak kapalıdır. Nelere uygulandığı platforma bağlıdır; gerisi bu ayar yokmuş gibi çizilir:

| Platform | Gölgeler | Gradyanlar | Gölgelendirici dolguları |
| --- | --- | --- | --- |
| Linux | Evet | Evet | Evet |
| Apple platformları | Evet | Sistem zaten yapar | Evet |
| Windows | Hayır | Hayır | Evet |
| Web | Hayır | Tarayıcıya bağlı | Evet |
| Android, HarmonyOS, mini programlar | Hayır | Hayır | Hayır |

- Düz renkler tam kalır. Bir gradyanın veya gölgelendiricinin sabit tuttuğu yarı saydam bir renk, en yakın iki düzeyi arasında değişebilir.
- Apple platformlarında gölgeye bu desen yalnızca varsayılan birleştirme işlemi olan source-over ile uygulanır.

## Metin ve görseller

- `FillTextBox` metni bir genişlikte sarar; `MeasureText` onu uygulamanın yazı tipleriyle ölçer.
- `DrawImage` ve `DrawSVGIn` görsel çizer:

```go
badge := core.MustParseSVG([]byte(`<svg viewBox="0 0 120 40">
	<rect width="120" height="40" rx="8" fill="#007aff"/>
	<text x="60" y="25" text-anchor="middle" font-size="14" fill="#fff">Live</text>
</svg>`))

d.DrawSVGIn(badge, 12, 12, 180, 60)
```

- `SetImageSmoothing(false)` piksel sanatını keskin tutar.
- `DrawAtlas` tek bir görselden çok sayıda sprite çizer; `DrawVertices` dokulu bir ağ çizer; `DrawTintedImage` bir görseli renklendirir.
- `SetTextRendering(core.TextRenderingGeometricPrecision)`, hareketli metnin piksellere oturmak yerine akıcı kaymasını sağlar.

## Erişilebilirlik

`Drawing.Node`, ekran okuyucuların ve testlerin bulabilmesi için çizimin bir parçasını, örneğin bir grafiğin çubuğunu veya bir kaydırıcıyı adlandırır:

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

## Çözünürlük

`ResolutionScale`, bir oyunun kalite ayarı gibi daha az pikselle çizer ve onları gerer:

```go
core.Canvas{
	Style:               core.Style{FlexGrow: 1},
	ResolutionScaleFunc: func() float32 { return quality.Get() }, // 0.5 on low
	Sampling:            core.ImageSamplingNearest,
	Draw:                drawScene,
}
```

## Ekran dışı görseller

`cx.NewOffscreenImage`, sonraki karelerin `Invalidate()`'e kadar yeniden kullandığı bir görsele bir kez çizer:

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

## Animasyonlu argümanlar

`Drawing.Bind` bir argümanı animasyonlu bir değere bağlar; böylece platform onu `Draw`'u çalıştırmadan her karede yeniden çizer:

```go
needle := core.NewAnimatedValue(cx, 0)
d.Save().Translate(cx, cy).Rotate(0).Bind(core.ArgA, needle).
	BeginPath().MoveTo(-14, -3).LineTo(80, 0).LineTo(-14, 3).ClosePath().Fill().Restore()
```

## Shader

`core.Shader`, bir görünümü Go sözdizimiyle veya WGSL ile yazılmış bir GPU fragment shader'ıyla doldurur. `Uniforms` değişkenlerini ayarlar ve `Images` ona en fazla dört doku verir.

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

- `RenderScale` kareleri görünümün piksellerinin kenar başına bir payıyla, 0'ın üstünden 1'e kadar çizer ve kutuya gerer: gradyan ya da bulutlar gibi yumuşak bir arka plan, GPU işinin dörtte biriyle yarı piksellerde aynı görünür.
- `FrameRate`, bir WGSL programının `nsh.time` değerinin saniyede kaç kez ilerleyeceğini sınırlar; böylece yavaş bir arka plan daha seyrek çizilir: animasyon hızını korur ve boyut, uniform veya görüntü değişiklikleri yine hemen çizilir. Zaman ekran karelerinde ilerlediği için 24 değeri 60 Hz ekranda saniyede 20 kez çizer.
- Bir tuval de gölgelendirebilir: `d.DrawShader` bir dikdörtgeni gölgelendirir, `d.SetShader` ise ondan sonra çizilen görselleri, örneğin bir mesafe alanı atlasından glifleri gölgelendirir:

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

- `core.ShaderEffect` çocuklarını bir shader üzerinden çizer; `core.ShaderTransition` ve `core.TransitionShader`, gezinme ve iletişim kutuları için iki görüntü arasında animasyon yapar.
- Android, HarmonyOS, watchOS ve mini programlar tuvalleri gölgelendirmez.

## Bir çizimi dışa aktarmak

`cx.RenderDrawing(d, size, scale, done)` bir çizimi pencere olmadan, PNG olarak kaydetmeye hazır bir `image.Image`'a dönüştürür. `cx.Env().CanRenderDrawings()` platformun bunu destekleyip desteklemediğini söyler. Çizimi `cx.NewDrawing()` ile kaydedin; metni bir tuval gibi platformun yazı tipleriyle ölçer, böylece ortalanmış ve kaydırılmış metin ekranda olacağı yere düşer.

```go
d := cx.NewDrawing()
d.SetTextAlign(core.TextAlignCenter).FillText("Score 1200", 300, 50, core.Font{Size: 32})
cx.RenderDrawing(d, core.Size{Width: 600, Height: 100}, 2, func(img image.Image, err error) {
	if err == nil {
		saveCard(img)
	}
})
```
