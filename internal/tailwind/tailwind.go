package tailwind

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// UnknownClasses returns the classes in s that are unknown to Tailwind CSS 4's
// default theme and NSGo's built-in theme tokens, in order.
func UnknownClasses(s string) []string {
	return UnknownClassesWithColors(s, nil)
}

// UnknownClassesWithColors is UnknownClasses with extra app-defined color token
// names (for example from Palette.SetColor) accepted as valid color tokens.
func UnknownClassesWithColors(s string, extraColors map[string]bool) []string {
	var out []string
	i := 0
	n := len(s)
	for i < n {
		c := s[i]
		if c >= 0x80 {
			// Fall back to Unicode-aware FieldsSeq from the start of the
			// remaining substring if any non-ASCII byte appears.
			for token := range strings.FieldsSeq(s[i:]) {
				if !CheckToken(token, extraColors) {
					out = append(out, token)
				}
			}
			return out
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' {
			i++
			continue
		}
		start := i
		i++
		for i < n {
			b := s[i]
			if b >= 0x80 {
				for token := range strings.FieldsSeq(s[start:]) {
					if !CheckToken(token, extraColors) {
						out = append(out, token)
					}
				}
				return out
			}
			if b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v' {
				break
			}
			i++
		}
		token := s[start:i]
		if !CheckToken(token, extraColors) {
			out = append(out, token)
		}
	}
	return out
}

// CheckToken reports whether token is a known Tailwind class under NSGo's
// grammar and default theme (plus any extraColors).
func CheckToken(token string, extraColors map[string]bool) bool {
	var utility string
	var variants []string
	var varBuf [8]string
	if strings.IndexByte(token, ':') < 0 {
		utility = token
	} else {
		parts := splitVariantsInto(token, varBuf[:0])
		utility, variants = parts[len(parts)-1], parts[:len(parts)-1]
	}
	if u, ok := strings.CutPrefix(utility, "!"); ok {
		utility = u
	} else if u, ok := strings.CutSuffix(utility, "!"); ok {
		utility = u
	}
	if len(variants) == 0 {
		if utility == "peer" || utility == "group" || utility == "@container" {
			return true
		}
		if name, ok := strings.CutPrefix(utility, "peer/"); ok && name != "" {
			return true
		}
		if name, ok := strings.CutPrefix(utility, "group/"); ok && name != "" {
			return true
		}
		if name, ok := strings.CutPrefix(utility, "@container/"); ok && name != "" {
			return true
		}
	}
	var st variantState
	for _, v := range variants {
		if selector, arb := arbitrary(v); arb {
			if st.placeholder || st.selection {
				return false
			}
			if !strings.Contains(selector, "&") {
				selector = "&:is(" + selector + ")"
			}
			if !validArbitraryVariantSelector(selector) {
				return false
			}
			st = variantState{}
			continue
		}
		if !st.apply(v) {
			return false
		}
	}
	if ignoredUtility(utility) {
		return true
	}
	if !checkUtility(utility, extraColors) {
		return false
	}
	if (st.placeholder || st.selection) && !colorOnly(utility, st.placeholder) {
		return false
	}
	return true
}

func splitVariantsInto(token string, parts []string) []string {
	depth, start := 0, 0
	var quote byte
	for i := range len(token) {
		c := token[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case ':':
			if depth == 0 {
				parts = append(parts, token[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, token[start:])
}

type variantState struct {
	placeholder  bool
	selection    bool
	hasGroup     bool
	hasContainer bool
	container    string
}

func (st *variantState) apply(v string) bool {
	if inner, has := strings.CutPrefix(v, "has-"); has {
		selector, ok := arbitrary(inner)
		if !ok {
			if !isStateVariant(inner) {
				return false
			}
			selector = ":" + inner
		}
		return validSelector(selector, true, 0)
	}
	switch v {
	case "selection":
		st.selection = true
		return true
	case "placeholder":
		st.placeholder = true
		return true
	case "first", "last", "only", "odd", "even", "enabled",
		"motion-safe", "motion-reduce", "contrast-more",
		"portrait", "landscape", "ltr", "rtl", "dark",
		"pointer-coarse", "pointer-fine", "ios", "android", "web":
		return true
	}
	if isStateVariant(v) {
		return true
	}
	if isDataVariant(v) {
		return true
	}
	if rest, ok := strings.CutPrefix(v, "peer-"); ok {
		state, name, named := strings.Cut(rest, "/")
		if named && name == "" {
			return false
		}
		return state == "enabled" || isStateVariant(state) || isDataVariant(state)
	}
	if rest, ok := strings.CutPrefix(v, "group-"); ok {
		state, _, _ := strings.Cut(rest, "/")
		if !isStateVariant(state) && !isDataVariant(state) {
			return false
		}
		if st.hasGroup {
			return false
		}
		st.hasGroup = true
		return true
	}
	if query, ok := strings.CutPrefix(v, "@"); ok {
		return st.containerVariant(query)
	}
	name, isMax := strings.CutPrefix(v, "max-")
	if !isMax {
		name = strings.TrimPrefix(v, "min-")
	}
	if a, ok := arbitrary(name); ok {
		_, ok = parseLength(a)
		return ok
	}
	return isBreakpoint(name)
}

func (st *variantState) containerVariant(query string) bool {
	name := ""
	if i := strings.LastIndexByte(query, '/'); i >= 0 && !strings.Contains(query[i:], "]") {
		query, name = query[:i], query[i+1:]
		if name == "" || strings.ContainsAny(name, "[]") {
			return false
		}
	}
	if st.hasContainer && st.container != name {
		return false
	}
	size, isMax := strings.CutPrefix(query, "max-")
	if !isMax {
		size = strings.TrimPrefix(query, "min-")
	}
	if a, ok := arbitrary(size); ok {
		if _, ok := parseLength(a); !ok {
			return false
		}
	} else if !isContainerSize(size) {
		return false
	}
	st.container, st.hasContainer = name, true
	return true
}

func isStateVariant(name string) bool {
	switch name {
	case "checked", "indeterminate", "selected", "focus-within",
		"hover", "focus", "focus-visible", "active", "disabled",
		"aria-busy", "aria-checked", "aria-expanded", "aria-invalid",
		"aria-pressed", "aria-selected":
		return true
	}
	return false
}

func isDataVariant(v string) bool {
	name, ok := strings.CutPrefix(v, "data-")
	if !ok || name == "" {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func isBreakpoint(name string) bool {
	switch name {
	case "sm", "md", "lg", "xl", "2xl":
		return true
	}
	return false
}

func isContainerSize(name string) bool {
	switch name {
	case "3xs", "2xs", "xs", "sm", "md", "lg", "xl", "2xl", "3xl", "4xl", "5xl", "6xl", "7xl":
		return true
	}
	return false
}

func colorOnly(u string, placeholder bool) bool {
	if placeholder {
		return strings.HasPrefix(u, "text-")
	}
	return strings.HasPrefix(u, "bg-")
}

func ignoredUtility(u string) bool {
	switch u {
	case "isolation-auto", "appearance-none", "appearance-auto",
		"will-change-auto", "will-change-scroll", "will-change-contents", "will-change-transform", "box-border":
		return true
	}
	_, ok := arbitrary(strings.TrimPrefix(u, "will-change-"))
	return ok && strings.HasPrefix(u, "will-change-")
}

func arbitrary(s string) (string, bool) {
	if len(s) >= 3 && s[0] == '[' && s[len(s)-1] == ']' {
		v := s[1 : len(s)-1]
		if strings.IndexByte(v, '_') >= 0 {
			return strings.ReplaceAll(v, "_", " "), true
		}
		return v, true
	}
	return "", false
}

// Selector grammar matching core/classselector.go.

func validArbitraryVariantSelector(s string) bool {
	return validSelectorWithAnchorCheck(s, false, 0, true)
}

func validSelector(s string, relative bool, depth int) bool {
	return validSelectorWithAnchorCheck(s, relative, depth, false)
}

func validSelectorWithAnchorCheck(s string, relative bool, depth int, requireSingleAnchor bool) bool {
	if depth > 8 || len(s) > 2048 || (relative || depth > 0) && strings.Contains(s, "&") {
		return false
	}
	var splitBuf [4]string
	parts, ok := selectorSplitInto(s, ',', splitBuf[:0])
	if !ok {
		return false
	}
	for _, text := range parts {
		text = strings.TrimSpace(text)
		if text == "" {
			return false
		}
		if relative {
			text = "& " + text
		}
		steps := 0
		anchors := 0
		var relation byte
		for len(text) > 0 {
			trimmed := strings.TrimLeft(text, " \t\r\n")
			if len(trimmed) != len(text) && steps > 0 && relation == 0 {
				relation = ' '
			}
			text = trimmed
			if text == "" {
				break
			}
			if strings.ContainsRune(">+~", rune(text[0])) {
				if steps == 0 || relation != 0 && relation != ' ' {
					return false
				}
				relation, text = text[0], text[1:]
				continue
			}
			if steps > 0 && relation == 0 {
				return false
			}
			end := selectorPartEnd(text)
			if end == 0 {
				return false
			}
			anchor, ok := validSelectorPart(text[:end], depth)
			if !ok {
				return false
			}
			if anchor {
				anchors++
			}
			steps++
			relation, text = 0, text[end:]
		}
		if steps == 0 || relation != 0 && relation != ' ' {
			return false
		}
		if requireSingleAnchor && anchors != 1 {
			return false
		}
	}
	return true
}

func selectorSplitInto(s string, delimiter byte, parts []string) ([]string, bool) {
	start, brackets, parens := 0, 0, 0
	var quote byte
	for i := range len(s) {
		c := s[i]
		if c == '\\' {
			return nil, false
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '[':
			brackets++
		case ']':
			brackets--
		case '(':
			parens++
		case ')':
			parens--
		default:
			if c == delimiter && brackets == 0 && parens == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
		if brackets < 0 || parens < 0 {
			return nil, false
		}
	}
	if quote != 0 || brackets != 0 || parens != 0 {
		return nil, false
	}
	return append(parts, s[start:]), true
}

func selectorPartEnd(s string) int {
	brackets, parens := 0, 0
	var quote byte
	for i := range len(s) {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '[':
			brackets++
		case ']':
			brackets--
		case '(':
			parens++
		case ')':
			parens--
		default:
			if brackets == 0 && parens == 0 && strings.ContainsRune(" \t\r\n>+~", rune(c)) {
				return i
			}
		}
	}
	return len(s)
}

func selectorClosing(s string, open, close byte) int {
	level := 0
	var quote byte
	for i := range len(s) {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
		} else if c == open {
			level++
		} else if c == close {
			level--
			if level == 0 {
				return i
			}
		}
	}
	return -1
}

func selectorName(s string) (string, string) {
	i := 0
	for i < len(s) && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z' || s[i] >= '0' && s[i] <= '9' || s[i] == '-' || s[i] == '_') {
		i++
	}
	return s[:i], s[i:]
}

func validSelectorPart(s string, depth int) (anchor bool, ok bool) {
	if s == "" {
		return false, false
	}
	if s[0] == '&' {
		anchor, s = true, s[1:]
	} else if s[0] == '*' {
		s = s[1:]
	} else {
		var tag string
		tag, s = selectorName(s)
		if tag != "" && !selectorTagKnown(tag) {
			return false, false
		}
	}
	for len(s) > 0 {
		switch s[0] {
		case '.':
			var name string
			name, s = selectorName(s[1:])
			if name == "" {
				return false, false
			}
		case '[':
			i := selectorClosing(s, '[', ']')
			if i < 0 {
				return false, false
			}
			name, value, has := strings.Cut(s[1:i], "=")
			name, value = strings.TrimSpace(name), strings.TrimSpace(value)
			if strings.HasPrefix(value, "\"") || strings.HasPrefix(value, "'") {
				if len(value) < 2 || value[len(value)-1] != value[0] {
					return false, false
				}
				value = value[1 : len(value)-1]
			}
			if !selectorAttrKnown(name) || has && value == "" {
				return false, false
			}
			s = s[i+1:]
		case ':':
			var name string
			name, s = selectorName(s[1:])
			if name == "" {
				return false, false
			}
			if len(s) > 0 && s[0] == '(' {
				close := selectorClosing(s, '(', ')')
				if close < 0 {
					return false, false
				}
				arg := strings.TrimSpace(s[1:close])
				s = s[close+1:]
				if name == "nth-child" {
					if arg != "odd" && arg != "even" {
						n, err := strconv.Atoi(arg)
						if err != nil || n <= 0 {
							return false, false
						}
					}
				} else {
					if name != "is" && name != "where" && name != "not" && name != "has" {
						return false, false
					}
					if !validSelector(arg, name == "has", depth+1) {
						return false, false
					}
				}
			} else if !isStateVariant(name) {
				switch name {
				case "enabled", "first-child", "last-child", "only-child":
				default:
					return false, false
				}
			}
		default:
			return false, false
		}
	}
	return anchor, true
}

func selectorTagKnown(tag string) bool {
	switch tag {
	case "div", "view", "text", "span", "scroll", "input", "textarea", "img", "image", "canvas", "svg", "video", "webview", "native":
		return true
	}
	return false
}

func selectorAttrKnown(name string) bool {
	if strings.HasPrefix(name, "data-") {
		return isDataVariant(name)
	}
	switch name {
	case "role", "disabled", "checked", "aria-checked", "aria-disabled", "aria-selected", "aria-expanded", "aria-busy", "aria-invalid", "aria-pressed":
		return true
	}
	return false
}

// Utility matching.

var (
	keywordSet       map[string]bool
	defaultColors    map[string]bool
	themeColors      map[string]bool
	cssNamedColorSet map[string]bool
)

func init() {
	keywordSet = map[string]bool{
		"flex": true, "inline-flex": true, "text-left": true, "text-right": true,
		"inset-ring": true, "truncate": true, "text-ellipsis": true, "text-clip": true,
		"line-clamp-none": true, "pointer-events-none": true, "pointer-events-auto": true, "pointer-events-box-none": true,
		"space-x-reverse": true, "space-y-reverse": true,
		"transition": true, "transition-all": true, "transition-colors": true,
		"transition-opacity": true, "transition-shadow": true, "transition-transform": true,
		"transition-none": true, "border": true, "outline": true,
		"outline-none": true, "outline-hidden": true, "outline-solid": true,
		"outline-dashed": true, "outline-dotted": true, "ring": true, "ring-inset": true,
		"shadow-none": true, "blur-none": true, "grayscale": true, "invert": true, "sepia": true,
		"bg-none": true, "bg-radial": true, "bg-conic": true,
		"transform-none": true, "translate-none": true, "scale-none": true, "rotate-none": true,
		"perspective-none": true, "justify-items-normal": true, "self-auto": true,
		"justify-self-auto": true, "place-self-auto": true, "text-current": true, "text-inherit": true,
		"fill-current": true, "stroke-current": true, "fill-inherit": true, "stroke-inherit": true,
		"block": true, "inline-block": true, "inline": true, "flow-root": true,
		"grid": true, "inline-grid": true, "hidden": true, "box-content": true,
		"static": true, "relative": true, "absolute": true, "fixed": true, "sticky": true,
		"visible": true, "invisible": true, "collapse": true,
		"overflow-hidden": true, "overflow-clip": true, "overflow-visible": true,
		"overflow-scroll": true, "overflow-auto": true,
		"overflow-x-hidden": true, "overflow-y-hidden": true,
		"overflow-x-auto": true, "overflow-y-auto": true,
		"overflow-x-scroll": true, "overflow-y-scroll": true,
		"flex-row": true, "flex-row-reverse": true, "flex-col": true, "flex-col-reverse": true,
		"flex-wrap": true, "flex-wrap-reverse": true, "flex-nowrap": true,
		"flex-auto": true, "flex-initial": true, "flex-none": true, "grow": true, "shrink": true,
		"justify-start": true, "justify-normal": true, "justify-end": true, "justify-center": true,
		"justify-between": true, "justify-around": true, "justify-evenly": true, "justify-stretch": true,
		"justify-items-start": true, "justify-items-end": true, "justify-items-center": true, "justify-items-stretch": true,
		"justify-self-start": true, "justify-self-end": true, "justify-self-center": true, "justify-self-stretch": true,
		"content-normal": true, "content-start": true, "content-end": true, "content-center": true,
		"content-between": true, "content-around": true, "content-evenly": true, "content-stretch": true,
		"items-start": true, "items-end": true, "items-center": true, "items-baseline": true, "items-stretch": true,
		"self-start": true, "self-end": true, "self-center": true, "self-stretch": true, "self-baseline": true,
		"place-content-center": true, "place-content-start": true, "place-content-end": true,
		"place-content-between": true, "place-content-stretch": true,
		"place-items-center": true, "place-items-start": true, "place-items-end": true, "place-items-stretch": true,
		"place-self-center": true, "place-self-start": true, "place-self-end": true, "place-self-stretch": true,
		"grid-flow-row": true, "grid-flow-col": true, "grid-flow-dense": true,
		"grid-flow-row-dense": true, "grid-flow-col-dense": true,
		"col-span-full": true, "row-span-full": true,
		"auto-cols-auto": true, "auto-cols-min": true, "auto-cols-max": true, "auto-cols-fr": true,
		"auto-rows-auto": true, "auto-rows-min": true, "auto-rows-max": true, "auto-rows-fr": true,
		"italic": true, "not-italic": true, "underline": true, "line-through": true, "no-underline": true,
		"decoration-solid": true, "decoration-double": true, "decoration-dotted": true,
		"decoration-dashed": true, "decoration-wavy": true, "decoration-auto": true,
		"decoration-from-font": true, "underline-offset-auto": true,
		"normal-nums": true, "small-caps": true, "oldstyle-nums": true, "lining-nums": true,
		"tabular-nums": true, "proportional-nums": true,
		"uppercase": true, "lowercase": true, "capitalize": true, "normal-case": true,
		"antialiased": true, "subpixel-antialiased": true,
		"text-start": true, "text-center": true, "text-end": true, "text-justify": true,
		"align-baseline": true, "align-text-top": true, "align-text-bottom": true,
		"align-middle": true, "align-center": true, "align-sub": true, "align-super": true,
		"whitespace-nowrap": true, "text-nowrap": true, "whitespace-normal": true,
		"text-wrap": true, "text-balance": true, "text-pretty": true,
		"select-none": true, "select-text": true, "select-auto": true,
		"border-solid": true, "border-dashed": true, "border-dotted": true,
		"border-hidden": true, "border-none": true,
		"rounded-full": true, "aspect-auto": true, "backface-hidden": true,
		"animate-spin": true, "animate-ping": true, "animate-pulse": true, "animate-bounce": true, "animate-none": true,
		"fill-none": true, "stroke-none": true,
	}
	defaultColors = map[string]bool{"black": true, "white": true, "transparent": true}
	for name := range Palette {
		for _, shade := range Shades {
			defaultColors[name+"-"+shade] = true
		}
	}
	themeColors = map[string]bool{
		// Palette roles (camelCase and kebab-case)
		"background": true, "surface": true, "surfaceHover": true, "surface-hover": true,
		"surfacePressed": true, "surface-pressed": true, "border": true, "text": true,
		"textMuted": true, "text-muted": true, "accent": true, "accentHover": true, "accent-hover": true,
		"accentPressed": true, "accent-pressed": true, "accentText": true, "accent-text": true,
		"danger": true, "warning": true, "success": true, "selection": true, "focus": true, "scrollbar": true,
		// DefaultTheme shadcn/ui tokens
		"foreground": true, "card": true, "card-foreground": true, "popover": true, "popover-foreground": true,
		"primary": true, "primary-foreground": true, "secondary": true, "secondary-foreground": true,
		"muted": true, "muted-foreground": true, "accent-foreground": true, "destructive": true,
		"input": true, "ring": true, "chart-1": true, "chart-2": true, "chart-3": true, "chart-4": true, "chart-5": true,
		"sidebar": true, "sidebar-foreground": true, "sidebar-primary": true, "sidebar-primary-foreground": true,
		"sidebar-accent": true, "sidebar-accent-foreground": true, "sidebar-border": true, "sidebar-ring": true,
		// DefaultTheme ui roles
		"inset": true, "raised": true, "field": true, "fieldBorder": true, "line": true,
		"faint": true, "accentFill": true, "light": true, "onLight": true, "track": true,
		"knob": true, "code": true, "info": true, "down": true,
	}
	cssNamedColorSet = make(map[string]bool, 150)
	for name := range strings.FieldsSeq(cssNamedColors) {
		cssNamedColorSet[name] = true
	}
}

func checkUtility(u string, extraColors map[string]bool) bool {
	if keywordSet[u] {
		return true
	}
	if u == "" {
		return false
	}
	neg := false
	if u[0] == '-' {
		u, neg = u[1:], true
		if u == "" {
			return false
		}
	}
	switch u[0] {
	case 'a':
		if v, ok := strings.CutPrefix(u, "aspect-"); ok {
			return !neg && (v == "square" || v == "video" || validRatio(v))
		}
		if v, ok := strings.CutPrefix(u, "auto-cols-"); ok {
			_, ok := arbitrary(v)
			return !neg && ok
		}
		if v, ok := strings.CutPrefix(u, "auto-rows-"); ok {
			_, ok := arbitrary(v)
			return !neg && ok
		}
	case 'b':
		if v, ok := strings.CutPrefix(u, "bg-"); ok {
			if !neg {
				if corner, ok := strings.CutPrefix(v, "linear-to-"); ok {
					return isGradientDirection(corner)
				}
				if corner, ok := strings.CutPrefix(v, "gradient-to-"); ok {
					return isGradientDirection(corner)
				}
			}
			if angle, ok := strings.CutPrefix(v, "linear-"); ok {
				return validAngle(angle)
			}
			if angle, ok := strings.CutPrefix(v, "conic-"); ok {
				return validAngle(angle)
			}
			if neg {
				return false
			}
			if a, ok := arbitrary(v); ok && strings.Contains(a, "gradient(") {
				return validCSSGradients(a)
			}
			return validColor(v, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "border"); ok {
			if neg {
				return false
			}
			if rest, ok := strings.CutPrefix(v, "-"); ok {
				switch rest {
				case "x", "y", "t", "r", "b", "l":
					return true
				}
				if len(rest) >= 2 && rest[1] == '-' {
					switch rest[0] {
					case 'x', 'y', 't', 'r', 'b', 'l':
						rest = rest[2:]
					}
				}
				return validWidth(rest) || validColor(rest, extraColors)
			}
			return false
		}
		if v, ok := strings.CutPrefix(u, "basis-"); ok {
			if neg {
				return false
			}
			if isContainerSize(v) {
				return true
			}
			return validSizeDecl(v, 'w')
		}
		if v, ok := strings.CutPrefix(u, "bottom-"); ok {
			return validSize(v, neg, true)
		}
		if v, ok := strings.CutPrefix(u, "backdrop-"); ok {
			if neg && !strings.HasPrefix(v, "hue-rotate-") {
				return false
			}
			return validFilter(v, true, extraColors)
		}
		if !neg {
			return validFilter(u, false, extraColors)
		}
	case 'c':
		if v, ok := strings.CutPrefix(u, "col-"); ok {
			if rest, ok := strings.CutPrefix(v, "span-"); ok {
				if neg {
					return false
				}
				if a, ok := arbitrary(rest); ok {
					rest = "[" + typeHint(a) + "]"
				}
				n, ok := parseInteger(rest)
				return ok && n >= 1
			}
			if rest, ok := strings.CutPrefix(v, "start-"); ok {
				return validGridLine(rest, neg)
			}
			if rest, ok := strings.CutPrefix(v, "end-"); ok {
				return validGridLine(rest, neg)
			}
			return validGridPlacement(v, neg)
		}
		if v, ok := strings.CutPrefix(u, "caret-"); ok {
			return !neg && validColor(v, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "cursor-"); ok {
			return !neg && isCursor(v)
		}
		if !neg {
			return validFilter(u, false, extraColors)
		}
	case 'd':
		if v, ok := strings.CutPrefix(u, "duration-"); ok {
			return !neg && validMillis(v)
		}
		if v, ok := strings.CutPrefix(u, "delay-"); ok {
			return !neg && validMillis(v)
		}
		if v, ok := strings.CutPrefix(u, "decoration-"); ok {
			if neg {
				return false
			}
			return validFontLength(v) || validColor(v, extraColors)
		}
		if !neg {
			return validFilter(u, false, extraColors)
		}
	case 'e':
		if v, ok := strings.CutPrefix(u, "ease-"); ok {
			if neg {
				return false
			}
			switch v {
			case "linear", "in", "out", "in-out":
				return true
			}
			a, ok := arbitrary(v)
			return ok && validCubicBezier(a)
		}
		if v, ok := strings.CutPrefix(u, "end-"); ok {
			return validSize(v, neg, true)
		}
	case 'f':
		if v, ok := strings.CutPrefix(u, "flex-"); ok {
			if neg {
				return false
			}
			if a, ok := arbitrary(v); ok && strings.Contains(a, " ") {
				f := strings.Fields(a)
				if len(f) != 3 {
					return false
				}
				g, ok1 := cssNumber(f[0])
				s, ok2 := cssNumber(f[1])
				ok3 := validNonNegCSSLengthOrPercent(f[2])
				return ok1 && ok2 && ok3 && g >= 0 && s >= 0 && isFinite32(float32(g)) && isFinite32(float32(s))
			}
			n, ok := parseNumber(v)
			return ok && n >= 0 && isFinite32(n)
		}
		if v, ok := strings.CutPrefix(u, "font-"); ok {
			return !neg && validFont(v)
		}
		if v, ok := strings.CutPrefix(u, "from-"); ok {
			if neg {
				return false
			}
			if pct, ok := strings.CutSuffix(v, "%"); ok {
				return digits(pct)
			}
			return validColor(v, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "fill-"); ok {
			return !neg && validColor(v, extraColors)
		}
	case 'g':
		if v, ok := strings.CutPrefix(u, "gap-"); ok {
			if neg {
				return false
			}
			if rest, ok := strings.CutPrefix(v, "x-"); ok {
				v = rest
			} else if rest, ok := strings.CutPrefix(v, "y-"); ok {
				v = rest
			}
			return validSpacing(v, false)
		}
		if v, ok := strings.CutPrefix(u, "grid-cols-"); ok {
			return !neg && validTracks(v)
		}
		if v, ok := strings.CutPrefix(u, "grid-rows-"); ok {
			return !neg && validTracks(v)
		}
		if v, ok := strings.CutPrefix(u, "grow-"); ok {
			return !neg && validPositiveNumeric(v)
		}
		if !neg {
			return validFilter(u, false, extraColors)
		}
	case 'h':
		if v, ok := strings.CutPrefix(u, "h-"); ok {
			return !neg && validSizeDecl(v, 'h')
		}
		if strings.HasPrefix(u, "hue-rotate-") {
			return validFilter(u, false, extraColors)
		}
	case 'i':
		if v, ok := strings.CutPrefix(u, "inset-"); ok {
			if rest, ok := strings.CutPrefix(v, "ring-"); ok {
				return !neg && (validWidth(rest) || validColor(rest, extraColors))
			}
			if rest, ok := strings.CutPrefix(v, "shadow-"); ok {
				if neg {
					return false
				}
				switch rest {
				case "2xs", "xs", "sm":
					return true
				}
				if a, ok := arbitrary(rest); ok && validCSSShadowList(a, true) {
					return true
				}
				return validColor(rest, extraColors)
			}
			if len(v) >= 2 && v[1] == '-' {
				switch v[0] {
				case 'x', 's', 'e', 'y':
					v = v[2:]
				}
			}
			return validSize(v, neg, true)
		}
		if v, ok := strings.CutPrefix(u, "indent-"); ok {
			if neg {
				return false
			}
			if _, ok := tokenVar(v); ok {
				return true
			}
			return validSpacing(v, false)
		}
		if !neg {
			return validFilter(u, false, extraColors)
		}
	case 'l':
		if v, ok := strings.CutPrefix(u, "leading-"); ok {
			return !neg && validLeading(v)
		}
		if v, ok := strings.CutPrefix(u, "left-"); ok {
			return validSize(v, neg, true)
		}
		if v, ok := strings.CutPrefix(u, "line-clamp-"); ok {
			if neg {
				return false
			}
			n, ok := parseInteger(v)
			return ok && n >= 0
		}
	case 'm':
		if len(u) >= 2 && u[1] == '-' {
			v := u[2:]
			if v == "auto" && !neg {
				return true
			}
			return checkEdgeSpacing("m-", v, true, neg)
		}
		if len(u) >= 3 && u[2] == '-' {
			switch u[1] {
			case 'x', 'y', 't', 'r', 'b', 'l', 's', 'e':
				v := u[3:]
				if v == "auto" && !neg {
					return true
				}
				return checkEdgeSpacing(u[:3], v, true, neg)
			}
		}
		if v, ok := strings.CutPrefix(u, "min-w-"); ok {
			if neg {
				return false
			}
			return isContainerSize(v) || validSizeDecl(v, 'w')
		}
		if v, ok := strings.CutPrefix(u, "min-h-"); ok {
			return !neg && validSizeDecl(v, 'h')
		}
		if v, ok := strings.CutPrefix(u, "max-w-"); ok {
			if neg {
				return false
			}
			return isContainerSize(v) || v == "prose" || validSizeDecl(v, 'w')
		}
		if v, ok := strings.CutPrefix(u, "max-h-"); ok {
			return !neg && validSizeDecl(v, 'h')
		}
		if v, ok := strings.CutPrefix(u, "mix-blend-"); ok {
			return !neg && isBlendMode(v)
		}
	case 'o':
		if v, ok := strings.CutPrefix(u, "opacity-"); ok {
			return !neg && validFraction(v)
		}
		if v, ok := strings.CutPrefix(u, "outline-"); ok {
			if rest, ok := strings.CutPrefix(v, "offset-"); ok {
				return validWidth(rest)
			}
			return !neg && (validWidth(v) || validColor(v, extraColors))
		}
		if v, ok := strings.CutPrefix(u, "object-"); ok {
			if neg {
				return false
			}
			if isObjectFit(v) || isObjectKeyword(v) {
				return true
			}
			if a, ok := arbitrary(v); ok {
				return validObjectPosition(a)
			}
			return false
		}
		if v, ok := strings.CutPrefix(u, "origin-"); ok {
			return !neg && isOrigin(v)
		}
	case 'p':
		if len(u) >= 2 && u[1] == '-' {
			return !neg && checkEdgeSpacing("p-", u[2:], false, false)
		}
		if len(u) >= 3 && u[2] == '-' {
			switch u[1] {
			case 'x', 'y', 't', 'r', 'b', 'l', 's', 'e':
				return !neg && checkEdgeSpacing(u[:3], u[3:], false, false)
			}
		}
		if v, ok := strings.CutPrefix(u, "perspective-"); ok {
			if neg {
				return false
			}
			switch v {
			case "dramatic", "near", "normal", "midrange", "distant":
				return true
			}
			if a, ok := arbitrary(v); ok {
				_, ok := parseLength(a)
				return ok
			}
			return false
		}
	case 'r':
		if v, ok := strings.CutPrefix(u, "rounded"); ok {
			return !neg && validRounded(v)
		}
		if v, ok := strings.CutPrefix(u, "ring-"); ok {
			if rest, ok := strings.CutPrefix(v, "offset-"); ok {
				return !neg && (validWidth(rest) || validColor(rest, extraColors))
			}
			return !neg && (validWidth(v) || validColor(v, extraColors))
		}
		if v, ok := strings.CutPrefix(u, "right-"); ok {
			return validSize(v, neg, true)
		}
		if v, ok := strings.CutPrefix(u, "rotate-"); ok {
			if len(v) >= 2 && v[1] == '-' && (v[0] == 'x' || v[0] == 'y' || v[0] == 'z') {
				v = v[2:]
			}
			return validAngle(v)
		}
		if v, ok := strings.CutPrefix(u, "row-"); ok {
			if rest, ok := strings.CutPrefix(v, "span-"); ok {
				if neg {
					return false
				}
				if a, ok := arbitrary(rest); ok {
					rest = "[" + typeHint(a) + "]"
				}
				n, ok := parseInteger(rest)
				return ok && n >= 1
			}
			if rest, ok := strings.CutPrefix(v, "start-"); ok {
				return validGridLine(rest, neg)
			}
			if rest, ok := strings.CutPrefix(v, "end-"); ok {
				return validGridLine(rest, neg)
			}
			return validGridPlacement(v, neg)
		}
	case 's':
		if v, ok := strings.CutPrefix(u, "shadow"); ok {
			if neg || (v != "" && v[0] != '-') {
				return false
			}
			rest := strings.TrimPrefix(v, "-")
			return validShadowLayers(rest, false) || validColor(rest, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "space-"); ok {
			if rest, ok := strings.CutPrefix(v, "x-"); ok {
				return validSpacing(rest, false)
			}
			if rest, ok := strings.CutPrefix(v, "y-"); ok {
				return validSpacing(rest, false)
			}
		}
		if v, ok := strings.CutPrefix(u, "size-"); ok {
			return !neg && validSizeDecl(v, 0)
		}
		if v, ok := strings.CutPrefix(u, "scale-"); ok {
			if len(v) >= 2 && v[1] == '-' && (v[0] == 'x' || v[0] == 'y') {
				v = v[2:]
			}
			return validPercent(v)
		}
		if v, ok := strings.CutPrefix(u, "shrink-"); ok {
			return !neg && validPositiveNumeric(v)
		}
		if v, ok := strings.CutPrefix(u, "stroke-"); ok {
			if neg {
				return false
			}
			if n, ok := parseNumber(v); ok && n >= 0 && isFinite32(n) {
				return true
			}
			if a, ok := arbitrary(v); ok {
				if p, ok := parseLength(strings.TrimPrefix(a, "length:")); ok && p >= 0 {
					return true
				}
			}
			return validColor(v, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "start-"); ok {
			return validSize(v, neg, true)
		}
		if v, ok := strings.CutPrefix(u, "skew-"); ok {
			if len(v) >= 2 && v[1] == '-' && (v[0] == 'x' || v[0] == 'y') {
				return validAngle(v[2:])
			}
		}
		if !neg {
			return validFilter(u, false, extraColors)
		}
	case 't':
		if v, ok := strings.CutPrefix(u, "text-"); ok {
			if rest, ok := strings.CutPrefix(v, "shadow"); ok {
				return !neg && validTextShadow(rest, extraColors)
			}
			return !neg && validText(v, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "top-"); ok {
			return validSize(v, neg, true)
		}
		if v, ok := strings.CutPrefix(u, "translate-"); ok {
			if len(v) >= 2 && v[1] == '-' && (v[0] == 'x' || v[0] == 'y') {
				v = v[2:]
			}
			if v == "auto" {
				return false
			}
			return validSize(v, neg, false)
		}
		if v, ok := strings.CutPrefix(u, "tracking-"); ok {
			return validTracking(v)
		}
		if v, ok := strings.CutPrefix(u, "to-"); ok {
			if neg {
				return false
			}
			if pct, ok := strings.CutSuffix(v, "%"); ok {
				return digits(pct)
			}
			return validColor(v, extraColors)
		}
		if v, ok := strings.CutPrefix(u, "transition-"); ok {
			if neg {
				return false
			}
			a, ok := arbitrary(v)
			return ok && validTransitionProperties(a)
		}
		if v, ok := strings.CutPrefix(u, "tint-"); ok {
			return !neg && validColor(v, extraColors)
		}
	case 'u':
		if v, ok := strings.CutPrefix(u, "underline-offset-"); ok {
			return validFontLength(v)
		}
	case 'v':
		if v, ok := strings.CutPrefix(u, "via-"); ok {
			if neg {
				return false
			}
			if pct, ok := strings.CutSuffix(v, "%"); ok {
				return digits(pct)
			}
			return validColor(v, extraColors)
		}
	case 'w':
		if v, ok := strings.CutPrefix(u, "w-"); ok {
			if neg {
				return false
			}
			return isContainerSize(v) || validSizeDecl(v, 'w')
		}
	case 'z':
		if v, ok := strings.CutPrefix(u, "z-"); ok {
			_, ok := parseInteger(v)
			return ok
		}
	}
	return false
}

func isGradientDirection(d string) bool {
	switch d {
	case "t", "r", "b", "l", "tr", "br", "bl", "tl":
		return true
	}
	return false
}

func checkEdgeSpacing(prefix, v string, signed, neg bool) bool {
	if a, ok := arbitrary(v); ok && strings.Contains(a, "env(") {
		if neg || (prefix[0] != 'p' && prefix[0] != 'm') || strings.ContainsAny(prefix[1:2], "se") {
			return false
		}
		return validEnvLength(a)
	}
	return validSpacing(v, signed)
}

func validSpacing(v string, signed bool) bool {
	if v == "px" || v == "0" {
		return true
	}
	if len(v) <= 6 && digits(v) {
		return true
	}
	if a, ok := arbitrary(v); ok {
		p, ok := parseLength(strings.TrimPrefix(a, "length:"))
		return ok && (signed || p >= 0)
	}
	n, ok := parseNumber(v)
	if !ok || math.Mod(float64(n)*4, 1) != 0 {
		return false
	}
	p := n * 4
	return isFinite32(p) && (signed || p >= 0)
}

func validSizeDecl(v string, axis byte) bool {
	if v == "screen" {
		return axis == 'w' || axis == 'h'
	}
	switch v {
	case "svw", "lvw", "dvw", "svh", "lvh", "dvh":
		return true
	}
	return validSize(v, false, false)
}

func validSize(v string, neg, signed bool) bool {
	switch v {
	case "full":
		return true
	case "auto":
		return !neg
	}
	if a, b, ok := strings.Cut(v, "/"); ok {
		if !digits(a) || !digits(b) {
			return false
		}
		d, err := strconv.Atoi(b)
		return err == nil && d != 0
	}
	if a, ok := arbitrary(v); ok {
		if p, ok := strings.CutSuffix(a, "%"); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
			val := float32(f)
			return err == nil && isFinite32(val) && (signed || val >= 0)
		}
	}
	return validSpacing(v, signed)
}

func parseLength(s string) (float32, bool) {
	s = strings.TrimSpace(s)
	scale := 1.0
	switch {
	case strings.HasSuffix(s, "px"):
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "rem"):
		s, scale = s[:len(s)-3], 16
	case strings.HasSuffix(s, "em"):
		s, scale = s[:len(s)-2], 16
	case strings.HasSuffix(s, "pt"):
		s, scale = s[:len(s)-2], 4.0/3
	default:
		if s != "0" {
			return 0, false
		}
	}
	f, err := strconv.ParseFloat(s, 32)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, false
	}
	p := float32(f * scale)
	return p, isFinite32(p)
}

func isFinite32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func cssNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	c := s[0]
	if !((c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-') {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
}

func cssLength(s string) (float32, bool) {
	s = strings.TrimSpace(s)
	scale := 1.0
	switch {
	case strings.HasSuffix(s, "px"):
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "pt"):
		s, scale = s[:len(s)-2], 4.0/3
	case strings.HasSuffix(s, "rem"):
		s, scale = s[:len(s)-3], 16
	}
	f, ok := cssNumber(s)
	if !ok {
		return 0, false
	}
	p := float32(f * scale)
	return p, isFinite32(p)
}

func validCSSLengthOrPercent(s string) bool {
	if p, ok := strings.CutSuffix(strings.TrimSpace(s), "%"); ok {
		f, ok := cssNumber(p)
		return ok && isFinite32(float32(f))
	}
	_, ok := cssLength(s)
	return ok
}

func validNonNegCSSLengthOrPercent(s string) bool {
	if p, ok := strings.CutSuffix(strings.TrimSpace(s), "%"); ok {
		f, ok := cssNumber(p)
		return ok && isFinite32(float32(f)) && f >= 0
	}
	p, ok := cssLength(s)
	return ok && p >= 0
}

func parseNumber(v string) (float32, bool) {
	if a, ok := arbitrary(v); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(a), 32)
		return float32(f), err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
	}
	if !bareNumber(v) {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 32)
	return float32(f), err == nil
}

func bareNumber(v string) bool {
	whole, frac, dot := strings.Cut(v, ".")
	return digits(whole) && (!dot || digits(frac))
}

func digits(v string) bool {
	if v == "" {
		return false
	}
	for i := range len(v) {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return true
}

func parseInteger(v string) (int, bool) {
	if a, ok := arbitrary(v); ok {
		n, err := strconv.Atoi(strings.TrimSpace(a))
		return n, err == nil
	}
	if !digits(v) {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	return n, err == nil
}

func validPercent(v string) bool {
	if a, ok := arbitrary(v); ok {
		if p, ok := strings.CutSuffix(strings.TrimSpace(a), "%"); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
			return err == nil && isFinite32(float32(f/100))
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(a), 32)
		return err == nil && isFinite32(float32(f))
	}
	n, ok := parseInteger(v)
	return ok && isFinite32(float32(n)/100)
}

func validFraction(v string) bool {
	if _, ok := arbitrary(v); ok {
		return validPercent(v)
	}
	f, ok := parseNumber(v)
	return ok && isFinite32(f/100)
}

func validRatio(v string) bool {
	if a, ok := arbitrary(v); ok {
		v = strings.ReplaceAll(a, " ", "")
		if n, d, cut := strings.Cut(v, "/"); cut {
			nf, ok1 := cssNumber(n)
			df, ok2 := cssNumber(d)
			if !ok1 || !ok2 || nf <= 0 || df <= 0 {
				return false
			}
			r := float32(nf / df)
			return isFinite32(r) && r > 0
		}
		f, ok := cssNumber(v)
		r := float32(f)
		return ok && isFinite32(r) && r > 0
	}
	if n, d, cut := strings.Cut(v, "/"); cut {
		if !bareNumber(n) || !bareNumber(d) {
			return false
		}
		nf, ok1 := cssNumber(n)
		df, ok2 := cssNumber(d)
		if !ok1 || !ok2 || nf <= 0 || df <= 0 {
			return false
		}
		r := float32(nf / df)
		return isFinite32(r) && r > 0
	}
	r, ok := parseNumber(v)
	return ok && isFinite32(r) && r > 0
}

func validPositiveNumeric(v string) bool {
	n, ok := parseNumber(v)
	if _, arb := arbitrary(v); !arb && !digits(v) {
		return false
	}
	return ok && n >= 0 && isFinite32(n)
}

func validAngle(v string) bool {
	if a, ok := arbitrary(v); ok {
		return validCSSAngle(a)
	}
	_, ok := parseInteger(v)
	return ok
}

func validCSSAngle(s string) bool {
	s = strings.TrimSpace(s)
	for _, u := range []struct {
		suffix string
		scale  float64
	}{{"deg", 1}, {"grad", 0.9}, {"rad", 180 / math.Pi}, {"turn", 360}} {
		if n, ok := strings.CutSuffix(s, u.suffix); ok {
			f, ok := cssNumber(n)
			return ok && isFinite32(float32(f*u.scale))
		}
	}
	f, ok := cssNumber(s)
	return ok && f == 0
}

func validWidth(v string) bool {
	if len(v) <= 9 && digits(v) {
		return true
	}
	if a, ok := arbitrary(v); ok {
		_, ok := parseLength(a)
		return ok
	}
	if v == "" || (v[0] != '+' && (v[0] < '0' || v[0] > '9')) {
		return false
	}
	n, err := strconv.Atoi(v)
	return err == nil && n >= 0
}

func validFontLength(v string) bool {
	if len(v) <= 9 && digits(v) {
		return true
	}
	a, ok := arbitrary(v)
	if !ok {
		if v == "" || (v[0] != '+' && (v[0] < '0' || v[0] > '9')) {
			return false
		}
		n, err := strconv.Atoi(v)
		return err == nil && n >= 0
	}
	a = strings.TrimSpace(a)
	if n, ok := strings.CutSuffix(a, "%"); ok {
		_, err := strconv.ParseFloat(n, 32)
		return err == nil
	}
	if n, ok := strings.CutSuffix(a, "em"); ok && !strings.HasSuffix(n, "r") {
		_, err := strconv.ParseFloat(n, 32)
		return err == nil
	}
	_, ok = parseLength(a)
	return ok
}

func typeHint(a string) string {
	for _, h := range []string{"number:", "length:", "integer:", "percentage:"} {
		if v, ok := strings.CutPrefix(a, h); ok {
			return v
		}
	}
	return a
}

func validTracks(v string) bool {
	if v == "none" {
		return true
	}
	if digits(v) {
		n, err := strconv.Atoi(v)
		return err == nil && n > 0
	}
	a, ok := arbitrary(v)
	if !ok {
		return false
	}
	return validGridTemplate(typeHint(a))
}

func validGridTemplate(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return true
	}
	var tokBuf [8]string
	tokens := splitGridTokensInto(s, tokBuf[:0])
	if len(tokens) == 0 {
		return false
	}
	tracks := 0
	for _, tok := range tokens {
		if strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") {
			continue
		}
		if strings.HasPrefix(tok, "repeat(") && strings.HasSuffix(tok, ")") {
			inner := tok[len("repeat(") : len(tok)-1]
			countStr, trackStr, ok := strings.Cut(inner, ",")
			if !ok {
				return false
			}
			countStr = strings.TrimSpace(countStr)
			if countStr != "auto-fill" && countStr != "auto-fit" {
				n, err := strconv.Atoi(countStr)
				if err != nil || n <= 0 {
					return false
				}
			}
			if !validGridTemplate(trackStr) {
				return false
			}
			tracks++
			continue
		}
		if !validTrackSize(tok) {
			return false
		}
		tracks++
	}
	return tracks > 0
}

func splitGridTokensInto(s string, out []string) []string {
	depth, start := 0, -1
	for i := range len(s) {
		c := s[i]
		switch {
		case c == '(' || c == '[':
			if start < 0 {
				start = i
			}
			depth++
		case c == ')' || c == ']':
			depth--
			if depth < 0 {
				return nil
			}
		case (c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' || (c >= 0x80 && unicode.IsSpace(rune(c)))) && depth == 0:
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if depth != 0 {
		return nil
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

func validTrackSize(tok string) bool {
	switch tok {
	case "auto", "min-content", "max-content":
		return true
	}
	if strings.HasPrefix(tok, "minmax(") && strings.HasSuffix(tok, ")") {
		a, b, ok := strings.Cut(tok[len("minmax("):len(tok)-1], ",")
		return ok && validTrackBreadth(strings.TrimSpace(a)) && validTrackBreadth(strings.TrimSpace(b))
	}
	if strings.HasPrefix(tok, "fit-content(") && strings.HasSuffix(tok, ")") {
		return validNonNegCSSLengthOrPercent(tok[len("fit-content(") : len(tok)-1])
	}
	return validTrackBreadth(tok)
}

func validTrackBreadth(tok string) bool {
	switch tok {
	case "auto", "min-content", "max-content":
		return true
	}
	if n, ok := strings.CutSuffix(tok, "fr"); ok {
		f, ok := cssNumber(n)
		return ok && f >= 0
	}
	return validNonNegCSSLengthOrPercent(tok)
}

func validGridLine(v string, neg bool) bool {
	if v == "auto" && !neg {
		return true
	}
	if a, ok := arbitrary(v); ok {
		named, ok := parseGridPlacement(typeHint(a))
		return ok && (!neg || !named)
	}
	n, ok := parseInteger(v)
	return ok && n != 0
}

func validGridPlacement(v string, neg bool) bool {
	if v == "auto" && !neg {
		return true
	}
	a, ok := arbitrary(v)
	if !ok {
		n, isInt := parseInteger(v)
		return isInt && n != 0
	}
	a = typeHint(a)
	if neg {
		_, err := strconv.Atoi(a)
		return err == nil
	}
	// Core's placement() accepts any non-neg arbitrary value (invalid ones set nothing).
	return true
}

func parseGridPlacement(s string) (named bool, ok bool) {
	f := strings.Fields(s)
	switch {
	case len(f) == 1 && f[0] == "auto":
		return false, true
	case len(f) == 2 && f[0] == "span":
		n, err := strconv.Atoi(f[1])
		return false, err == nil && n >= 1
	case len(f) == 1:
		if n, err := strconv.Atoi(f[0]); err == nil {
			return false, n != 0
		}
		return true, gridName(f[0])
	case len(f) == 2 && gridName(f[0]):
		n, err := strconv.Atoi(f[1])
		return true, err == nil && n != 0
	}
	return false, false
}

func gridName(s string) bool {
	if s == "" || s == "span" || s == "auto" || unicode.IsDigit(rune(s[0])) ||
		len(s) > 1 && s[0] == '-' && unicode.IsDigit(rune(s[1])) {
		return false
	}
	for _, c := range s {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func validFont(v string) bool {
	switch v {
	case "thin", "extralight", "light", "normal", "medium", "semibold", "bold", "extrabold", "black",
		"sans", "serif", "mono":
		return true
	}
	if _, ok := arbitrary(v); ok {
		return true
	}
	hint, _, ok := typedToken(v)
	if !ok {
		return false
	}
	switch hint {
	case "", "number", "weight", "family-name":
		return true
	}
	return false
}

func validText(v string, extraColors map[string]bool) bool {
	name, lead, hasLead := cutModifier(v)
	if isTextSize(name) {
		if !hasLead {
			return true
		}
		return validLeading(lead)
	}
	if a, ok := arbitrary(v); ok {
		if p, ok := parseLength(strings.TrimPrefix(a, "length:")); ok {
			return p >= 0
		}
	}
	if _, ok := tokenVar(v); ok && strings.HasPrefix(v, "(length:") {
		return true
	}
	return validColor(v, extraColors)
}

func isTextSize(name string) bool {
	switch name {
	case "xs", "sm", "base", "lg", "xl", "2xl", "3xl", "4xl", "5xl", "6xl", "7xl", "8xl", "9xl":
		return true
	}
	return false
}

func validLeading(v string) bool {
	switch v {
	case "none", "tight", "snug", "normal", "relaxed", "loose":
		return true
	}
	if a, ok := arbitrary(v); ok {
		if n, err := strconv.ParseFloat(a, 32); err == nil && n >= 0 {
			return true
		}
		if n, ok := strings.CutSuffix(a, "%"); ok {
			f, err := strconv.ParseFloat(n, 32)
			return err == nil && f >= 0
		}
		if n, ok := strings.CutSuffix(a, "em"); ok && !strings.HasSuffix(n, "r") {
			f, err := strconv.ParseFloat(n, 32)
			return err == nil && f >= 0
		}
		p, ok := parseLength(a)
		return ok && p >= 0
	}
	return validSpacing(v, false)
}

func validTracking(v string) bool {
	switch v {
	case "tighter", "tight", "normal", "wide", "wider", "widest":
		return true
	}
	if a, ok := arbitrary(v); ok {
		if e, ok := strings.CutSuffix(a, "em"); ok {
			_, err := strconv.ParseFloat(e, 32)
			return err == nil
		}
		_, ok := parseLength(a)
		return ok
	}
	return false
}

func typedToken(v string) (hint, name string, ok bool) {
	inner, ok := strings.CutPrefix(v, "(")
	if !ok || !strings.HasSuffix(inner, ")") {
		return "", "", false
	}
	inner = strings.TrimSuffix(inner, ")")
	if n, has := strings.CutPrefix(inner, "--"); has && n != "" {
		return "", n, true
	}
	h, rest, has := strings.Cut(inner, ":")
	if !has {
		return "", "", false
	}
	n, has := strings.CutPrefix(rest, "--")
	if !has || n == "" {
		return "", "", false
	}
	return h, n, true
}

func tokenVar(v string) (string, bool) {
	hint, name, ok := typedToken(v)
	if !ok || (hint != "" && hint != "length") {
		return "", false
	}
	return name, true
}

func validRounded(v string) bool {
	size := ""
	if v != "" {
		if v[0] != '-' {
			return false
		}
		rest := v[1:]
		matched := false
		if len(rest) >= 2 && (len(rest) == 2 || rest[2] == '-') {
			switch rest[:2] {
			case "tl", "tr", "br", "bl", "ss", "se", "ee", "es":
				if len(rest) > 2 {
					size = rest[3:]
				}
				matched = true
			}
		}
		if !matched && len(rest) >= 1 && (len(rest) == 1 || rest[1] == '-') {
			switch rest[0] {
			case 't', 'r', 'b', 'l', 's', 'e':
				if len(rest) > 1 {
					size = rest[2:]
				}
				matched = true
			}
		}
		if !matched {
			size = rest
		}
	}
	if _, ok := tokenVar(size); ok {
		return true
	}
	switch size {
	case "", "none", "full", "xs", "sm", "md", "lg", "xl", "2xl", "3xl", "4xl":
		return true
	}
	a, ok := arbitrary(size)
	if !ok {
		return false
	}
	r, ok := parseLength(a)
	return ok && r >= 0
}

func validTextShadow(v string, extraColors map[string]bool) bool {
	if v == "-none" {
		return true
	}
	c, ok := strings.CutPrefix(v, "-")
	if !ok {
		return false
	}
	name, mod, hasMod := cutModifier(c)
	switch name {
	case "2xs", "xs", "sm", "md", "lg":
		return !hasMod || validFraction(mod)
	}
	return validColor(c, extraColors)
}

func validShadowLayers(v string, drop bool) bool {
	name, mod, hasMod := cutModifier(v)
	known := false
	switch name {
	case "", "xs", "sm", "md", "lg", "xl", "2xl":
		known = true
	case "2xs":
		known = !drop
	}
	if !known {
		a, ok := arbitrary(name)
		if !ok || !validCSSShadowList(a, !drop) {
			return false
		}
	}
	return !hasMod || validFraction(mod)
}

func validFilter(v string, backdrop bool, extraColors map[string]bool) bool {
	if rest, ok := strings.CutPrefix(v, "blur"); ok && (rest == "" || rest[0] == '-') {
		size := strings.TrimPrefix(rest, "-")
		switch size {
		case "", "none", "xs", "sm", "md", "lg", "xl", "2xl", "3xl":
			return true
		}
		a, ok := arbitrary(size)
		if !ok {
			return false
		}
		r, ok := parseLength(a)
		return ok && isFinite32(r) && r >= 0
	}
	for _, p := range []string{"brightness-", "contrast-", "saturate-", "grayscale-", "invert-", "sepia-"} {
		if n, ok := strings.CutPrefix(v, p); ok {
			return validNonNegPercent(n)
		}
	}
	if backdrop {
		if n, ok := strings.CutPrefix(v, "opacity-"); ok {
			return validNonNegFraction(n)
		}
		switch v {
		case "grayscale", "invert", "sepia":
			return true
		}
	}
	if n, ok := strings.CutPrefix(v, "hue-rotate-"); ok {
		return validAngle(n)
	}
	if size, ok := strings.CutPrefix(v, "drop-shadow"); ok && !backdrop {
		if size != "" && size[0] != '-' {
			return false
		}
		rest := strings.TrimPrefix(size, "-")
		if rest == "none" {
			return true
		}
		return validShadowLayers(rest, true) || validColor(rest, extraColors)
	}
	return false
}

func validNonNegPercent(v string) bool {
	if a, ok := arbitrary(v); ok {
		if p, ok := strings.CutSuffix(strings.TrimSpace(a), "%"); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
			val := float32(f / 100)
			return err == nil && isFinite32(val) && val >= 0
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(a), 32)
		val := float32(f)
		return err == nil && isFinite32(val) && val >= 0
	}
	n, ok := parseInteger(v)
	return ok && n >= 0
}

func validNonNegFraction(v string) bool {
	if _, ok := arbitrary(v); ok {
		return validNonNegPercent(v)
	}
	f, ok := parseNumber(v)
	return ok && isFinite32(f/100) && f >= 0
}

func validMillis(v string) bool {
	if len(v) <= 9 && digits(v) {
		return true
	}
	if a, ok := arbitrary(v); ok {
		_, err := time.ParseDuration(a)
		return err == nil
	}
	if v == "" || (v[0] != '+' && (v[0] < '0' || v[0] > '9')) {
		return false
	}
	n, err := strconv.Atoi(v)
	return err == nil && n >= 0
}

func validCubicBezier(s string) bool {
	args, ok := strings.CutPrefix(strings.TrimSpace(s), "cubic-bezier(")
	if !ok {
		return false
	}
	args, ok = strings.CutSuffix(args, ")")
	if !ok {
		return false
	}
	var n [4]float32
	rest := args
	for i := range 4 {
		var part string
		if i < 3 {
			var cut bool
			part, rest, cut = strings.Cut(rest, ",")
			if !cut {
				return false
			}
		} else {
			if strings.IndexByte(rest, ',') >= 0 {
				return false
			}
			part = rest
		}
		f, ok := cssNumber(part)
		if !ok || !isFinite32(float32(f)) {
			return false
		}
		n[i] = float32(f)
	}
	return n[0] >= 0 && n[0] <= 1 && n[2] >= 0 && n[2] <= 1
}

func validTransitionProperties(s string) bool {
	count := 0
	for raw := range strings.SplitSeq(s, ",") {
		name := strings.TrimSpace(raw)
		if name == "" {
			return false
		}
		count++
		switch name {
		case "all", "none",
			"background-color", "backgroundColor", "background",
			"color", "colors", "text-decoration-color", "fill", "stroke",
			"--tw-gradient-from", "--tw-gradient-via", "--tw-gradient-to",
			"border-color", "borderColor", "outline-color", "outlineColor",
			"border-radius", "borderRadius", "border-width", "borderWidth",
			"outline-width", "outlineWidth", "outline-offset", "outlineOffset",
			"opacity", "transform", "translate", "scale", "rotate",
			"box-shadow", "boxShadow", "shadow", "filter", "clip-path", "clipPath",
			"width", "height", "min-width", "minWidth", "max-width", "maxWidth",
			"min-height", "minHeight", "max-height", "maxHeight",
			"top", "right", "bottom", "left", "inset", "margin", "padding", "gap",
			"mask-image", "maskImage", "-webkit-mask-image", "mask",
			"backdrop-filter", "display", "visibility", "content-visibility", "overlay", "pointer-events":
		default:
			return false
		}
	}
	return count > 0
}

func isBlendMode(v string) bool {
	switch v {
	case "normal", "multiply", "screen", "overlay", "darken", "lighten",
		"color-dodge", "color-burn", "hard-light", "soft-light", "difference",
		"exclusion", "hue", "saturation", "color", "luminosity", "plus-lighter", "plus-darker":
		return true
	}
	return false
}

func isOrigin(v string) bool {
	switch v {
	case "center", "top", "top-right", "right", "bottom-right", "bottom", "bottom-left", "left", "top-left":
		return true
	}
	return false
}

func isCursor(v string) bool {
	switch v {
	case "auto", "default", "pointer", "text", "wait", "progress", "help", "crosshair",
		"move", "grab", "grabbing", "not-allowed", "zoom-in", "zoom-out",
		"col-resize", "row-resize", "none", "nwse-resize", "nesw-resize":
		return true
	}
	return false
}

func isObjectFit(v string) bool {
	switch v {
	case "contain", "cover", "fill", "none", "scale-down":
		return true
	}
	return false
}

func isObjectKeyword(v string) bool {
	switch v {
	case "center", "top", "bottom", "left", "right",
		"top-left", "left-top", "top-right", "right-top",
		"bottom-left", "left-bottom", "bottom-right", "right-bottom":
		return true
	}
	return false
}

func validObjectPosition(s string) bool {
	type word struct {
		kw string
		ok bool
	}
	read := func(w string) word {
		switch w {
		case "left", "right", "top", "bottom", "center":
			return word{kw: w, ok: true}
		}
		return word{ok: validCSSLengthOrPercent(w)}
	}
	isHoriz := func(w word) bool { return w.kw == "" || w.kw == "left" || w.kw == "center" || w.kw == "right" }
	isVert := func(w word) bool { return w.kw == "" || w.kw == "top" || w.kw == "center" || w.kw == "bottom" }
	f := strings.Fields(s)
	switch len(f) {
	case 1:
		w := read(f[0])
		return w.ok
	case 2:
		a, b := read(f[0]), read(f[1])
		if !a.ok || !b.ok {
			return false
		}
		if a.kw != "" && b.kw != "" && (a.kw == "top" || a.kw == "bottom" || b.kw == "left" || b.kw == "right") {
			a, b = b, a
		}
		return isHoriz(a) && isVert(b)
	case 4:
		var hasX, hasY bool
		for i := 0; i < 4; i += 2 {
			if !validCSSLengthOrPercent(f[i+1]) {
				return false
			}
			switch f[i] {
			case "left", "right":
				if hasX {
					return false
				}
				hasX = true
			case "top", "bottom":
				if hasY {
					return false
				}
				hasY = true
			default:
				return false
			}
		}
		return hasX && hasY
	}
	return false
}

func cutModifier(v string) (string, string, bool) {
	depth := 0
	for i := len(v) - 1; i >= 0; i-- {
		switch v[i] {
		case ']', ')':
			depth++
		case '[', '(':
			depth--
		case '/':
			if depth == 0 {
				return v[:i], v[i+1:], true
			}
		}
	}
	return v, "", false
}

func validColor(v string, extraColors map[string]bool) bool {
	name, mod, hasMod := cutModifier(v)
	if hasMod && !validFraction(mod) {
		return false
	}
	if name == "current" || defaultColors[name] {
		return true
	}
	if a, ok := arbitrary(name); ok {
		a = strings.TrimPrefix(a, "color:")
		if strings.HasPrefix(a, "length:") || strings.HasPrefix(a, "number:") {
			return false
		}
		return validCSSColor(a)
	}
	if inner, ok := strings.CutPrefix(name, "(--"); ok && strings.HasSuffix(inner, ")") {
		role := strings.TrimPrefix(strings.TrimSuffix(inner, ")"), "color:")
		return isThemeColor(role) || extraColors[role]
	}
	return isThemeColor(name) || extraColors[name]
}

func isThemeColor(name string) bool {
	if themeColors[name] {
		return true
	}
	if strings.IndexByte(name, '-') < 0 {
		return false
	}
	var buf [64]byte
	if len(name) <= len(buf) {
		n := 0
		upper := false
		for i := range len(name) {
			c := name[i]
			if c == '-' {
				upper = true
				continue
			}
			if upper {
				if c >= 'a' && c <= 'z' {
					c -= 'a' - 'A'
				} else if c >= 0x80 {
					return themeColors[camel(name)]
				}
				upper = false
			}
			buf[n] = c
			n++
		}
		return themeColors[string(buf[:n])]
	}
	return themeColors[camel(name)]
}

func camel(s string) string {
	parts := strings.Split(s, "-")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

func validCSSColor(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	if strings.EqualFold(v, "currentColor") || strings.EqualFold(v, "transparent") {
		return true
	}
	if h, ok := strings.CutPrefix(v, "#"); ok {
		switch len(h) {
		case 3, 4, 6, 8:
			for i := range len(h) {
				c := h[i]
				if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
					return false
				}
			}
			return true
		}
		return false
	}
	if open := strings.IndexByte(v, '('); open > 0 && v[len(v)-1] == ')' {
		fn := strings.TrimSpace(v[:open])
		inner := v[open+1 : len(v)-1]
		switch {
		case strings.EqualFold(fn, "rgb"), strings.EqualFold(fn, "rgba"),
			strings.EqualFold(fn, "hsl"), strings.EqualFold(fn, "hsla"),
			strings.EqualFold(fn, "oklab"), strings.EqualFold(fn, "oklch"):
			count := 0
			inField := false
			for i := range len(inner) {
				c := inner[i]
				if c == ',' || c == '/' || c == ' ' || c == '\t' || c == '\n' || c == '\r' {
					inField = false
				} else if !inField {
					inField = true
					count++
					if count > 4 {
						return false
					}
				}
			}
			return count == 3 || count == 4
		case strings.EqualFold(fn, "color-mix"):
			trimmed := strings.TrimSpace(inner)
			return len(trimmed) >= 3 && strings.EqualFold(trimmed[:3], "in ") && strings.IndexByte(inner, ',') >= 0
		}
		return false
	}
	// Standard CSS named colors (ASCII lowercase lookup into cssNamedColorSet).
	if len(v) > 32 {
		return false
	}
	var buf [32]byte
	for i := range len(v) {
		c := v[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return cssNamedColorSet[string(buf[:len(v)])]
}

const cssNamedColors = " aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen "

func splitTopInto(s string, sep byte, parts []string) []string {
	depth, start := 0, 0
	for i := range len(s) {
		c := s[i]
		switch {
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == sep && depth == 0:
			parts = append(parts, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	return append(parts, strings.TrimSpace(s[start:]))
}

func cssWordsInto(s string, out []string) []string {
	depth, start := 0, -1
	for i, c := range s {
		switch {
		case c == '(' || c == '[':
			depth++
			if start < 0 {
				start = i
			}
		case c == ')' || c == ']':
			depth--
		case (c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' || (c >= 0x80 && unicode.IsSpace(c))) && depth == 0:
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

func validCSSShadowList(s string, allowInsetSpread bool) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return true
	}
	var buf [4]string
	for _, part := range splitTopInto(s, ',', buf[:0]) {
		if !validCSSShadow(part, allowInsetSpread) {
			return false
		}
	}
	return true
}

func validCSSShadow(s string, allowInsetSpread bool) bool {
	var lengths [4]float32
	nLen := 0
	insetSeen, colorSeen := false, false
	var wordBuf [8]string
	for _, w := range cssWordsInto(s, wordBuf[:0]) {
		if w == "inset" {
			if !allowInsetSpread || insetSeen {
				return false
			}
			insetSeen = true
		} else if l, ok := cssLength(w); ok {
			if nLen >= len(lengths) {
				return false
			}
			lengths[nLen] = l
			nLen++
		} else if validCSSColor(w) && !colorSeen {
			colorSeen = true
		} else {
			return false
		}
	}
	switch nLen {
	case 4:
		return allowInsetSpread && lengths[2] >= 0
	case 3:
		return lengths[2] >= 0
	case 2:
		return true
	}
	return false
}

func validCSSGradients(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return true
	}
	var partBuf [4]string
	var argBuf [8]string
	for _, part := range splitTopInto(s, ',', partBuf[:0]) {
		p := strings.TrimSpace(part)
		open := strings.IndexByte(p, '(')
		if open < 0 || !strings.HasSuffix(p, ")") {
			return false
		}
		name := strings.TrimPrefix(strings.TrimSpace(p[:open]), "repeating-")
		switch name {
		case "linear-gradient", "radial-gradient", "conic-gradient":
		default:
			return false
		}
		if len(splitTopInto(p[open+1:len(p)-1], ',', argBuf[:0])) < 2 {
			return false
		}
	}
	return true
}

func validEnvLength(s string) bool {
	inner := strings.TrimSpace(s)
	if c, ok := strings.CutPrefix(inner, "calc("); ok {
		if !strings.HasSuffix(c, ")") {
			return false
		}
		inner = strings.TrimSuffix(c, ")")
		inner = strings.ReplaceAll(strings.ReplaceAll(inner, "+", " + "), ")-", ") - ")
	}
	hasEnv := false
	sign := 1
	var wordBuf [8]string
	for _, w := range cssWordsInto(inner, wordBuf[:0]) {
		switch {
		case w == "+":
			sign = 1
		case w == "-":
			sign = -1
		case strings.HasPrefix(w, "env(") && strings.HasSuffix(w, ")"):
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w, "env("), ")"))
			if i := strings.IndexByte(name, ','); i >= 0 {
				name = strings.TrimSpace(name[:i])
			}
			if hasEnv || sign < 0 {
				return false
			}
			switch name {
			case "safe-area-inset-top", "safe-area-inset-right", "safe-area-inset-bottom", "safe-area-inset-left", "keyboard-inset-height":
				hasEnv = true
			default:
				return false
			}
		default:
			if _, ok := cssLength(w); !ok {
				return false
			}
		}
	}
	return hasEnv
}
