package ffi

import (
	"sync"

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
	whenClosed func()
	// owner is the Objective-C object that is the popover's delegate.
	owner objc.ID
}

type point struct{ X, Y float64 }
type size struct{ Width, Height float64 }
type rect struct {
	Origin point
	Size   size
}

// NSPopoverBehaviorTransient: closes on Esc and on a click anywhere else.
const behaviorTransient = 1

// NSRectEdge.
const (
	edgeMinY = 1
	edgeMaxY = 3
)

// NewPopoverImpl puts the view into a view controller's view, which takes the popover's size, and
// the controller into a popover that closes on its own.
func NewPopoverImpl(content int, whenClosed func()) Popover {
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
		send(made.native, "setBehavior:", behaviorTransient)
		send(made.native, "setAnimates:", true)
		made.owner = send(send(popoverOwnerClass(), "new"), "retain")
		popovers.Store(made.owner, made)
		send(made.native, "setDelegate:", made.owner)
	})
	return made
}

// ShowPopoverImpl sizes the popover and shows it at the rectangle; the view in it gets the
// keyboard, as a popover's field does in macOS's own.
func ShowPopoverImpl(shown Popover, anchor int, x int, y int, width int, height int, contentWidth int, contentHeight int, below bool) {
	onMainThread(func() {
		view := objc.ID(uintptr(anchor))
		shown.anchor = view
		send(shown.native, "setContentSize:", size{Width: float64(contentWidth), Height: float64(contentHeight)})
		at := inView(view, x, y, width, height)
		send(shown.native, "showRelativeToRect:ofView:preferredEdge:", at, view, edgeOf(view, below))
		window := send(shown.content, "window")
		if window != 0 {
			send(window, "makeKeyWindow")
			send(window, "makeFirstResponder:", shown.content)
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
				go eventloop.Turn(closed.whenClosed)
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
