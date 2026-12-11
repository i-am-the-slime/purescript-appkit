package ffi

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitWindowMainThread"

func KeepOutOfWindowsMenuImpl(window int) {
	_ = appKit
	onMainThread(func() {
		send(objc.ID(uintptr(window)), "setExcludedFromWindowsMenu:", true)
	})
}

// RememberFrameImpl puts the window where its frame was kept under the name, if it was, and has
// AppKit keep it there from now on.
func RememberFrameImpl(window int, name string) {
	onMainThread(func() {
		native := objc.ID(uintptr(window))
		objc.Send[bool](native, sel("setFrameUsingName:"), str(name))
		objc.Send[bool](native, sel("setFrameAutosaveName:"), str(name))
	})
}

func UseWindowBackgroundImpl(window int) {
	onMainThread(func() {
		native := objc.ID(uintptr(window))
		send(native, "setBackgroundColor:", send(class("NSColor"), "windowBackgroundColor"))
		send(native, "setOpaque:", true)
	})
}

// margin is the room around a window's content, as macOS's settings windows have it.
const margin = 20.0

// NewFixedWindowImpl is a hidden window that only closes: titled, with a close button, not
// resizable; Esc closes it as ⌘W does, and closing only hides it.
func NewFixedWindowImpl(width int) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(fixedWindowClass(), "alloc"), "initWithContentRect:styleMask:backing:defer:",
			rect{Size: size{Width: float64(width), Height: 200}},
			uint(1|2), // NSWindowStyleMaskTitled | NSWindowStyleMaskClosable
			uint(2),   // NSBackingStoreBuffered
			false)
		send(made, "setReleasedWhenClosed:", false)
		send(made, "center")
	})
	return int(uintptr(made))
}

var registerFixedWindow sync.Once
var fixedWindow objc.ID

// fixedWindowClass is NSWindow, but Esc closes it.
func fixedWindowClass() objc.ID {
	registerFixedWindow.Do(func() {
		fixedWindow = registerClass("PureScriptAppKitFixedWindow", "NSWindow",
			method{"cancelOperation:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				send(self, "performClose:", self)
			}},
		)
	})
	return fixedWindow
}

func SetTitleImpl(window int, title string) {
	onMainThread(func() {
		send(objc.ID(uintptr(window)), "setTitle:", str(title))
	})
}

// ShowContentImpl puts the view at the top in the middle of a new content view and fits the
// window's height to it, keeping the top edge; animated when the window is visible.
func ShowContentImpl(window int, view int) {
	onMainThread(func() {
		native := objc.ID(uintptr(window))
		shown := objc.ID(uintptr(view))
		width := objc.Send[rect](native, sel("contentLayoutRect")).Size.Width
		send(shown, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		needs := objc.Send[size](shown, sel("fittingSize"))
		height := needs.Height + 2*margin
		content := send(send(class("NSView"), "alloc"), "initWithFrame:", rect{Size: size{Width: width, Height: height}})
		send(content, "addSubview:", shown)
		send(send(send(shown, "topAnchor"), "constraintEqualToAnchor:constant:", send(content, "topAnchor"), margin), "setActive:", true)
		send(send(send(shown, "centerXAnchor"), "constraintEqualToAnchor:", send(content, "centerXAnchor")), "setActive:", true)
		before := objc.Send[rect](native, sel("frame"))
		// The title bar and toolbar are above the content layout rectangle, not in the content rect.
		chrome := before.Size.Height - objc.Send[rect](native, sel("contentLayoutRect")).Size.Height
		fitted := rect{Size: size{Width: before.Size.Width, Height: height + chrome}}
		fitted.Origin = point{X: before.Origin.X, Y: before.Origin.Y + before.Size.Height - fitted.Size.Height}
		visible := objc.Send[bool](native, sel("isVisible"))
		send(native, "setContentView:", content)
		send(native, "setFrame:display:animate:", fitted, true, visible)
	})
}

// BringToFrontImpl shows the window in front, the key one, and activates the app.
func BringToFrontImpl(window int) {
	onMainThread(func() {
		send(send(class("NSApplication"), "sharedApplication"), "activateIgnoringOtherApps:", true)
		send(objc.ID(uintptr(window)), "makeKeyAndOrderFront:", objc.ID(0))
	})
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

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func send(receiver objc.ID, selector string, args ...any) objc.ID {
	return receiver.Send(sel(selector), args...)
}

func str(text string) objc.ID {
	return send(class("NSString"), "stringWithUTF8String:", text)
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
