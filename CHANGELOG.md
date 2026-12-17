# Changelog

## [0.7.0] - 2026-12-17

NSGo 0.7.0 replaces Sparkle and WinSparkle with a built-in signed updater, adds GPU compute, ray queries, real-time camera/screen/voice APIs, and in-app DevTools, and includes breaking API changes listed below.

### Highlights

- **Built-in direct updater.** Replace Sparkle and WinSparkle with signed `nsgo-update.yaml` manifests, mirror fallback, multi-channel feeds, headless APIs, localized notes, and hybrid ML-DSA-65/Ed25519 keys. (#4709, #4713, #4716, #4727 by @oneo-me)
- **GPU compute and ray queries.** Run WGSL compute pipelines on Metal, Direct3D 11, OpenGL, and headless Vulkan, with BLAS/TLAS acceleration structures and `ray_query` on Metal, Vulkan, and software. (#4581, #4620, #4621, #4623, #4695, #4803 by @oneo-me)
- **Real-time camera, screen capture, and voice.** Stream raw camera frames with `camera`, pick displays or windows in `screencapture`, and run full-duplex voice I/O with OS echo cancellation in `audio/voice`. (#4535, #4536, #4537, #4538)
- **In-app DevTools panel.** Inspect live elements, reactive state, logs, and commit profiles inside running apps via `devtools`, enabled with `-panel` or `dev.panel: true` and omitted from release builds.

### Breaking

- Rename `Bounds` and `PageBounds` to `Frame` and `Page` on `core.CaretEvent` and `editor.Bounds`. (#3727, #3728 by @Laotree)
- Replace `DesktopViewProps.DragValue` and `core.DragValue` with `desktop.StartDrag` and updated `nsgotest` drag helpers. (#4756 by @oneo-me)
- Require non-empty `BundleIDs` and X.509 certificate verification by default in `verify.GameCenterVerifier`. (#3865)
- Apple: Draw iPhone text at authored sizes instead of 17/13 scaling and remove `nsgo.UseAuthoredFontSizes`. (#4233 by @oneo-me)
- Use `core.Notification.Image` only for large pictures and move avatars to `core.Notification.Icon`. (#4645 by @Moraxyc)
- Return `([]string, error)` from `core.Scope.RegisterFont` with the registered font family names. (#4592, #4664 by @oneo-me)
- Change `base/richeditor` `Plugin.HandleClick` to receive `(v *Session, c Click)` instead of separate arguments.
- Add optional `...core.ClipboardOptions` to `core.Scope.SetClipboard`, changing its method-value type. (#4142 by @houko)
- Change `core.CurrentColor` to `core.DeferredColor` and restrict `core.ParseColor` to concrete CSS colors. (#4296, #4563 by @oneo-me)
- GPU: Deliver pipelined software readbacks and texture loads on the caller via `renderer.WaitIdle()`. (#4312 by @J4ck1e2000)
- Return `bool` from `base/terminal` `Terminal.Send` and `Terminal.Paste` to report backpressure refusal. (#3973)
- Remove `Color` from `ui.Button` and `ui.AlertAction` in favor of `ui.ButtonVariant` and theme accent roles. (#4045)
- Add `Clauses []CompositionClause` to `core.Composition`, making it non-comparable with `==`. (#4367 by @fanlusky)
- Updater: Remove `Sparkle.framework`, `WinSparkle.dll`, `SetUpdaterAutomaticDownloads`, and `SetUpdaterChannel`. (#4713 by @oneo-me)
- Updater: Replace `updatekey` Ed25519-only helpers with algorithm-aware `PublicKey` and `SecretKey` methods. (#4716 by @oneo-me)
- Updater: Pass `updater.Update` to `Download`/`Install`, move `SetPolicy` into `Configure`, and split background install. (#4710 by @oneo-me)
- Updater: Replace `core.UpdateCheck` `Signature`/`Key` with `SHA256`, `Size`, and `Sources`. (#4709 by @oneo-me)
- Updater: Replace `State.Available` and `Notes` strings with structured `updater.Release` and `updater.Notes` values. (#4727 by @oneo-me)
- Linux: Skip self-updating dpkg and pacman packages lacking NSGo's direct-release marker unless policy overrides it. (#4718 by @oneo-me)

### Added

- Core: Add `core.Watch`, `core.NewAsyncMemo`, `Resource.Await`, `IsPending`, `core.Latest`, and `NewAsyncTransition`.
- Core: Add `core.SharedStyle`, incremental `core.Element` prop setters, `core.NewPlaceholder`, and `core.Box` helpers. (#4683, #4685, #4796 by @oneo-me, @carvalab)
- Core: Add `core.ColorMap` (`NewAnchorScheme`, `OKLCHScheme`, `HCTScheme`) and `Theme.Mapped` for theme remapping. (#4660 by @Moraxyc)
- Core: Add `core.Env.AccentColor` across macOS, Windows, Linux, iOS, Android, and Web, with `App.SetAccentColor`. (#4331, #4556, #4819 by @oneo-me)
- Core: Add `core.Scope.SetFontScale`, `core.SystemFonts`, `core.Scope.ConfigDir`, and `core.Scope.ClearTextSelection`. (#4650, #4819 by @Moraxyc)
- Core: Add `core.Ref.InsertText`, `core.View.FocusScope`, `core.View.NoScrollAnchor`, and `core.List.AnimateFollowEnd`. (#4240, #4324, #4598, #4599, #4615 by @oneo-me)
- Core: Add `ActiveDescendant` and `Controls` accessibility refs across all native backends, Web, and `base` popups. (#4594, #4595, #4798 by @oneo-me)
- Core: Add `core.ScreenShared` transitions with `View.MatchID` and page transition lifecycle callbacks on `core.Screen`. (#4812)
- Core: Add `core.Span` hover styles, tooltips, subscripts, superscripts, baseline shifts, and `core.VerticalAlignCenter`. (#3713, #4818 by @iFwu, @houko)
- Core: Add sensitive and expiring clipboard writes via `core.ClipboardOptions` on Apple, Android, Windows, and Linux. (#4142 by @houko)
- Core: Add `core.Notification.Image` and `core.Notification.Icon` across desktop, mobile, watchOS, and Web. (#4346, #4557, #4645 by @oneo-me, @Moraxyc)
- Core: Add `core.OnBackgroundRefresh` and `core.OnBackgroundProcessing` with storage, data-dir, and secrets access. (#740, #4170)
- Core: Add Spotlight search indexing on Apple and static/dynamic app shortcuts on iOS and Android. (#4173)
- Core: Add device credential fallback (`AuthenticateUser`), writable directory picking, and `ChooseSaveDestination`. (#4009, #4201, #4633 by @Moraxyc)
- Core: Add `core.Scope.ReadAssetWith` progress reporting and `core.NativeRuntime` diagnostics on Linux. (#4241, #4644 by @oneo-me, @Moraxyc)
- Desktop: Add cross-window drag sessions (`desktop.StartDrag`), in-window value drag-and-drop, and `desktop.SystemWakes`. (#4326, #4554, #4756, #4811 by @oneo-me, @houko)
- Desktop: Add `desktop.OnLaunchData`, `desktop.RestartWith`, `SetMainWindowMaximized`, and `single_instance: strict`. (#4643, #4646, #4648, #4780, #4788 by @oneo-me, @Moraxyc)
- Desktop: Support mounting into secondary windows and panels from shared scopes via `Window.Scope` and `Window.Mount`. (#3794)
- Media: Add `core.DecodeImage`, `core.ProbeImage`, `core.RasterizeSVG`, `image/svg.Rasterize`, and Linux/Windows BMP. (#4242, #4649, #4658 by @Moraxyc, @J4ck1e2000)
- Media: Add `core.ExtractVideoFrame`, `core.Video.OnFirstFrame`, `core.Image.Still`, and `core.ImageSource.Headers`. (#3745, #4670 by @oneo-me)
- Media: Add WOFF 1.0, WOFF2, and Apple TTC/OTC collection support in `core.Scope.RegisterFont` and `nsgo.Fonts`. (#4592, #4593, #4664 by @oneo-me, @J4ck1e2000)
- Media: Add audio output device routing, `core.AudioSessionVoiceChat`, mobile call routes, and iOS/tvOS Now Playing. (#4236, #4238, #4535)
- Components: Add `ui.Masonry`, `ui.ListRow`, two-line `ui.SidebarItem`, and adaptive sidebar/rail/bar `ui.TabShell`. (#487, #4172, #4247, #4250 by @oneo-me, @houko)
- Components: Add `core.HeaderSearch` on navigation headers, `base.EmojiByShortcode`, and live divider drag callbacks. (#4010, #4418, #4579, #4605 by @oneo-me)
- Components: Add `ui.Select` popup sizing props, `SettingsCategory.Dimmed`, and reactive `TitleFunc`/`LabelFunc` props. (#2237, #4163, #4181, #4188, #4430 by @oneo-me, @houko)
- Editor: Add `base/editor` `OnEdit`, `LineSpans`, and lazy line accessors for large files. (#3849, #4097)
- Editor: Add `base/richeditor` search and replace, `RevealPosition`, autocapitalize props, and screen-reader support. (#4338, #4458, #4813, #4814 by @oneo-me, @carvalab)
- Editor: Add `base/textview` `CodeBlockMaxLines`, `RenderCustomLive`, colored spans, and interactive `Spoiler` blocks. (#3716, #4652, #4653 by @iFwu, @Moraxyc)
- Terminal: Add `CursorPainter`, `SmoothBlink`, `LabelFunc`, OSC 9/777 `OnNotification`, and DEC mode 2048 resize. (#3751, #3752, #4332, #4698 by @houko, @fanlusky)
- GPU: Add `PreciseMath` pipeline option, WGSL pointer parameters, and `Device.SupportsHardwareRayQuery()`. (#4591, #4622, #4661, #4741 by @oneo-me)
- WebView: Add `Env.WebViewCapabilities`, `core.Ref.EvaluateContext` timeouts, and `core.ErrWebProcessGone`. (#3814, #3815, #3816, #4405)
- i18n: Ship Japanese (`ja`) and Traditional Chinese (`zh-Hant`) catalogs, runtime `Catalog.Merge`, and short dates. (#4073, #4255, #4328, #4819 by @oneo-me)
- Purchases: Add subscription offer metadata, `SubscriptionStatus`, and Android `NsgoBillingBridge` for embedded hosts. (#4011, #4161)
- Widgets: Add configurable widget parameters on iOS, macOS, and Android, and bundle widgets in embedded Android AARs. (#4141 by @houko)
- Android: Add Material You `Env.DynamicColors` and `Theme.Dynamic`, Android 13+ glass, and `PanScrollHandoff`. (#4258, #4569, #4816 by @oneo-me, @henry-wm)
- Android: Add predictive back progress (`BackOptions.OnProgress`) and multi-surface `NsgoEngine` attach/detach. (#3808, #3809, #3810, #4327 by @oneo-me)
- Windows: Add portable builds, `windows.remove_on_uninstall`, browser-style video controls, and `Composition.Clauses`. (#4367, #4465, #4510, #4712, #4820 by @oneo-me, @fanlusky, @kong6001)
- Linux: Add `linux.packages` installer selection and Wayland compositor capability probing. (#3734, #3824 by @Laotree)
- Web: Serve `public/` static files via `web.public` and set static page titles via `web.title`. (#3707, #3709 by @J4ck1e2000)
- CLI: Add `nsgo licenses`, `publish preflight updates`, `sign updates`/`feed`, and `nsgo test -tags`/`-offscreen`. (#4267, #4435, #4635, #4716, #4719, #4728 by @oneo-me, @Moraxyc, @houko, @Session500)
- CLI: Add `file_types.platforms`, `licenses.notices` for non-Go assets, `nsgo-vendor.yaml`, and terminal welcome output. (#4159, #4632, #4635 by @Moraxyc, @jiaz)
- NativeExt: Add `InvokeOnce`, sync invoke timeouts, async host dispatch, and `Host.ResidentMetrics()`. (#3818, #3819, #4485 by @Session500)

### Changed

- Core: Evaluate `core.NewMemo` lazily on first read and auto-sleep unobserved memos on upstream writes.
- Core: Derive `DefaultTheme` accent roles and Linux/Windows selection highlights from `Env.AccentColor` when unset. (#4331, #4556 by @oneo-me)
- Core: Speed up view commits, keyed `List` updates, flexbox layout, reactive text updates, and Tailwind style sharing. (#3720, #3759, #4685, #4737, #4796 by @oneo-me, @houko, @carvalab)
- Core: Cull offscreen `core.Scroll` rows and lazily build `Each` rows near the viewport. (#4683 by @carvalab)
- Components: Lift bottom `Sheet` and compact `Dialog` above keyboards, and keep `ui.TabShell` rails/sidebars visible. (#487 by @houko, @henry-wm)
- Editor: Make `base/editor` layout, row recycling, mark search, and `base/richeditor` block reconciliation incremental. (#3848, #3849, #4095, #4097)
- Media: Decode local images natively off Go's heap on Apple, Linux (glycin), and Windows (WIC scaled). (#4451, #4657 by @oneo-me, @Moraxyc)
- Apple: Apply `macos.entitlements` across dev, test, and build, and cut AppKit/UIKit hit-test and menu overhead. (#4580, #4739 by @carvalab, @XiaoMengXinX)
- Android: Theme `SystemSwitch` with the app palette, use round-rect GPU clips, and parallelize page text prep. (#3822, #4258, #4817, #4837 by @oneo-me, @XiaoMengXinX)
- Linux: Report window resizes asynchronously from GTK, cache static canvas rasters, and make WebKitGTK optional. (#3731, #4686 by @oneo-me, @Laotree)
- Windows: Present only damaged regions in transparent windows and skip off-damage flat filters. (#3783 by @oneo-me)
- WebView: Fail closed with `ErrWebDataStoreUnsupported` and `ErrWebRestrictionUnsupported` when isolation is unavailable. (#3814, #3816)
- CLI: Stop embedding `libghostty-vt` in staged desktop releases, parallelize `nsgo check`, and stream Web builds. (#3733, #4178, #4209, #4268 by @Laotree, @OpenWaygate)
- CLI: Keep `updates.legacy_appcasts` on by default for v0.6 upgrades and detect Android runtime Java drift. (#3825, #4713 by @oneo-me)
- CLI: Use CJK ICU word breaking on Linux and Windows, and gate private Apple web-session calls behind an opt-in adapter. (#3826)

### Fixed

- Core: Fix touch responder leaks, `RequestAnimationFrame`/owner cleanup leaks, and flush recovery after `core.Catch`. (#3801, #3857, #3955, #4274, #4313, #4321, #4481 by @oneo-me, @J4ck1e2000, @saieshshirodkar)
- Core: Fix `storage.json` cross-process locking, `List` inverted anchor jumps, and percentage-height layout caching. (#3805, #3834, #3835, #3842)
- Core: Fix linear text measurement, `CanvasNode` accessibility reconciliation, and `RegisterFont` invalidation scoping. (#3812, #3821, #4368, #4424, #4490 by @saieshshirodkar)
- Components: Fix `EmojiPicker` and `Command` list recycling lag, `ui.Tree` chevron reuse, and `ui.Stepper` failed steps. (#4262, #4314 by @J4ck1e2000)
- Components: Fix `ui.Chat` token/attachment handling, `Select`/`Combobox` focus, and `Slider`/`NumberInput` snapping. (#3964, #3975, #3977, #4194, #4294, #4295 by @zy19940510)
- Components: Fix `datatable`, `flow`, `diff`, `commitgraph`, and `plot` scalability and wide-character diff widths. (#3874, #3875, #3876, #3878, #4748, #4774 by @oneo-me, @J4ck1e2000)
- Editor: Fix `base/editor` Unicode completions, multibyte typing, regex replace, and read-only hidden sink behavior. (#3970, #4272, #4349 by @J4ck1e2000)
- Editor: Fix `base/richeditor` Markdown escaping, task-list splits, link hit bounds, and table/nesting safety limits. (#3968, #3969, #3971, #3972, #4251, #4273, #4352, #4353, #4415, #4668 by @J4ck1e2000, @Session500, @KurobaRemu)
- Terminal: Fix Kitty graphics animations and file/shm probes, OSC 22/mouse-tracking cursors, and wide-cell cursors. (#3754, #4174, #4398, #4414, #4757 by @oneo-me, @houko, @everyx)
- Terminal: Fix backpressure prefix ordering, serialized PTY resize order, and immediate `Done` on natural exit. (#3850, #3973, #4164, #4333 by @houko, @everyx)
- GPU: Fix `BeginFrame` fence deadlocks, device-loss recovery, retained resource restores, and `PipelineCache` wiring. (#3773, #3828, #3830, #3836, #3961, #3962, #4024)
- GPU: Fix Metal/HLSL/GLSL/WGSL shader translation for arrays, `arrayLength`, reserved names, and unconditional loops. (#3829, #3866, #3867, #3868, #3869, #4256, #4588, #4589, #4590, #4614, #4735, #4736 by @oneo-me)
- GPU: Compute 2x2 quad derivatives and mipmap LOD on software GPU and run large WGSL compute via WGL on Windows. (#4198, #4344, #4738 by @oneo-me, @houko)
- Media: Fix Apple CoreAudio RT locks, Windows WASAPI drops, Linux mixer gaps, and microphone stop/buffer races. (#3837, #3861, #4034, #4283, #4311, #4516 by @oneo-me, @carvalab, @houko)
- Media: Fix Apple animated image restarts, animation downscaling, disk-cache revalidation, and `Variants` keys. (#3744, #3855, #4275, #4471 by @J4ck1e2000, @saieshshirodkar)
- WebView: Recover from crashed renderer processes on Apple, Linux, Windows, and Android, and settle `Evaluate` callbacks. (#3815, #4405, #4411, #4596, #4597)
- Apple: Fix nested menu/alert `OnMain` stalls, modal focus and mouse-up crashes, Metal pools, and iOS `OnQuit` flushing. (#3839, #3856, #3918, #3984, #4725 by @J4ck1e2000, @XiaoMengXinX)
- Apple: Fix CoreText long lines, synthetic italics, scroll edge effects, scrollbar thumb lag, and VoiceOver selection. (#4096, #4104, #4123, #4135, #4197, #4357, #4641, #4813 by @houko, @jiaz, @Moraxyc, @J4ck1e2000)
- Apple: Fix macOS panel clamping, `Command+Q` forwarding, `WatchPointer` coords, Intel simulators, and watchOS wire bugs. (#3788, #3791, #3862, #3982, #3983, #4126, #4450, #4505, #4692 by @oneo-me, @Heyana, @ShutianKa)
- Android: Fix backdrop blur clips/redraws, text RPC timeout recovery, detached `Activity` leaks, and `epoll_pwait`. (#3806, #3807, #4286, #4682, #4764, #4802 by @XiaoMengXinX, @J4ck1e2000)
- Android: Fix TalkBack canvas announcements, cloud write ordering, widget family sizing, and permission routing. (#3999, #4000, #4020, #4021, #4145, #4342 by @oneo-me, @houko)
- Linux: Fix Wayland popups and idle polling, GTK text batching, caret freezes, portals, and fractional scale. (#3747, #4334, #4448, #4638, #4640, #4659, #4800 by @oneo-me, @carvalab, @Moraxyc, @merrkry)
- Linux: Fix GStreamer video preroll/teardown deadlocks, tray rendering, window decoration layout, and `malloc_trim`. (#3748, #3749, #3750, #3870, #3871, #3872, #3873, #4385, #4403, #4408, #4419, #4549, #4551 by @oneo-me)
- Windows: Fix D3D/D2D device loss, COM pinning, full shutdown teardown, partial clips, and Liquid Glass redraws. (#3827, #3840, #3841, #3919, #4062, #4382, #4383 by @oneo-me)
- Windows: Fix TSF IME composition and candidates, emoji atlas stutter, modal dialogs, toasts, and installer cleanup. (#3851, #3978, #3993, #4046, #4196, #4351, #4367, #4380, #4465, #4656 by @oneo-me, @fanlusky, @Moraxyc, @J4ck1e2000)
- Web: Fix `wasmsplit` lazy-chunk reachability, offline Brotli/SRI service workers, WebKit preload, and full teardown. (#3831, #3845, #3846, #4263, #4610, #4704 by @J4ck1e2000)
- MiniProgram: Fix `setData` chunking, `USER_DATA_PATH` LRU pinning, storage errors, and HarmonyOS storage/input/widgets. (#3832, #3847, #3852, #3985, #3987, #3988, #3989, #4035, #4041, #4043 by @houko)
- i18n: Fix 12-hour day-period placement, BC Gregorian years, duplicate `nsgo i18n` params, and Arabic plural cases. (#3877, #4171, #4284, #4299, #4565, #4634 by @oneo-me, @Moraxyc)
- Updater: Fix channel-switch status clearing, stall-watchdog HTTP `Range` resumes, in-place restarts, and Nix detection. (#3981, #4033, #4708 by @oneo-me)
- CLI: Fix App Store Connect uploads, `nsgo sign` capabilities, `nsgo mcp` restarts, `nsgo dev` handoffs, and `nsgotest`. (#3767, #3844, #3991, #3994, #4031, #4038, #4350, #4544, #4691 by @oneo-me, @houko)

### Security

- Harden `nsgo` pinned downloads with HTTPS-only redirects, caps, and locks, and validate `nsgo.yaml` and GitHub remotes. (#3853, #4473 by @saieshshirodkar)
- Confine `asset:` URI reads with `os.OpenRoot`, cap image/EXIF allocations, and sanitize Android picked-file paths. (#3854, #3859, #4028, #4030, #4359, #4373 by @saieshshirodkar)
- Verify Game Center signing certificates against embedded Apple roots and `*.gc.apple.com` public-key URLs. (#3865)
- Harden updater HTTPS redirects, signed manifest checks, and Linux `pkexec` staging against downgrade and TOCTOU swaps. (#3833, #3990)
- Enforce monotonic storage/secrets quotas, restrict privileged APIs in restricted scopes, and lock Windows pipes. (#3843, #4029)
- Stage desktop `nativeext` binaries in private `0700`/`0500` directories before verification and reject unverified loads. (#3817, #3820)
- Allowlist link URL schemes via `core.CheckLinkURL` across text/terminal views and block dangerous Windows URI schemes. (#3959)
- Bind Linux WebKitGTK bridge messages to per-navigation generation tokens so stale cross-origin replies are dropped. (#3813)

### Migrating from 0.6

- `core.CaretEvent` and `editor.Bounds`: `event.Bounds` → `event.Frame`, `event.PageBounds` → `event.Page`.
- `core.Scope.RegisterFont`: `err := cx.RegisterFont(data)` → `families, err := cx.RegisterFont(data)`.
- `core.Scope.SetClipboard`: wrap method values as `func(text string) { cx.SetClipboard(text) }`.
- `core.Notification`: move sender avatars from `Image` to `Icon`; keep `Image` for large pictures.
- `core.Composition`: compare with `reflect.DeepEqual` or individual fields instead of `==`.
- `nsgo.UseAuthoredFontSizes`: remove the option from `nsgo.Run` and set phone font sizes explicitly.
- `ui.Button` and `ui.AlertAction`: `Color: colors.Danger` → `Variant: ui.ButtonDanger` (or customize `core.Theme` accent roles with `Variant: ui.ButtonPrimary`).
- `base/terminal`: update function values for `Terminal.Send` and `Terminal.Paste` to return `bool`.
- `gpu` software readbacks: call `renderer.WaitIdle()` after `SetPipelined(true)` instead of waiting on a worker channel.
- `verify.GameCenterVerifier`: set `BundleIDs` (and `Roots` for test CAs).
- `updatekey`: `Generate()` → `Generate(updatekey.Ed25519)`, `DecodePublic`/`DecodeSecret` → `ParsePublic`/`ParseSecret`, `EncodePublic(k)`/`EncodeSecret(k)`/`ID(k)` → `k.String()`/`k.ID()`, raw key → `k.Ed25519()`.
- `updater` and `core` updater helpers:
  - `core.SetUpdaterAutomaticDownloads` / `core.SetUpdaterChannel` → `updater.SetAutomaticDownloads` / `updater.SetChannel`.
  - `updater.SetPolicy(p)` → `updater.Configure(updater.Config{Policy: p})`.
  - `core.InstallUpdateInBackground` → `core.DownloadUpdateInBackground` + `core.InstallStagedUpdate`.
  - `core.UpdateCheck`: replace `Signature` and `Key` with `SHA256`, `Size`, and `Sources`.
  - `updater.Status(cx).Available` → `updater.Status(cx).Available.Version`; `Notes` → `Available.Notes.Markdown` (or `Releases[0]` on `core.UpdaterState`).
  - Remove CI/release steps that sign, notarize, or cache Sparkle or WinSparkle, and publish `nsgo-update.yaml` beside installers.
  - Linux distro/AUR packages: set `updater.Configure(updater.Config{Policy: ...})` if you still want self-updates without NSGo's direct-release marker.

```diff
// Desktop value drag sessions
- core.DesktopViewProps{DragValue: ..., OnDragValueEnd: ...}
+ sess, err := desktop.StartDrag(cx, desktop.DragOptions{
+     Type: "myapp.tab", Data: []byte(id), Value: tab, Actions: desktop.DragActionMove,
+     OnEnd: func(res desktop.DragResult) {},
+ })
```

```diff
// Deferred colors
- mix, err := core.ParseColor("color-mix(in srgb, currentColor 50%, white)")
- s := core.Style{Background: core.CurrentColor, Shadows: []core.BoxShadow{core.Ring(2, core.CurrentColor)}}
+ mix, err := core.ParseColorValue("color-mix(in srgb, currentColor 50%, white)")
+ s := core.Style{
+     DeferredColors: &core.DeferredColors{Background: core.CurrentColor},
+     Shadows:        []core.BoxShadow{{Spread: 2, DeferredColor: core.CurrentColor}},
+ }
```

```diff
// RichEditor Plugin.HandleClick
- HandleClick: func(v *Session, pos, clicks int, mod bool) bool { ... }
+ HandleClick: func(v *Session, c Click) bool { ... }
```

```diff
// Headless updater download and install
- updater.Download(cx, dir, onProgress, onDone)
+ updater.Find(cx, false, func(u updater.Update) {
+     updater.Download(cx, u, func(err error) {
+         if err == nil { updater.Install(cx, nil) }
+     })
+ })
```
