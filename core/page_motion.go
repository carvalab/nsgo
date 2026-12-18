package core

import (
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ScreenTransitionEvent describes a screen entering or leaving its stack.
type ScreenTransitionEvent struct {
	// Closing is true for a pop, including a back gesture that later cancels.
	Closing bool
}

func (t *Tree) beginPageGesture(top *node) {
	if t.backPage == top {
		return
	}
	t.cancelPageGesture()
	if stack := top.screen.stack; stack != nil {
		if m := t.pageMotions[stack]; m != nil {
			t.endPageMotion(stack, m, true)
		}
	}
	t.backPage = top
	if fn := top.screen.screen.OnTransitionStart; fn != nil {
		t.within(top.owner, func() { fn(ScreenTransitionEvent{Closing: true}) })
	}
}

func (t *Tree) cancelPageGesture() {
	top := t.backPage
	t.backPage = nil
	if top != nil && !top.deleted {
		if fn := top.screen.screen.OnGestureCancel; fn != nil {
			t.within(top.owner, func() { fn(ScreenTransitionEvent{Closing: true}) })
		}
	}
}

// pageMotion lives on the stack, which outlives a page removed on pop.
type pageMotion struct {
	top                                   *node
	scope                                 *Scope
	done                                  func()
	shader, native, shared, fade, started bool
	request                               uint32
	from                                  map[string]Bounds
	bound                                 []*node
}

// pageMatches visits only this page's layout tree. A nested stack and an overlay have their own transitions.
func pageMatches(n *node, visit func(*node)) {
	for _, c := range n.children {
		if c.hoist != nil || c.isStack || c.screen != nil || c.style.Display == DisplayNone {
			continue
		}
		if c.match != "" {
			visit(c)
		}
		pageMatches(c, visit)
	}
}

func (t *Tree) beginPageMotion(stack, last, top, page *node, closing, shader bool) {
	if page.screen.gesturePopped {
		return
	}
	s := page.screen.screen
	ev := ScreenTransitionEvent{Closing: closing}
	if start := s.OnTransitionStart; start != nil {
		t.after(stack, func() { start(ev) })
	}
	var done func()
	if end := s.OnTransitionEnd; end != nil {
		done = func() { end(ev) }
	}
	env := t.root.Env()
	native := env.hostUntracked() == OSIOS && top.screen.native
	shared := s.Animation == ScreenShared && !shader
	// A ScreenFade page fades in through the core where UIKit does not run the fade. Outside iOS the page underneath hides at once, so it fades in over the stack rather than cross-fading.
	fade := s.Animation == ScreenFade && !shader && !native
	if env.reduce.GetUntracked() || !shader && (s.Animation == ScreenNone || !native && !shared && !fade) {
		if done != nil {
			t.after(stack, done)
		}
		return
	}
	if done == nil && !shared && !fade {
		return
	}
	m := &pageMotion{top: top, done: done, native: native, shared: shared, fade: fade, shader: shader}
	if t.pageMotions == nil {
		t.pageMotions = make(map[*node]*pageMotion)
	}
	t.pageMotions[stack] = m
	if shared {
		// Save the source before the next layout hides it. The destination is read after layout, including on a pop to an already mounted page.
		m.from = make(map[string]Bounds)
		pageMatches(last, func(n *node) {
			if t.heroShowing(n) {
				m.from[n.match] = t.surfaceBounds(n)
			}
		})
	}
}

// heroShowing reports whether n shows: laid out and not scrolled out of the scroll views around it. A shared element pairs only with a source that shows, so one scrolled away flies nothing.
func (t *Tree) heroShowing(n *node) bool {
	if !n.created || n.frame.Size.Width <= 0 || n.frame.Size.Height <= 0 {
		return false
	}
	own := t.surfaceBounds(n)
	for p := n.parent; p != nil; p = p.parent {
		if p.scroll == nil {
			continue
		}
		box := t.surfaceBounds(p)
		if own.Origin.X+own.Size.Width <= box.Origin.X || own.Origin.X >= box.Origin.X+box.Size.Width ||
			own.Origin.Y+own.Size.Height <= box.Origin.Y || own.Origin.Y >= box.Origin.Y+box.Size.Height {
			return false
		}
	}
	return true
}

// emitPageMotions binds the incoming views after layout and before emit computes their transformed overflow.
func (t *Tree) emitPageMotions() {
	for stack, m := range t.pageMotions {
		if m.started || m.shader {
			continue
		}
		m.started = true
		if m.native {
			// UIKit owns completion, including interruptions and changes without a slide.
			m.request = t.anim.wait(stack.owner, func(driver.Event) {
				t.endPageMotion(stack, m, true)
			})
			m.top.screen.transitionRequest = m.request
			t.mark(m.top)
		}
		if !m.shared && !m.fade {
			continue
		}
		t.within(stack.owner, func() { m.scope = stack.owner.Child() })
		t.within(m.scope, func() {
			progress := NewAnimatedValue(m.scope, 0)
			if !m.native {
				opacity := Mul(progress, Constant(m.top.style.Opacity.Value()))
				t.bindPageView(m, m.top, &AnimatedStyle{Opacity: opacity})
			}
			if m.shared {
				left := Sub(Constant(1), progress)
				pageMatches(m.top, func(n *node) {
					from, ok := m.from[n.match]
					if !ok || n.frame.Size.Width <= 0 || n.frame.Size.Height <= 0 {
						return
					}
					delete(m.from, n.match)
					to := t.surfaceBounds(n)
					x := from.Origin.X - to.Origin.X + (from.Size.Width-to.Size.Width)/2
					y := from.Origin.Y - to.Origin.Y + (from.Size.Height-to.Size.Height)/2
					t.bindPageView(m, n, &AnimatedStyle{
						TranslateX: Mul(left, Constant(x)),
						TranslateY: Mul(left, Constant(y)),
						ScaleX:     Add(progress, Mul(left, Constant(from.Size.Width/to.Size.Width))),
						ScaleY:     Add(progress, Mul(left, Constant(from.Size.Height/to.Size.Height))),
					})
				})
			}
			m.from = nil
			m.scope.StartAnimation(Timing(progress, 1, TimingConfig{Duration: 350 * time.Millisecond, Easing: BezierEasing(driver.KeyboardCurve)}), func(bool) {
				if !m.native {
					t.endPageMotion(stack, m, true)
				}
			})
		})
	}
}

func (t *Tree) bindPageView(m *pageMotion, n *node, style *AnimatedStyle) {
	if n.anim == nil {
		n.ownExtra().anim = &viewAnimation{}
	}
	n.anim.page = style
	t.mark(n)
	m.bound = append(m.bound, n)
}

func (t *Tree) endPageMotion(stack *node, m *pageMotion, notify bool) {
	if t.pageMotions[stack] != m {
		return
	}
	delete(t.pageMotions, stack)
	if m.request != 0 {
		delete(t.anim.waits, m.request)
	}
	for _, n := range m.bound {
		if !n.deleted && n.anim != nil {
			n.anim.page = nil
			t.mark(n)
		}
	}
	if m.scope != nil {
		m.scope.Dispose()
	}
	if notify && !stack.deleted && m.done != nil {
		if t.rt.committing {
			t.after(stack, m.done)
		} else {
			t.within(stack.owner, m.done)
		}
	}
}
