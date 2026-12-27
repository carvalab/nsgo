package tailwind

import (
	"slices"
	"testing"
)

func TestUnknownClasses(t *testing.T) {
	valid := []string{
		"flex flex-col items-center justify-between gap-4 p-4 px-2 mt-auto w-1/2 h-12",
		"bg-white text-lg font-bold text-zinc-900 rounded-lg border-2 border-red-500 opacity-50 z-10",
		"dark:bg-black hover:bg-zinc-100 active:bg-zinc-200 disabled:opacity-50 group-hover:text-red-500 group-hover/item:underline",
		"peer-checked:bg-blue-500 peer-focus/input:border-blue-500 group/card peer/toggle",
		"md:w-1/2 max-sm:hidden min-[300px]:p-1 @md:flex-row @max-sm:hidden @container @container/main",
		"has-[>img]:p-0 first:mt-0 last:mb-0 odd:bg-zinc-50 even:bg-white",
		"[&>div]:p-2 [&:hover]:opacity-80 placeholder:text-zinc-400 selection:bg-blue-500/20",
		"ios:pt-4 android:pt-2 web:p-2 portrait:flex-col landscape:flex-row",
		"tint-muted-foreground tint-red-500/50 bg-primary text-primary-foreground border-border",
		"shadow-[0_6px_20px_rgba(20,20,10,0.08)] inset-shadow-[0_1px_0_#ffffff] ring-2 ring-red-500 ring-offset-2 text-shadow-md caret-blue-500",
		"pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] -translate-x-1/2 rotate-45 scale-105 skew-x-6",
		"grid grid-cols-3 grid-rows-2 col-span-2 row-span-full auto-cols-fr place-items-center",
		"transition-opacity duration-200 ease-in-out delay-75 animate-spin blur-sm brightness-110 backdrop-blur-md",
		"tabular-nums small-caps decoration-2 decoration-red-500 underline-offset-4 line-clamp-2 line-clamp-[12]",
		"aspect-video object-cover object-top overflow-hidden overflow-y-auto whitespace-nowrap truncate",
		"bg-gradient-to-r from-blue-500 via-purple-500 to-pink-500 bg-linear-to-b bg-radial",
		"space-y-4 !p-4 p-4!",
		"pointer-events-none pointer-events-auto dark:pointer-events-box-none",
	}
	for _, s := range valid {
		if got := UnknownClasses(s); len(got) != 0 {
			t.Errorf("UnknownClasses(%q) = %q, want empty", s, got)
		}
	}

	cases := []struct {
		input string
		want  []string
	}{
		{"flex not-a-class p-4", []string{"not-a-class"}},
		{"bogus:p-4 hover:also-bogus", []string{"bogus:p-4", "hover:also-bogus"}},
		{"w-[max(120px,50%)] max-w-[max(120px,50%)]", []string{"w-[max(120px,50%)]", "max-w-[max(120px,50%)]"}},
		{"bg-brand text-brand-foreground", []string{"bg-brand", "text-brand-foreground"}},
		{"bg-red-999 text-unknown-500", []string{"bg-red-999", "text-unknown-500"}},
		{"p-foo gap-bar rounded-nope", []string{"p-foo", "gap-bar", "rounded-nope"}},
	}
	for _, tc := range cases {
		if got := UnknownClasses(tc.input); !slices.Equal(got, tc.want) {
			t.Errorf("UnknownClasses(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestUnknownClassesWithExtraColors(t *testing.T) {
	extra := map[string]bool{"brand": true, "brand-foreground": true}
	if got := UnknownClassesWithColors("bg-brand text-brand-foreground border-brand/50 bg-other", extra); !slices.Equal(got, []string{"bg-other"}) {
		t.Errorf("got %q, want [bg-other]", got)
	}
}

func TestEdgeCasesAndDispatchParity(t *testing.T) {
	valid := []string{
		// Every rounded side and size form
		"rounded rounded-none rounded-full rounded-xs rounded-lg rounded-tl rounded-tl-md rounded-br-2xl rounded-t-sm rounded-s rounded-e-xl rounded-[10px]",
		// Borders & rings & outlines
		"border border-x border-y border-t border-r border-b border-l border-x-2 border-t-red-500 border-zinc-200/50",
		"outline outline-2 outline-offset-4 outline-blue-500 ring ring-inset ring-2 ring-offset-2 inset-ring inset-ring-2 inset-ring-red-500",
		// Theme kebab-case -> camelCase colors
		"bg-field-border text-accent-fill border-on-light bg-surface-hover text-text-muted bg-(--field-border)",
		// Filters and negative hue-rotate
		"blur blur-xs brightness-125 contrast-90 saturate-150 grayscale-50 invert-100 sepia-50 hue-rotate-90 -hue-rotate-90 drop-shadow-md drop-shadow-none",
		"backdrop-blur backdrop-opacity-50 backdrop-grayscale backdrop-invert backdrop-sepia -backdrop-hue-rotate-45",
		// Arbitrary colors, gradients, shadows, bezier, grid
		"bg-[#abc] bg-[#aabbccdd] text-[RGB(10,20,30)] border-[oklch(0.7_0.15_180/0.5)] fill-[color-mix(in_srgb,red,blue)] bg-[RebeccaPurple]",
		"bg-[linear-gradient(90deg,red,blue)] shadow-[inset_0_2px_4px_1px_rgba(0,0,0,0.2)] ease-[cubic-bezier(0.25,0.1,0.25,1)]",
		"grid-cols-[repeat(3,minmax(0,1fr))] grid-rows-[auto_1fr_fit-content(200px)] col-start-2 -col-end-1 row-3",
		// Transforms, placement, sizing, spacing, typography
		"-m-4 -mx-2 -top-4 -inset-x-2 -rotate-45 -rotate-y-12 -scale-x-50 -skew-y-6 -translate-y-4 -tracking-wide -underline-offset-2 -z-10",
		"p-0 p-px p-0.5 p-12 m-auto max-w-prose max-w-2xl basis-sm indent-4 stroke-2 stroke-red-500 fill-blue-500",
		"object-contain object-top-left object-[50%_25%] origin-top-left perspective-dramatic cursor-pointer mix-blend-multiply",
		"bg-linear-45 bg-conic-180 from-10% via-50% to-90% transition-[opacity,transform]",
	}
	for _, s := range valid {
		if got := UnknownClasses(s); len(got) != 0 {
			t.Errorf("UnknownClasses(%q) = %q, want empty", s, got)
		}
	}

	invalid := []string{
		"-",
		"-p-4",
		"-bg-white",
		"-bg-linear-to-r",
		"-rounded-lg",
		"-border-2",
		"-opacity-50",
		"-blur-sm",
		"-brightness-100",
		"-backdrop-blur-sm",
		"roundedfoo",
		"rounded-tl-nope",
		"borderfoo",
		"shadowfoo",
		"text-shadow",
		"text-shadowfoo",
		"ease-[cubic-bezier(2,0,0,1)]",
		"ease-[cubic-bezier(0,0,0)]",
		"ease-[cubic-bezier(0,0,0,0,0)]",
		"bg-[rgb(1,2)]",
		"bg-[rgb(1,2,3,4,5)]",
		"bg-[notacolor]",
		"shadow-[0_0_0_0_0_red]",
		"-translate-auto",
		"object-nope",
	}
	for _, tok := range invalid {
		if CheckToken(tok, nil) {
			t.Errorf("CheckToken(%q) = true, want false", tok)
		}
	}
}
