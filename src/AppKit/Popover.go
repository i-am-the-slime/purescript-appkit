package ffi

import (
	"log"
	"math"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

// Popover is an NSPopover with a view controller around the view it shows.
type Popover = *popover

type popover struct {
	native  objc.ID
	content objc.ID
	// anchor is the view the popover points into while it is shown; it gets the keyboard back
	// once the popover closed.
	anchor     objc.ID
	whenClosed func(bool)
	// shownAt is when it was last shown; AppKit asking to close it right after that is ignored.
	shownAt time.Time
	// asked is set while closePopover closes it, so a close is told apart from Esc or a click elsewhere.
	asked bool
	// owner is the Objective-C object that is the popover's delegate.
	owner objc.ID
	// fitted is set for a popover as high as its content, laid out by Auto Layout at width; its
	// holder is the view controller's view, the content pinned to its edges.
	fitted bool
	width  float64
	holder objc.ID
	// focus is the view that gets the keyboard once the popover shows: its content, unless given.
	focus objc.ID
}

type point struct{ X, Y float64 }
type size struct{ Width, Height float64 }
type rect struct {
	Origin point
	Size   size
}

// NSPopoverBehaviorSemitransient: closes on Esc and on a click elsewhere in the window it points
// into (or in its other views). Transient would also close it whenever another window becomes key,
// which a web view moved in from another window can cause right as it shows.
const behaviorSemitransient = 2

// settling is how long after it shows the popover ignores AppKit asking to close it: the click that
// opened it, or the keyboard moving into it, are not a click elsewhere.
const settling = 400 * time.Millisecond

// NSRectEdge.
const (
	edgeMinY = 1
	edgeMaxY = 3
)

// NewPopoverImpl puts the view into a view controller's view, which takes the popover's size, and
// the controller into a popover that closes on its own.
func NewPopoverImpl(content int, whenClosed func(bool)) Popover {
	made := &popover{content: objc.ID(uintptr(content)), whenClosed: whenClosed}
	onMainThread(func() {
		send(made.content, "retain")
		frame := objc.Send[rect](made.content, sel("frame"))
		holder := send(send(class("NSView"), "alloc"), "initWithFrame:", frame)
		send(made.content, "removeFromSuperview")
		send(made.content, "setFrame:", rect{Size: frame.Size})
		send(made.content, "setAutoresizingMask:", uint(18)) // NSViewWidthSizable | NSViewHeightSizable
		send(holder, "addSubview:", made.content)
		controller := send(send(class("NSViewController"), "alloc"), "init")
		send(controller, "setView:", holder)
		made.native = send(send(class("NSPopover"), "alloc"), "init")
		send(made.native, "setContentViewController:", controller)
		send(made.native, "setBehavior:", behaviorSemitransient)
		send(made.native, "setAnimates:", true)
		made.owner = send(send(popoverOwnerClass(), "new"), "retain")
		popovers.Store(made.owner, made)
		send(made.native, "setDelegate:", made.owner)
	})
	return made
}

// NewFittedPopoverImpl puts the view, laid out by Auto Layout, into a view controller's view at
// the width, pinned to its edges, and the controller into a popover that closes on its own.
func NewFittedPopoverImpl(content int, focus int, width int, whenClosed func(bool)) Popover {
	made := &popover{content: objc.ID(uintptr(content)), focus: objc.ID(uintptr(focus)), whenClosed: whenClosed, fitted: true, width: float64(width)}
	onMainThread(func() {
		send(made.content, "retain")
		made.holder = send(send(class("NSView"), "alloc"), "initWithFrame:", rect{Size: size{Width: made.width, Height: 100}})
		send(made.content, "removeFromSuperview")
		send(made.content, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(made.holder, "addSubview:", made.content)
		for _, edge := range []string{"topAnchor", "bottomAnchor", "leadingAnchor", "trailingAnchor"} {
			send(send(send(made.content, edge), "constraintEqualToAnchor:", send(made.holder, edge)), "setActive:", true)
		}
		send(send(send(made.content, "widthAnchor"), "constraintEqualToConstant:", made.width), "setActive:", true)
		controller := send(send(class("NSViewController"), "alloc"), "init")
		send(controller, "setView:", made.holder)
		made.native = send(send(class("NSPopover"), "alloc"), "init")
		send(made.native, "setContentViewController:", controller)
		send(made.native, "setBehavior:", behaviorSemitransient)
		send(made.native, "setAnimates:", true)
		made.owner = send(send(popoverOwnerClass(), "new"), "retain")
		popovers.Store(made.owner, made)
		send(made.native, "setDelegate:", made.owner)
	})
	return made
}

// fittingSize is how big a fitted popover's content needs it to be: its width, and as high as the
// content is laid out at that width.
func (shown *popover) fittingSize() size {
	send(shown.holder, "layoutSubtreeIfNeeded")
	needs := objc.Send[size](shown.holder, sel("fittingSize"))
	return size{Width: shown.width, Height: math.Ceil(needs.Height)}
}

// ShowFittedPopoverImpl shows a fitted popover as high as its content.
func ShowFittedPopoverImpl(shown Popover, anchor int, x int, y int, width int, height int, below bool) {
	needs := size{}
	onMainThread(func() {
		needs = shown.fittingSize()
	})
	ShowPopoverImpl(shown, anchor, x, y, width, height, int(needs.Width), int(needs.Height), below)
}

// RefitPopoverImpl fits a fitted popover to its content again, animated while it is shown.
func RefitPopoverImpl(shown Popover) {
	onMainThread(func() {
		if shown.fitted {
			send(shown.native, "setContentSize:", shown.fittingSize())
		}
	})
}

// ShowPopoverImpl sizes the popover and shows it at the rectangle; the view in it gets the
// keyboard, as a popover's field does in macOS's own.
func ShowPopoverImpl(shown Popover, anchor int, x int, y int, width int, height int, contentWidth int, contentHeight int, below bool) {
	onMainThread(func() {
		view := objc.ID(uintptr(anchor))
		shown.anchor = view
		send(shown.native, "setContentSize:", size{Width: float64(contentWidth), Height: float64(contentHeight)})
		at := inView(view, x, y, width, height)
		shown.shownAt = time.Now()
		send(shown.native, "showRelativeToRect:ofView:preferredEdge:", at, view, edgeOf(view, below))
	})
	// The keyboard moves in on the next turn of the main thread, once the popover's window is up.
	laterOnMainThread(func() {
		if !objc.Send[bool](shown.native, sel("isShown")) {
			return
		}
		focus := shown.content
		if shown.focus != 0 {
			focus = shown.focus
		}
		// A scroll view's keys go to what it scrolls (a message field's text).
		if objc.Send[bool](focus, sel("isKindOfClass:"), class("NSScrollView")) {
			focus = send(focus, "documentView")
		}
		if window := send(focus, "window"); window != 0 {
			send(window, "makeKeyWindow")
			send(window, "makeFirstResponder:", focus)
		}
	})
}

func MovePopoverImpl(shown Popover, x int, y int, width int, height int) {
	onMainThread(func() {
		if shown.anchor == 0 || !objc.Send[bool](shown.native, sel("isShown")) {
			return
		}
		send(shown.native, "setPositioningRect:", inView(shown.anchor, x, y, width, height))
	})
}

func ResizePopoverImpl(shown Popover, width int, height int) {
	onMainThread(func() {
		send(shown.native, "setContentSize:", size{Width: float64(width), Height: float64(height)})
	})
}

func ClosePopoverImpl(shown Popover) {
	onMainThread(func() {
		if objc.Send[bool](shown.native, sel("isShown")) {
			shown.asked = true
			send(shown.native, "performClose:", objc.ID(0))
		}
	})
}

// WebViewInImpl looks through the window's views, depth first, for a WKWebView.
func WebViewInImpl(window int) int {
	found := objc.ID(0)
	onMainThread(func() {
		webView := class("WKWebView")
		if webView == 0 {
			return
		}
		var search func(view objc.ID) objc.ID
		search = func(view objc.ID) objc.ID {
			if objc.Send[bool](view, sel("isKindOfClass:"), webView) {
				return view
			}
			subviews := send(view, "subviews")
			count := objc.Send[uint](subviews, sel("count"))
			for index := uint(0); index < count; index++ {
				if inside := search(send(subviews, "objectAtIndex:", index)); inside != 0 {
					return inside
				}
			}
			return 0
		}
		if content := send(objc.ID(uintptr(window)), "contentView"); content != 0 {
			found = search(content)
		}
	})
	return int(uintptr(found))
}

// inView is the rectangle, given from the view's top left, as the view counts: from its bottom
// left unless it is flipped.
func inView(view objc.ID, x int, y int, width int, height int) rect {
	top := float64(y)
	if !objc.Send[bool](view, sel("isFlipped")) {
		bounds := objc.Send[rect](view, sel("bounds"))
		top = bounds.Size.Height - float64(y) - float64(height)
	}
	return rect{Origin: point{X: float64(x), Y: top}, Size: size{Width: float64(width), Height: float64(height)}}
}

// edgeOf is the edge below or above the rectangle, as the view counts.
func edgeOf(view objc.ID, below bool) uint {
	flipped := objc.Send[bool](view, sel("isFlipped"))
	if below == flipped {
		return edgeMaxY
	}
	return edgeMinY
}

// ---- the popover's delegate ------------------------------------------------------------------

// popovers finds a popover by its owner, for the owner's methods.
var popovers sync.Map

var registerOwner sync.Once
var ownerClass objc.ID

// popoverOwnerClass hears the popover close, however it closed: the anchor's window gets the
// keyboard back, and what closing does runs on a goroutine of its own holding the global lock, so
// the main thread never waits for PureScript.
func popoverOwnerClass() objc.ID {
	registerOwner.Do(func() {
		ownerClass = registerClass("PureScriptAppKitPopoverOwner", "NSObject",
			method{"popoverShouldClose:", func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
				found, ok := popovers.Load(self)
				if !ok {
					return true
				}
				closing := found.(Popover)
				if closing.asked {
					return true
				}
				if since := time.Since(closing.shownAt); since < settling {
					log.Printf("AppKit.Popover: AppKit asked to close the popover %v after it showed; it stays", since.Round(time.Millisecond))
					return false
				}
				return true
			}},
			method{"popoverDidClose:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				found, ok := popovers.Load(self)
				if !ok {
					return
				}
				closed := found.(Popover)
				if closed.anchor != 0 {
					if window := send(closed.anchor, "window"); window != 0 {
						send(window, "makeKeyWindow")
						send(window, "makeFirstResponder:", closed.anchor)
					}
				}
				asked := closed.asked
				closed.asked = false
				go eventloop.Turn(func() { closed.whenClosed(asked) })
			}},
		)
	})
	return ownerClass
}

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
		registerClass("PureScriptAppKitPopoverMainThread", "NSObject",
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
		runner = send(send(class("PureScriptAppKitPopoverMainThread"), "new"), "retain")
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

// laterOnMainThread runs the call on the main thread on a later turn of its run loop, without
// waiting for it.
func laterOnMainThread(call func()) {
	onMainThread(func() {}) // the runner is there
	pendingLock.Lock()
	nextPending++
	key := nextPending
	pending[key] = call
	pendingLock.Unlock()
	eventloop.Unlocked(func() {
		number := send(send(class("NSNumber"), "alloc"), "initWithInteger:", key)
		send(runner, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("run:"), number, false)
		send(number, "release")
	})
}

// ---- Objective-C ------------------------------------------------------------------------------

// appKit is loaded for NSPopover and NSViewController.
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
