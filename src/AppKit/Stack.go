package ffi

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitStackMainThread"

// NSUserInterfaceLayoutOrientation, NSLayoutAttribute, NSStackViewGravity, NSLayoutPriority.
const (
	horizontal      = 0
	vertical        = 1
	alignLeading    = 5
	alignCenterY    = 10
	gravityLeading  = 1
	gravityTrailing = 3
	priorityHigh    = float32(750)
	priorityLow     = float32(250)
	rowSpacing      = 8.0
)

type edgeInsets struct{ Top, Left, Bottom, Right float64 }

// NewColumnImpl is a vertical stack view; every view in it is as wide as it within its insets.
func NewColumnImpl(insets int, spacing int, views []int) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = newColumn(float64(insets), float64(spacing), views)
	})
	return int(uintptr(made))
}

func newColumn(insets float64, spacing float64, views []int) objc.ID {
	column := send(send(class("NSStackView"), "alloc"), "initWithFrame:", rect{})
	send(column, "setOrientation:", vertical)
	send(column, "setAlignment:", alignLeading)
	send(column, "setSpacing:", spacing)
	send(column, "setEdgeInsets:", edgeInsets{Top: insets, Left: insets, Bottom: insets, Right: insets})
	send(column, "setTranslatesAutoresizingMaskIntoConstraints:", false)
	send(column, "setDetachesHiddenViews:", true)
	columnInsets.Store(column, insets)
	arrangeInColumn(column, insets, views)
	return column
}

// columnInsets keeps each column's insets, for the views it is given later.
var columnInsets sync.Map

// sized knows the views a column made as wide as itself, so a view it shows again isn't made so
// twice.
var sized sync.Map

func arrangeInColumn(column objc.ID, insets float64, views []int) {
	for _, address := range views {
		view := objc.ID(uintptr(address))
		if view == 0 {
			continue
		}
		send(view, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(column, "addArrangedSubview:", view)
		asWide(column, insets, view)
	}
}

func asWide(column objc.ID, insets float64, view objc.ID) {
	if in, ok := sized.Load(view); ok && in.(objc.ID) == column {
		return
	}
	send(send(send(view, "widthAnchor"), "constraintEqualToAnchor:constant:", send(column, "widthAnchor"), -2*insets), "setActive:", true)
	sized.Store(view, column)
}

// SetColumnViewsImpl shows these views in the column, in this order: the ones it showed and no
// longer does go, the ones it shows still stay in it (a field keeps the keyboard and what is
// written in it), the others come in.
func SetColumnViewsImpl(address int, views []int) {
	onMainThread(func() {
		column := objc.ID(uintptr(address))
		insets := 0.0
		if found, ok := columnInsets.Load(column); ok {
			insets = found.(float64)
		}
		wanted := map[objc.ID]bool{}
		for _, view := range views {
			wanted[objc.ID(uintptr(view))] = true
		}
		arranged := send(column, "arrangedSubviews")
		count := objc.Send[uint](arranged, sel("count"))
		old := make([]objc.ID, 0, count)
		for index := uint(0); index < count; index++ {
			old = append(old, send(arranged, "objectAtIndex:", index))
		}
		for _, view := range old {
			send(column, "removeArrangedSubview:", view)
			if !wanted[view] {
				send(view, "removeFromSuperview")
				sized.Delete(view)
			}
		}
		for index, address := range views {
			view := objc.ID(uintptr(address))
			send(view, "setTranslatesAutoresizingMaskIntoConstraints:", false)
			send(column, "insertArrangedSubview:atIndex:", view, uint(index))
			asWide(column, insets, view)
		}
	})
}

// NewRowImpl is a horizontal stack view: the leading views at its left, the trailing ones at its
// right, centred on one line. The leading views give way first when the row is too narrow.
func NewRowImpl(leading []int, trailing []int) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(class("NSStackView"), "alloc"), "initWithFrame:", rect{})
		send(made, "setOrientation:", horizontal)
		send(made, "setAlignment:", alignCenterY)
		send(made, "setSpacing:", rowSpacing)
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		for _, address := range leading {
			view := objc.ID(uintptr(address))
			send(view, "setTranslatesAutoresizingMaskIntoConstraints:", false)
			send(view, "setContentCompressionResistancePriority:forOrientation:", priorityLow, horizontal)
			send(made, "addView:inGravity:", view, gravityLeading)
		}
		for _, address := range trailing {
			view := objc.ID(uintptr(address))
			send(view, "setTranslatesAutoresizingMaskIntoConstraints:", false)
			send(view, "setContentHuggingPriority:forOrientation:", priorityHigh, horizontal)
			send(made, "addView:inGravity:", view, gravityTrailing)
		}
	})
	return int(uintptr(made))
}

// NewScrollingColumnImpl is a column in a scroll view as high as the column, up to maxHeight.
func NewScrollingColumnImpl(maxHeight int, spacing int, views []int) int {
	made := objc.ID(0)
	onMainThread(func() {
		column := newColumn(0, float64(spacing), views)
		made = send(send(class("NSScrollView"), "alloc"), "initWithFrame:", rect{})
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(made, "setHasVerticalScroller:", true)
		send(made, "setHasHorizontalScroller:", false)
		send(made, "setAutohidesScrollers:", true)
		send(made, "setScrollerStyle:", 1) // NSScrollerStyleOverlay
		send(made, "setDrawsBackground:", false)
		send(made, "setBorderType:", 0) // NSNoBorder
		clip := send(made, "contentView")
		send(clip, "setDrawsBackground:", false)
		send(made, "setDocumentView:", column)
		activate(send(send(column, "topAnchor"), "constraintEqualToAnchor:", send(clip, "topAnchor")))
		activate(send(send(column, "leadingAnchor"), "constraintEqualToAnchor:", send(clip, "leadingAnchor")))
		activate(send(send(column, "widthAnchor"), "constraintEqualToAnchor:", send(clip, "widthAnchor")))
		activate(send(send(made, "heightAnchor"), "constraintLessThanOrEqualToConstant:", float64(maxHeight)))
		asHigh := send(send(made, "heightAnchor"), "constraintEqualToAnchor:", send(column, "heightAnchor"))
		send(asHigh, "setPriority:", priorityHigh)
		activate(asHigh)
	})
	return int(uintptr(made))
}

// NewScrollingPaneImpl is the view in a scroll view that fills what it is put in (a split view's
// inspector, say) and keeps the view at its top, as wide as itself; a view higher than the pane
// scrolls, its scroller shown only while it scrolls.
func NewScrollingPaneImpl(address int) int {
	made := objc.ID(0)
	onMainThread(func() {
		shown := objc.ID(uintptr(address))
		holder := send(send(flippedViewClass(), "alloc"), "initWithFrame:", rect{})
		send(holder, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(shown, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(holder, "addSubview:", shown)
		for _, edge := range []string{"topAnchor", "bottomAnchor", "leadingAnchor", "trailingAnchor"} {
			activate(send(send(shown, edge), "constraintEqualToAnchor:", send(holder, edge)))
		}
		made = send(send(class("NSScrollView"), "alloc"), "initWithFrame:", rect{Size: size{Width: 320, Height: 600}})
		send(made, "setAutoresizingMask:", uint(2|16)) // NSViewWidthSizable | NSViewHeightSizable
		send(made, "setHasVerticalScroller:", true)
		send(made, "setHasHorizontalScroller:", false)
		send(made, "setAutohidesScrollers:", true)
		send(made, "setScrollerStyle:", 1) // NSScrollerStyleOverlay
		send(made, "setDrawsBackground:", false)
		send(made, "setBorderType:", 0)
		clip := send(made, "contentView")
		send(clip, "setDrawsBackground:", false)
		send(made, "setDocumentView:", holder)
		activate(send(send(holder, "topAnchor"), "constraintEqualToAnchor:", send(clip, "topAnchor")))
		activate(send(send(holder, "leadingAnchor"), "constraintEqualToAnchor:", send(clip, "leadingAnchor")))
		activate(send(send(holder, "widthAnchor"), "constraintEqualToAnchor:", send(clip, "widthAnchor")))
	})
	return int(uintptr(made))
}

// flippedViewClass is NSView counting from its top, so what it holds starts there in a scroll view.
var registerFlippedView sync.Once
var flippedView objc.ID

func flippedViewClass() objc.ID {
	registerFlippedView.Do(func() {
		flippedView = registerClass("PureScriptAppKitFlippedView", "NSView",
			method{"isFlipped", func(_ objc.ID, _ objc.SEL) bool { return true }},
		)
	})
	return flippedView
}

// ScrollToEndImpl scrolls the scroll view to the end of what it shows.
func ScrollToEndImpl(address int) {
	onMainThread(func() {
		scroll := objc.ID(uintptr(address))
		send(scroll, "layoutSubtreeIfNeeded")
		document := send(scroll, "documentView")
		if document == 0 {
			return
		}
		clip := send(scroll, "contentView")
		high := objc.Send[rect](document, sel("frame")).Size.Height
		shown := objc.Send[rect](clip, sel("bounds")).Size.Height
		// Its end is at the bottom: at the most y a flipped view counts, at 0 for any other.
		y := 0.0
		if objc.Send[bool](document, sel("isFlipped")) && high > shown {
			y = high - shown
		}
		send(clip, "scrollToPoint:", point{X: 0, Y: y})
		send(scroll, "reflectScrolledClipView:", clip)
	})
}

func activate(constraint objc.ID) { send(constraint, "setActive:", true) }

// ---- the main thread --------------------------------------------------------------------------

var registerRunner sync.Once
var runner objc.ID
var pendingLock sync.Mutex
var pending = map[int]func(){}
var nextPending int

// onMainThread runs the call on the main thread and waits for it, without the global lock, so
// fibers go on meanwhile.
func onMainThread(call func()) {
	registerRunner.Do(func() {
		registerClass(runnerClass, "NSObject",
			method{"run:", func(_ objc.ID, _ objc.SEL, key objc.ID) {
				number := objc.Send[int](key, sel("integerValue"))
				pendingLock.Lock()
				work := pending[number]
				delete(pending, number)
				pendingLock.Unlock()
				if work != nil {
					work()
				}
			}},
		)
		runner = send(send(class(runnerClass), "new"), "retain")
	})
	pendingLock.Lock()
	nextPending++
	key := nextPending
	pending[key] = call
	pendingLock.Unlock()
	eventloop.Unlocked(func() {
		number := send(send(class("NSNumber"), "alloc"), "initWithInteger:", key)
		send(runner, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("run:"), number, true)
		send(number, "release")
	})
}

// ---- Objective-C ------------------------------------------------------------------------------

type point struct{ X, Y float64 }
type size struct{ Width, Height float64 }
type rect struct {
	Origin point
	Size   size
}

var appKit = func() uintptr {
	library, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	return library
}()

var selectors sync.Map

func sel(name string) objc.SEL {
	if found, ok := selectors.Load(name); ok {
		return found.(objc.SEL)
	}
	registered := objc.RegisterName(name)
	selectors.Store(name, registered)
	return registered
}

func class(name string) objc.ID {
	_ = appKit
	return objc.ID(objc.GetClass(name))
}

func send(receiver objc.ID, selector string, args ...any) objc.ID {
	return receiver.Send(sel(selector), args...)
}

type method struct {
	name string
	fn   any
}

func registerClass(name string, super string, methods ...method) objc.ID {
	definitions := make([]objc.MethodDef, len(methods))
	for index, defined := range methods {
		definitions[index] = objc.MethodDef{Cmd: sel(defined.name), Fn: defined.fn}
	}
	registered, err := objc.RegisterClass(name, objc.GetClass(super), nil, nil, definitions)
	if err != nil {
		panic(err)
	}
	return objc.ID(registered)
}
