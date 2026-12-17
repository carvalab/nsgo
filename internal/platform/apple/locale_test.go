//go:build darwin && !ios

package apple

import (
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// The system's regional settings read as Intl names them.
func TestLocaleSettingsReadTheSystems(t *testing.T) {
	s := LocaleSettings()
	if s.ShortDatePattern == "" {
		t.Error("missing short date pattern")
	}
	if s.FirstDayOfWeek < 1 || s.FirstDayOfWeek > 7 {
		t.Errorf("first day of the week %d", s.FirstDayOfWeek)
	}
	switch s.HourCycle {
	case "h11", "h12", "h23", "h24":
	default:
		t.Errorf("hour cycle %q", s.HourCycle)
	}
	switch s.MeasurementSystem {
	case "metric", "us", "uk":
	default:
		t.Errorf("measurement system %q", s.MeasurementSystem)
	}
}

// The user's own short date format, set in Language & Region, wins over the locale's short style.
func TestShortDatePatternReadsTheUsersDefault(t *testing.T) {
	withPool(func() {
		defaults := objc.ID(Class("NSUserDefaults")).Send(sel("standardUserDefaults"))
		key := NSString("AppleICUDateFormatStrings")
		// Keep a value an earlier run left, as setting the key releases it.
		old := defaults.Send(sel("objectForKey:"), key)
		if old != 0 {
			old.Send(sel("retain"))
		}
		defer func() {
			if old == 0 {
				defaults.Send(sel("removeObjectForKey:"), key)
				return
			}
			defaults.Send(sel("setObject:forKey:"), old, key)
			old.Send(sel("release"))
		}()
		const pattern = "yyyy 'q' MM 'w' dd"
		formats := objc.ID(Class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"), NSString(pattern), NSString("1"))
		defaults.Send(sel("setObject:forKey:"), formats, key)
		if got := LocaleSettings().ShortDatePattern; got != pattern {
			t.Errorf("ShortDatePattern = %q, want %q", got, pattern)
		}
	})
}

// A preferred language takes the user's region in place of its own.
func TestLocaleTagTakesTheUsersRegion(t *testing.T) {
	for _, c := range []struct{ lang, region, want string }{
		{"zh-Hans-CN", "CN", "zh-Hans-CN"},
		{"en-US", "CN", "en-CN"},
		{"en", "GB", "en-GB"},
		{"es-419", "", "es-419"},
		{"de", "", "de"},
	} {
		if got := localeTag(c.lang, c.region); got != c.want {
			t.Errorf("localeTag(%q, %q) = %q, want %q", c.lang, c.region, got, c.want)
		}
	}
}

func TestLocalePinPreservesUserLanguage(t *testing.T) {
	type step struct {
		pin      string
		external bool
		choice   []string
		want     []string
		follow   string
	}
	zh := []string{"zh-Hans-JP", "ja-JP", "en-JP"}
	en := []string{"en"}
	de := []string{"de"}
	newer := []string{"en", "ja-JP", "zh-Hans-JP"}
	const global = "ja-JP"
	for _, tc := range []struct {
		name  string
		steps []step
	}{
		{"restore the full choice after repeated pins", []step{
			{external: true, choice: zh, want: zh, follow: zh[0]},
			{pin: "en", want: en, follow: zh[0]},
			{pin: "en", want: en, follow: zh[0]},
			{pin: "de", want: de, follow: zh[0]},
			{want: zh, follow: zh[0]},
		}},
		{"fall back to the device language without an app choice", []step{
			{pin: "en", want: en, follow: global},
			{pin: "de", want: de, follow: global},
			{follow: global},
		}},
		{"keep a newer choice even when it starts with the pin", []step{
			{external: true, choice: zh, want: zh, follow: zh[0]},
			{pin: "en", want: en, follow: zh[0]},
			{external: true, choice: newer, want: newer, follow: newer[0]},
			{want: newer, follow: newer[0]},
		}},
		{"restore the newer choice when pinning over it again", []step{
			{external: true, choice: zh, want: zh, follow: zh[0]},
			{pin: "en", want: en, follow: zh[0]},
			{external: true, choice: newer, want: newer, follow: newer[0]},
			{pin: "en", want: en, follow: newer[0]},
			{want: newer, follow: newer[0]},
		}},
		{"honor a return to the device language in Settings", []step{
			{external: true, choice: zh, want: zh, follow: zh[0]},
			{pin: "en", want: en, follow: zh[0]},
			{external: true, follow: global},
			{pin: "de", want: de, follow: global},
			{follow: global},
		}},
		{"pseudo locales leave native words unpinned", []step{
			{external: true, choice: zh, want: zh, follow: zh[0]},
			{pin: "en-XA", want: zh, follow: zh[0]},
			{pin: "en", want: en, follow: zh[0]},
			{pin: "ar-XB", want: zh, follow: zh[0]},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withPool(func() {
				defaults, appID, cleanApp := newLocaleDefaultsSuite(t)
				defer cleanApp()
				globalDefaults, globalID, cleanGlobal := newLocaleDefaultsSuite(t)
				defer cleanGlobal()
				setLocaleDefaults(globalDefaults, []string{global})

				for i, s := range tc.steps {
					if s.external {
						setLocaleDefaults(defaults, s.choice)
					} else {
						pinLanguage(defaults, appID, s.pin)
					}
					domain := defaults.Send(sel("persistentDomainForName:"), appID)
					value := domain.Send(selObjectForKey, NSString(appleLanguagesKey))
					var got []string
					ForEach(value, func(lang objc.ID) { got = append(got, GoString(lang)) })
					if (s.want == nil) != (value == 0) || !slices.Equal(got, s.want) {
						t.Errorf("step %d: app languages = %v (set: %t), want %v (set: %t)", i+1, got, value != 0, s.want, s.want != nil)
					}
					// A fresh defaults reader sees what the app would follow
					// at launch, including while its native language is pinned.
					reader := objc.ID(Class("NSUserDefaults")).Send(sel("alloc")).Send(sel("initWithSuiteName:"), appID).Send(sel("autorelease"))
					if got := preferredLanguage(reader, appID, globalID); got != s.follow {
						t.Errorf("step %d: following language = %q, want %q", i+1, got, s.follow)
					}
				}
			})
		})
	}
}

func newLocaleDefaultsSuite(t *testing.T) (defaults, id objc.ID, cleanup func()) {
	t.Helper()
	id = objc.ID(Class("NSUUID")).Send(sel("UUID")).Send(sel("UUIDString"))
	defaults = objc.ID(Class("NSUserDefaults")).Send(sel("alloc")).Send(sel("initWithSuiteName:"), id)
	if defaults == 0 {
		t.Fatal("cannot open an isolated defaults suite")
	}
	return defaults, id, func() {
		defaults.Send(sel("removePersistentDomainForName:"), id)
		defaults.Send(sel("release"))
	}
}

func setLocaleDefaults(defaults objc.ID, languages []string) {
	key := NSString(appleLanguagesKey)
	if languages == nil {
		defaults.Send(sel("removeObjectForKey:"), key)
		return
	}
	array := objc.ID(Class("NSMutableArray")).Send(sel("arrayWithCapacity:"), uint(len(languages)))
	for _, lang := range languages {
		array.Send(sel("addObject:"), NSString(lang))
	}
	defaults.Send(sel("setObject:forKey:"), array, key)
}
