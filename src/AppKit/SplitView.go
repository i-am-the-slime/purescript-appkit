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

// SplitView is a window's NSSplitViewController: a sidebar, beside it what the window showed
// before, and maybe an inspector on the right.
type SplitView = *splitView

type splitView struct {
	window     objc.ID
	controller objc.ID
	monitor    objc.ID
	observer   objc.ID
	sidebar    *pane
	// None for a window without an inspector.
	inspector *pane
	// What ⌘ and a key do, by the key.
	keys map[string]func()
}

// pane is a sidebar or an inspector: its item and view, what is told where it went, and what it
// was told last.
type pane struct {
	item         objc.ID
	view         objc.ID
	moved        func(bool, float64, float64)
	told         bool
	toldShown    bool
	toldWidth    float64
	slidingUntil time.Time
}

// How long AppKit's sidebar and inspector take to slide in or out, ease-in-out, as measured on
// macOS 26.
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
	// The room above and below the field over the bar.
	fieldSpacing = 6
)

// Key events and the modifier keys, as NSEvent counts them.
const (
	keyDownMask      = uint64(1) << 10
	commandKey       = uint(1) << 20
	independentFlags = uint(0xffff0000)
)

// SplitWindowImpl puts the window's content view, as it is, into the split view's content pane and
// the sidebar beside it, with the buttons in a bar along the sidebar's bottom and the field (0 for
// none) across the sidebar right above them, and the inspector
// (0 for none) on the right. The window keeps its frame. AppKit remembers the sidebar's and the
// inspector's widths and whether they are collapsed under the name; the first time, with nothing
// remembered, the sidebar starts at its initial width and the inspector collapsed, at its own.
//
// Under the sidebar (macOS 26 on), the content spans the whole window and the sidebar and the
// inspector lie over it in their glass; the content keeps its size while they slide, only its
// safe area changes.
func SplitWindowImpl(window int, sidebar int, field int, buttons []int, autosave string, minimumWidth int, initialWidth int, maximumWidth int, underSidebar bool, inspector int, inspectorMinimum int, inspectorInitial int, inspectorMaximum int) SplitView {
	made := &splitView{window: objc.ID(uintptr(window)), keys: map[string]func(){}}
	onMainThread(func() {
		// Asked first: laying the split out below writes widths under the name already.
		panesRemembered := remembered(autosave)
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
		send(sidebarController, "setView:", sidebarWith(objc.ID(uintptr(sidebar)), objc.ID(uintptr(field)), buttons, float64(initialWidth), bounds.Size.Height))

		made.controller = send(send(splitControllerClass(), "alloc"), "init")
		splits.Store(made.controller, made)
		// The split view is named before the controller has a view or any items, so the widths
		// AppKit remembered are the ones it lays the panes out with from the start.
		send(made.controller, "setSplitView:", splitViewNamed(autosave, bounds))
		sidebarItem := send(class("NSSplitViewItem"), "sidebarWithViewController:", sidebarController)
		send(sidebarItem, "setMinimumThickness:", float64(minimumWidth))
		send(sidebarItem, "setMaximumThickness:", float64(maximumWidth))
		send(sidebarItem, "setCanCollapse:", true)
		contentItem := send(class("NSSplitViewItem"), "splitViewItemWithViewController:", contentController)
		if underSidebar && responds(contentItem, "setAutomaticallyAdjustsSafeAreaInsets:") {
			send(contentItem, "setAutomaticallyAdjustsSafeAreaInsets:", true)
		}
		made.sidebar = &pane{item: sidebarItem, view: send(sidebarController, "view")}
		send(made.controller, "addSplitViewItem:", sidebarItem)
		send(made.controller, "addSplitViewItem:", contentItem)
		if inspector != 0 {
			made.inspector = inspectorPane(objc.ID(uintptr(inspector)), inspectorMinimum, inspectorInitial, inspectorMaximum, bounds.Size.Height)
			// Remembered from a start without the inspector, AppKit knows only two widths.
			if panesRemembered < 3 {
				send(made.inspector.item, "setCollapsed:", true)
			}
			send(made.controller, "addSplitViewItem:", made.inspector.item)
		}
		send(send(made.controller, "view"), "setFrame:", bounds)

		send(made.window, "setContentViewController:", made.controller)
		send(made.window, "setFrame:display:", frame, true)
		if panesRemembered == 0 {
			splitter := send(made.controller, "splitView")
			send(splitter, "layoutSubtreeIfNeeded")
			send(splitter, "setPosition:ofDividerAtIndex:", float64(initialWidth), 0)
		}
		send(made.controller, "retain")
	})
	return made
}

// inspectorPane is the inspector's item, AppKit's own on macOS 14 and later: its view, as wide as
// it starts, and between its minimum and maximum when dragged.
func inspectorPane(view objc.ID, minimum int, initial int, maximum int, height float64) *pane {
	controller := send(send(class("NSViewController"), "alloc"), "init")
	send(view, "setFrame:", rect{Size: size{Width: float64(initial), Height: height}})
	send(controller, "setView:", view)
	item := objc.ID(0)
	if objc.Send[bool](class("NSSplitViewItem"), sel("respondsToSelector:"), sel("inspectorWithViewController:")) {
		item = send(class("NSSplitViewItem"), "inspectorWithViewController:", controller)
	} else {
		item = send(class("NSSplitViewItem"), "splitViewItemWithViewController:", controller)
	}
	send(item, "setMinimumThickness:", float64(minimum))
	send(item, "setMaximumThickness:", float64(maximum))
	send(item, "setCanCollapse:", true)
	return &pane{item: item, view: view}
}

func splitViewNamed(autosave string, bounds rect) objc.ID {
	splitter := send(send(class("NSSplitView"), "alloc"), "initWithFrame:", bounds)
	send(splitter, "setVertical:", true)
	send(splitter, "setDividerStyle:", 2) // NSSplitViewDividerStyleThin
	send(splitter, "setIdentifier:", str(autosave))
	send(splitter, "setAutosaveName:", str(autosave))
	return splitter
}

// remembered is how many panes AppKit has widths for under the name, from a start before: none
// the first time.
func remembered(autosave string) int {
	if autosave == "" {
		return 0
	}
	defaults := send(class("NSUserDefaults"), "standardUserDefaults")
	frames := send(defaults, "objectForKey:", str("NSSplitView Subview Frames "+autosave))
	if frames == 0 || !objc.Send[bool](frames, sel("isKindOfClass:"), class("NSArray")) {
		return 0
	}
	return int(objc.Send[uint](frames, sel("count")))
}

// sidebarWith is the sidebar's view: what it shows above, the field across it below that (none for
// 0), as high as it wants to be and as wide as the sidebar within the bar's insets, and the buttons
// in a bar at the bottom.
func sidebarWith(shown objc.ID, field objc.ID, buttons []int, width float64, height float64) objc.ID {
	holder := send(send(class("NSView"), "alloc"), "initWithFrame:", rect{Size: size{Width: width, Height: height}})
	bar := 0.0
	if len(buttons) > 0 {
		bar = barHeight
	}
	below := bar
	if field != 0 {
		fieldHeight := objc.Send[size](field, sel("fittingSize")).Height
		if fieldHeight <= 0 {
			fieldHeight = 22
		}
		send(field, "removeFromSuperview")
		send(field, "setFrame:", rect{Origin: point{X: barInset, Y: bar + fieldSpacing}, Size: size{Width: width - 2*barInset, Height: fieldHeight}})
		send(field, "setAutoresizingMask:", uint(widthSizable|maxYMargin))
		send(holder, "addSubview:", field)
		below = bar + fieldHeight + 2*fieldSpacing
	}
	send(shown, "removeFromSuperview")
	send(shown, "setFrame:", rect{Origin: point{Y: below}, Size: size{Width: width, Height: height - below}})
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
	onMainThread(func() { send(split.controller, "toggleSidebar:", objc.ID(0)) })
}

// ToggleInspectorImpl collapses the inspector or brings it back, as the toolbar's inspector button
// does; a window without one does nothing.
func ToggleInspectorImpl(split SplitView) {
	onMainThread(func() { toggleInspector(split) })
}

func toggleInspector(split SplitView) {
	if split.inspector != nil {
		send(split.controller, "toggleInspector:", objc.ID(0))
	}
}

// WhenSidebarMovesImpl tells where the sidebar is now, at once, and from then on wherever it goes:
// shown and how wide, or collapsed, and for how many seconds it slides there (0: at once, as
// when its edge is dragged or the window grows past it).
func WhenSidebarMovesImpl(split SplitView, moved func(bool, float64, float64)) {
	onMainThread(func() { split.whenMoves(split.sidebar, moved) })
}

// WhenInspectorMovesImpl tells where the inspector is, as WhenSidebarMovesImpl the sidebar; a
// window without one tells nothing.
func WhenInspectorMovesImpl(split SplitView, moved func(bool, float64, float64)) {
	onMainThread(func() {
		if split.inspector != nil {
			split.whenMoves(split.inspector, moved)
		}
	})
}

func (split SplitView) whenMoves(moving *pane, moved func(bool, float64, float64)) {
	moving.moved = moved
	moving.told = false
	if split.observer == 0 {
		split.observer = send(send(splitObserverClass(), "new"), "retain")
		splits.Store(split.observer, split)
		send(send(class("NSNotificationCenter"), "defaultCenter"), "addObserver:selector:name:object:",
			split.observer, sel("resized:"), str("NSSplitViewDidResizeSubviewsNotification"), send(split.controller, "splitView"))
	}
	moving.tell(0)
}

// tell says where the pane is, unless it was said already and the pane doesn't slide there.
func (moving *pane) tell(seconds float64) {
	shown := !objc.Send[bool](moving.item, sel("isCollapsed"))
	width := objc.Send[rect](moving.view, sel("frame")).Size.Width
	if seconds == 0 && moving.told && moving.toldShown == shown && (!shown || moving.toldWidth == width) {
		return
	}
	moving.told, moving.toldShown, moving.toldWidth = true, shown, width
	if moving.moved != nil {
		moved := moving.moved
		go eventloop.Turn(func() { moved(shown, width, seconds) })
	}
}

// slides says the pane slides now, for as long as AppKit slides it.
func (moving *pane) slides() {
	moving.slidingUntil = time.Now().Add(time.Duration((slideSeconds + 0.1) * float64(time.Second)))
	moving.tell(slideSeconds)
}

// splitControllerClass is NSSplitViewController, which also tells that the sidebar or the
// inspector slides whenever it is toggled: by the toolbar's button, the shortcut or
// `toggleSidebar` and `toggleInspector`. The item is collapsed (or not) as soon as AppKit starts
// sliding it.
var registerSplitController sync.Once
var splitController objc.ID

func splitControllerClass() objc.ID {
	registerSplitController.Do(func() {
		toggleSidebar := sel("toggleSidebar:")
		originalSidebar := objc.Send[uintptr](class("NSSplitViewController"), sel("instanceMethodForSelector:"), toggleSidebar)
		toggleInspector := sel("toggleInspector:")
		originalInspector := objc.Send[uintptr](class("NSSplitViewController"), sel("instanceMethodForSelector:"), toggleInspector)
		splitController = registerClass("PureScriptAppKitSplitViewController", "NSSplitViewController",
			method{"toggleSidebar:", func(self objc.ID, cmd objc.SEL, sender objc.ID) {
				purego.SyscallN(originalSidebar, uintptr(self), uintptr(cmd), uintptr(sender))
				if found, ok := splits.Load(self); ok {
					found.(SplitView).sidebar.slides()
				}
			}},
			method{"toggleInspector:", func(self objc.ID, cmd objc.SEL, sender objc.ID) {
				if originalInspector != 0 {
					purego.SyscallN(originalInspector, uintptr(self), uintptr(cmd), uintptr(sender))
				}
				if found, ok := splits.Load(self); ok {
					if inspector := found.(SplitView).inspector; inspector != nil {
						inspector.slides()
					}
				}
			}},
		)
	})
	return splitController
}

// splitObserverClass hears the split view laid out anew: a drag of a pane's edge, the window
// resized, AppKit's slide (told already, so not again until it is over).
var registerSplitObserver sync.Once
var splitObserver objc.ID

func splitObserverClass() objc.ID {
	registerSplitObserver.Do(func() {
		splitObserver = registerClass("PureScriptAppKitSplitViewObserver", "NSObject",
			method{"resized:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if found, ok := splits.Load(self); ok {
					split := found.(SplitView)
					for _, moving := range []*pane{split.sidebar, split.inspector} {
						if moving != nil && time.Now().After(moving.slidingUntil) {
							moving.tell(0)
						}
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
		split.onCommandKey(key, func() { send(split.controller, "toggleSidebar:", objc.ID(0)) })
	})
}

// ToggleInspectorOnCommandKeyImpl collapses or brings back the inspector on ⌘ and the key, as
// ToggleSidebarOnCommandKeyImpl the sidebar.
func ToggleInspectorOnCommandKeyImpl(split SplitView, key string) {
	onMainThread(func() {
		split.onCommandKey(key, func() { toggleInspector(split) })
	})
}

// OnCommandKeyImpl does what is asked on ⌘ and the key from now on, wherever the keyboard is in
// the window, as ToggleSidebarOnCommandKeyImpl toggles the sidebar.
func OnCommandKeyImpl(split SplitView, key string, action func()) {
	onMainThread(func() {
		split.onCommandKey(key, func() { go eventloop.Turn(action) })
	})
}

// onCommandKey does what ⌘ and the key do from now on, in place of what they did; the window's
// one monitor of keys hears them.
func (split SplitView) onCommandKey(key string, action func()) {
	split.keys[key] = action
	if split.monitor != 0 {
		return
	}
	handler := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		if send(event, "window") != split.window {
			return event
		}
		flags := objc.Send[uint](event, sel("modifierFlags")) & independentFlags
		if flags&^uint(1<<16) != commandKey {
			return event
		}
		action, ok := split.keys[goString(send(event, "charactersIgnoringModifiers"))]
		if !ok {
			return event
		}
		action()
		return 0
	})
	split.monitor = send(send(class("NSEvent"), "addLocalMonitorForEventsMatchingMask:handler:", keyDownMask, handler), "retain")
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
