package ffi

import (
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitSplitViewMainThread"

// SplitView is a window's NSSplitViewController: a sidebar and, beside it, what the window showed
// before.
type SplitView = *splitView

type splitView struct {
	window     objc.ID
	controller objc.ID
	monitor    objc.ID
	// The sidebar's item and view, what is told where the sidebar went, and what it was told last.
	sidebarItem  objc.ID
	sidebarView  objc.ID
	observer     objc.ID
	moved        func(bool, float64, float64)
	told         bool
	toldShown    bool
	toldWidth    float64
	slidingUntil time.Time
}

// How long AppKit's sidebar takes to slide in or out, ease-in-out, as measured on macOS 26.
const slideSeconds = 0.25

// The controllers made here, by their objects, for what AppKit calls on them.
var splits sync.Map

type point struct{ X, Y float64 }
type size struct{ Width, Height float64 }
type rect struct {
	Origin point
	Size   size
}

// Autoresizing masks.
const (
	maxXMargin    = 4
	widthSizable  = 2
	heightSizable = 16
	maxYMargin    = 32
)

// The bottom bar's height and the room between its buttons, in points.
const (
	barHeight  = 36
	buttonSize = 28
	barInset   = 12
)

// Key events and the modifier keys, as NSEvent counts them.
const (
	keyDownMask      = uint64(1) << 10
	commandKey       = uint(1) << 20
	independentFlags = uint(0xffff0000)
)

// SplitWindowImpl puts the window's content view, as it is, into the split view's content pane and
// the sidebar beside it, with the buttons in a bar along the sidebar's bottom. The window keeps
// its frame. AppKit remembers the sidebar's width and whether it is collapsed under the name; the
// first time, with nothing remembered, the sidebar starts at its initial width.
//
// Under the sidebar (macOS 26 on), the content spans the whole window and the sidebar lies over
// it in its glass; the content keeps its size while the sidebar slides, only its safe area changes.
func SplitWindowImpl(window int, sidebar int, buttons []int, autosave string, minimumWidth int, initialWidth int, maximumWidth int, underSidebar bool) SplitView {
	made := &splitView{window: objc.ID(uintptr(window))}
	onMainThread(func() {
		// Asked first: laying the split out below writes a width under the name already.
		widthRemembered := remembered(autosave)
		frame := objc.Send[rect](made.window, sel("frame"))
		content := send(made.window, "contentView")
		send(content, "retain")
		bounds := objc.Send[rect](content, sel("bounds"))
		// The content leaves the window before it goes into the split view: a view is in one
		// place at a time, and a window's content view is no subview.
		send(made.window, "setContentView:", send(send(send(class("NSView"), "alloc"), "initWithFrame:", bounds), "autorelease"))
		send(content, "setFrame:", bounds)

		contentController := send(send(class("NSViewController"), "alloc"), "init")
		send(contentController, "setView:", content)

		sidebarController := send(send(class("NSViewController"), "alloc"), "init")
		send(sidebarController, "setView:", sidebarWith(objc.ID(uintptr(sidebar)), buttons, float64(initialWidth), bounds.Size.Height))

		made.controller = send(send(splitControllerClass(), "alloc"), "init")
		splits.Store(made.controller, made)
		// The split view is named before the controller has a view or any items, so the width
		// AppKit remembered is the one it lays the sidebar out with from the start.
		send(made.controller, "setSplitView:", splitViewNamed(autosave, bounds))
		sidebarItem := send(class("NSSplitViewItem"), "sidebarWithViewController:", sidebarController)
		send(sidebarItem, "setMinimumThickness:", float64(minimumWidth))
		send(sidebarItem, "setMaximumThickness:", float64(maximumWidth))
		send(sidebarItem, "setCanCollapse:", true)
		contentItem := send(class("NSSplitViewItem"), "splitViewItemWithViewController:", contentController)
		if underSidebar && responds(contentItem, "setAutomaticallyAdjustsSafeAreaInsets:") {
			send(contentItem, "setAutomaticallyAdjustsSafeAreaInsets:", true)
		}
		made.sidebarItem = sidebarItem
		made.sidebarView = send(sidebarController, "view")
		send(made.controller, "addSplitViewItem:", sidebarItem)
		send(made.controller, "addSplitViewItem:", contentItem)
		send(send(made.controller, "view"), "setFrame:", bounds)

		send(made.window, "setContentViewController:", made.controller)
		send(made.window, "setFrame:display:", frame, true)
		if !widthRemembered {
			splitter := send(made.controller, "splitView")
			send(splitter, "layoutSubtreeIfNeeded")
			send(splitter, "setPosition:ofDividerAtIndex:", float64(initialWidth), 0)
		}
		send(made.controller, "retain")
	})
	return made
}

func splitViewNamed(autosave string, bounds rect) objc.ID {
	splitter := send(send(class("NSSplitView"), "alloc"), "initWithFrame:", bounds)
	send(splitter, "setVertical:", true)
	send(splitter, "setDividerStyle:", 2) // NSSplitViewDividerStyleThin
	send(splitter, "setIdentifier:", str(autosave))
	send(splitter, "setAutosaveName:", str(autosave))
	return splitter
}

// remembered says whether AppKit has a width for the split view under the name, from a start before.
func remembered(autosave string) bool {
	if autosave == "" {
		return false
	}
	defaults := send(class("NSUserDefaults"), "standardUserDefaults")
	return send(defaults, "objectForKey:", str("NSSplitView Subview Frames "+autosave)) != 0
}

// sidebarWith is the sidebar's view: what it shows above, the buttons in a bar below.
func sidebarWith(shown objc.ID, buttons []int, width float64, height float64) objc.ID {
	holder := send(send(class("NSView"), "alloc"), "initWithFrame:", rect{Size: size{Width: width, Height: height}})
	bar := 0.0
	if len(buttons) > 0 {
		bar = barHeight
	}
	send(shown, "removeFromSuperview")
	send(shown, "setFrame:", rect{Origin: point{Y: bar}, Size: size{Width: width, Height: height - bar}})
	send(shown, "setAutoresizingMask:", uint(widthSizable|heightSizable))
	send(holder, "addSubview:", shown)
	for index, address := range buttons {
		button := objc.ID(uintptr(address))
		send(button, "setFrame:", rect{Origin: point{X: barInset + float64(index)*(buttonSize+4), Y: (barHeight - buttonSize) / 2}, Size: size{Width: buttonSize, Height: buttonSize}})
		send(button, "setAutoresizingMask:", uint(maxXMargin|maxYMargin))
		send(holder, "addSubview:", button)
	}
	return holder
}

// ToggleSidebarImpl collapses the sidebar or brings it back, as the toolbar's sidebar button does.
func ToggleSidebarImpl(split SplitView) {
	onMainThread(func() { toggle(split) })
}

func toggle(split SplitView) {
	send(split.controller, "toggleSidebar:", objc.ID(0))
}

// WhenSidebarMovesImpl tells where the sidebar is now, at once, and from then on wherever it goes:
// shown and how wide, or collapsed, and for how many seconds it slides there (0: at once, as
// when its edge is dragged or the window grows past it).
func WhenSidebarMovesImpl(split SplitView, moved func(bool, float64, float64)) {
	onMainThread(func() {
		split.moved = moved
		split.told = false
		if split.observer == 0 {
			split.observer = send(send(splitObserverClass(), "new"), "retain")
			splits.Store(split.observer, split)
			send(send(class("NSNotificationCenter"), "defaultCenter"), "addObserver:selector:name:object:",
				split.observer, sel("resized:"), str("NSSplitViewDidResizeSubviewsNotification"), send(split.controller, "splitView"))
		}
		split.tell(0)
	})
}

// tell says where the sidebar is, unless it was said already and the sidebar doesn't slide there.
func (split SplitView) tell(seconds float64) {
	shown := !objc.Send[bool](split.sidebarItem, sel("isCollapsed"))
	width := objc.Send[rect](split.sidebarView, sel("frame")).Size.Width
	if seconds == 0 && split.told && split.toldShown == shown && (!shown || split.toldWidth == width) {
		return
	}
	split.told, split.toldShown, split.toldWidth = true, shown, width
	if split.moved != nil {
		moved := split.moved
		go eventloop.Turn(func() { moved(shown, width, seconds) })
	}
}

// splitControllerClass is NSSplitViewController, which also tells that the sidebar slides
// whenever it is toggled: by the toolbar's button, the shortcut or `toggleSidebar`. The item is
// collapsed (or not) as soon as AppKit starts sliding it.
var registerSplitController sync.Once
var splitController objc.ID

func splitControllerClass() objc.ID {
	registerSplitController.Do(func() {
		toggleSidebar := sel("toggleSidebar:")
		original := objc.Send[uintptr](class("NSSplitViewController"), sel("instanceMethodForSelector:"), toggleSidebar)
		splitController = registerClass("PureScriptAppKitSplitViewController", "NSSplitViewController",
			method{"toggleSidebar:", func(self objc.ID, cmd objc.SEL, sender objc.ID) {
				purego.SyscallN(original, uintptr(self), uintptr(cmd), uintptr(sender))
				if found, ok := splits.Load(self); ok {
					split := found.(SplitView)
					split.slidingUntil = time.Now().Add(time.Duration((slideSeconds + 0.1) * float64(time.Second)))
					split.tell(slideSeconds)
				}
			}},
		)
	})
	return splitController
}

// splitObserverClass hears the split view laid out anew: a drag of the sidebar's edge, the window
// resized, AppKit's slide (told already, so not again until it is over).
var registerSplitObserver sync.Once
var splitObserver objc.ID

func splitObserverClass() objc.ID {
	registerSplitObserver.Do(func() {
		splitObserver = registerClass("PureScriptAppKitSplitViewObserver", "NSObject",
			method{"resized:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if found, ok := splits.Load(self); ok {
					split := found.(SplitView)
					if time.Now().After(split.slidingUntil) {
						split.tell(0)
					}
				}
			}},
		)
	})
	return splitObserver
}

// ToggleSidebarOnCommandKeyImpl collapses or brings back the sidebar on ⌘ and the key, wherever
// the keyboard is in the window: in its web view too, which then doesn't hear it.
func ToggleSidebarOnCommandKeyImpl(split SplitView, key string) {
	onMainThread(func() {
		if split.monitor != 0 {
			return
		}
		handler := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
			if send(event, "window") != split.window {
				return event
			}
			flags := objc.Send[uint](event, sel("modifierFlags")) & independentFlags
			if flags&^uint(1<<16) != commandKey || goString(send(event, "charactersIgnoringModifiers")) != key {
				return event
			}
			toggle(split)
			return 0
		})
		split.monitor = send(send(class("NSEvent"), "addLocalMonitorForEventsMatchingMask:handler:", keyDownMask, handler), "retain")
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

func responds(receiver objc.ID, selector string) bool {
	return objc.Send[bool](receiver, sel("respondsToSelector:"), sel(selector))
}

func str(text string) objc.ID {
	return send(class("NSString"), "stringWithUTF8String:", text)
}

func goString(object objc.ID) string {
	if object == 0 {
		return ""
	}
	pointer := objc.Send[*byte](object, sel("UTF8String"))
	if pointer == nil {
		return ""
	}
	length := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(pointer), length)) != 0 {
		length++
	}
	return string(unsafe.Slice(pointer, length))
}

func symbolImage(name string, description string) objc.ID {
	return send(class("NSImage"), "imageWithSystemSymbolName:accessibilityDescription:", str(name), str(description))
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
