package ffi

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

// Toolbar is a window's NSToolbar, built on the main thread once it is attached.
type Toolbar = *toolbar

type toolbar struct {
	window  objc.ID
	clicked func(string, int)
	// order is the items' identifiers from left to right, the flexible space's AppKit's own.
	order []string
	// build makes the items, on the main thread, by identifier.
	build []func() (string, objc.ID)
	items map[string]objc.ID
	// controls are the segmented controls of the items that show their segments' words, by id.
	controls map[string]objc.ID
	// owner is the Objective-C object that is the toolbar's delegate and its items' target.
	owner objc.ID
	// panes are the items of a settings window's toolbar, one of them selected; native is the
	// NSToolbar, once attached.
	panes  []string
	native objc.ID
}

// selectionMode is NSToolbarItemGroupSelectionMode.
const (
	selectOne = 0
	selectAny = 1
)

func NewToolbarImpl(window int, clicked func(string, int)) Toolbar {
	return &toolbar{window: objc.ID(uintptr(window)), clicked: clicked, items: map[string]objc.ID{}, controls: map[string]objc.ID{}}
}

// AddToggleImpl adds a group of one button that is selected or not: a glass button that shows
// whether it is on.
func AddToggleImpl(bar Toolbar, id string, symbol string, label string, toolTip string) {
	bar.order = append(bar.order, id)
	bar.build = append(bar.build, func() (string, objc.ID) {
		group := send(class("NSToolbarItemGroup"), "groupWithItemIdentifier:images:selectionMode:labels:target:action:",
			str(id), array(symbolImage(symbol, label)), selectAny, array(str(label)), bar.owner, sel("chose:"))
		send(group, "setLabel:", str(label))
		send(group, "setToolTip:", str(toolTip))
		return id, retain(group)
	})
}

func AddSegmentsImpl(bar Toolbar, id string, label string, symbols []string, labels []string) {
	bar.order = append(bar.order, id)
	bar.build = append(bar.build, func() (string, objc.ID) {
		images := make([]objc.ID, len(symbols))
		names := make([]objc.ID, len(symbols))
		for index, symbol := range symbols {
			images[index] = symbolImage(symbol, labels[index])
			names[index] = str(labels[index])
		}
		group := send(class("NSToolbarItemGroup"), "groupWithItemIdentifier:images:selectionMode:labels:target:action:",
			str(id), array(images...), selectOne, array(names...), bar.owner, sel("chose:"))
		send(group, "setLabel:", str(label))
		send(group, "setSelectedIndex:", 0)
		// Each segment's tool tip is its label.
		subitems := send(group, "subitems")
		for index := range symbols {
			send(send(subitems, "objectAtIndex:", uint(index)), "setToolTip:", str(labels[index]))
		}
		return id, retain(group)
	})
}

// AddLabelledSegmentsImpl adds an item whose view is an NSSegmentedControl, each segment its
// symbol and its words, one of them selected. The control is known by its identifier, the item's.
func AddLabelledSegmentsImpl(bar Toolbar, id string, label string, symbols []string, labels []string) {
	bar.order = append(bar.order, id)
	bar.build = append(bar.build, func() (string, objc.ID) {
		names := make([]objc.ID, len(labels))
		for index, words := range labels {
			names[index] = str(words)
		}
		control := send(class("NSSegmentedControl"), "segmentedControlWithLabels:trackingMode:target:action:",
			array(names...), 0, bar.owner, sel("choseSegment:")) // NSSegmentSwitchTrackingSelectOne
		send(control, "setIdentifier:", str(id))
		for index, symbol := range symbols {
			send(control, "setImage:forSegment:", symbolImage(symbol, labels[index]), index)
			send(control, "setToolTip:forSegment:", str(labels[index]), index)
		}
		send(control, "setSelectedSegment:", 0)
		item := send(send(class("NSToolbarItem"), "alloc"), "initWithItemIdentifier:", str(id))
		send(item, "setView:", retain(control))
		send(item, "setLabel:", str(label))
		bar.controls[id] = control
		return id, item
	})
}

// AddSystemItemImpl adds one of AppKit's own items, which AppKit makes itself, by the name of the
// constant that is its identifier: NSToolbarFlexibleSpaceItemIdentifier, say.
func AddSystemItemImpl(bar Toolbar, constant string) {
	bar.order = append(bar.order, systemPrefix+constant)
}

const systemPrefix = "system:"

// AddPaneImpl adds a pane of a settings window's toolbar: its symbol over its label, selectable.
func AddPaneImpl(bar Toolbar, id string, symbol string, label string) {
	bar.order = append(bar.order, id)
	bar.panes = append(bar.panes, id)
	bar.build = append(bar.build, func() (string, objc.ID) {
		item := send(send(class("NSToolbarItem"), "alloc"), "initWithItemIdentifier:", str(id))
		send(item, "setImage:", symbolImage(symbol, label))
		send(item, "setLabel:", str(label))
		send(item, "setToolTip:", str(label))
		send(item, "setTarget:", bar.owner)
		send(item, "setAction:", sel("chosePane:"))
		return id, item
	})
}

// AttachImpl builds the toolbar and puts it on the window: unified with the title bar, symbols
// only, not customisable. The title bar keeps its separator hidden and its title away.
func AttachImpl(bar Toolbar) {
	onMainThread(func() {
		native := bar.built(2) // NSToolbarDisplayModeIconOnly
		send(bar.window, "setToolbar:", native)
		send(bar.window, "setToolbarStyle:", 3) // NSWindowToolbarStyleUnified
		send(bar.window, "setTitleVisibility:", 1) // NSWindowTitleHidden
		if responds(bar.window, "setTitlebarSeparatorStyle:") {
			send(bar.window, "setTitlebarSeparatorStyle:", 1) // NSTitlebarSeparatorStyleNone
		}
	})
}

// AttachPanesImpl builds a settings window's toolbar and puts it on the window as macOS's own
// settings have it: the panes' symbols over their labels in the middle, the chosen one selected,
// the window's title above them.
func AttachPanesImpl(bar Toolbar, selected string) {
	onMainThread(func() {
		native := bar.built(1) // NSToolbarDisplayModeIconAndLabel
		send(native, "setSelectedItemIdentifier:", str(selected))
		send(bar.window, "setToolbar:", native)
		send(bar.window, "setToolbarStyle:", 2) // NSWindowToolbarStylePreference
	})
}

// built makes the items and the NSToolbar, its owner their target and its delegate.
func (bar *toolbar) built(displayMode uint) objc.ID {
	bar.owner = retain(send(toolbarOwnerClass(), "new"))
	owners.Store(bar.owner, bar)
	for _, build := range bar.build {
		id, item := build()
		bar.items[id] = item
	}
	bar.native = send(send(class("NSToolbar"), "alloc"), "initWithIdentifier:", str("purescript-appkit.toolbar"))
	send(bar.native, "setDelegate:", bar.owner)
	send(bar.native, "setDisplayMode:", displayMode)
	send(bar.native, "setAllowsUserCustomization:", false)
	return bar.native
}

// SelectPaneImpl shows that pane of a settings window's toolbar selected.
func SelectPaneImpl(bar Toolbar, id string) {
	onMainThread(func() {
		if bar.native != 0 {
			send(bar.native, "setSelectedItemIdentifier:", str(id))
		}
	})
}

func SetToggledImpl(bar Toolbar, id string, on bool) {
	onMainThread(func() {
		if item, found := bar.items[id]; found {
			send(item, "setSelected:atIndex:", on, 0)
		}
	})
}

func SetSelectedSegmentImpl(bar Toolbar, id string, index int) {
	onMainThread(func() {
		if control, found := bar.controls[id]; found {
			send(control, "setSelectedSegment:", index)
		} else if item, found := bar.items[id]; found {
			send(item, "setSelectedIndex:", index)
		}
	})
}

func SetSegmentToolTipImpl(bar Toolbar, id string, index int, toolTip string) {
	onMainThread(func() {
		if control, found := bar.controls[id]; found {
			if index >= 0 && index < objc.Send[int](control, sel("segmentCount")) {
				send(control, "setToolTip:forSegment:", str(toolTip), index)
			}
		} else if item, found := bar.items[id]; found {
			subitems := send(item, "subitems")
			if index >= 0 && index < objc.Send[int](subitems, sel("count")) {
				send(send(subitems, "objectAtIndex:", uint(index)), "setToolTip:", str(toolTip))
			}
		}
	})
}

// SetPresentImpl hides the item where NSToolbarItem can be hidden (macOS 15), else disables it.
func SetPresentImpl(bar Toolbar, id string, present bool) {
	onMainThread(func() {
		item, found := bar.items[id]
		if !found {
			return
		}
		if responds(item, "setHidden:") {
			send(item, "setHidden:", !present)
		} else {
			send(item, "setEnabled:", present)
		}
	})
}

// ---- the toolbar's delegate and its items' target -------------------------------------------

// owners finds a toolbar by its owner, for the owner's methods.
var owners sync.Map

func ownerOf(self objc.ID) (Toolbar, bool) {
	found, ok := owners.Load(self)
	if !ok {
		return nil, false
	}
	return found.(Toolbar), true
}

var registerOwner sync.Once
var ownerClass objc.ID

// toolbarOwnerClass answers NSToolbar for the items, and hears their clicks: the item's id, and
// the segment chosen (for a toggle, 1 when it is now on, else 0). What a click does runs on a
// goroutine of its own holding the global lock, so the main thread never waits for PureScript.
func toolbarOwnerClass() objc.ID {
	registerOwner.Do(func() {
		identifiers := func(self objc.ID, _ objc.SEL, _ objc.ID) objc.ID {
			bar, ok := ownerOf(self)
			if !ok {
				return array()
			}
			ids := make([]objc.ID, len(bar.order))
			for index, id := range bar.order {
				if constant, isSystem := strings.CutPrefix(id, systemPrefix); isSystem {
					ids[index] = appKitString(constant)
				} else {
					ids[index] = str(id)
				}
			}
			return array(ids...)
		}
		ownerClass = registerClass("PureScriptAppKitToolbarOwner", "NSObject",
			method{"toolbarDefaultItemIdentifiers:", identifiers},
			method{"toolbarAllowedItemIdentifiers:", identifiers},
			method{"toolbarSelectableItemIdentifiers:", func(self objc.ID, _ objc.SEL, _ objc.ID) objc.ID {
				bar, ok := ownerOf(self)
				if !ok {
					return array()
				}
				ids := make([]objc.ID, len(bar.panes))
				for index, id := range bar.panes {
					ids[index] = str(id)
				}
				return array(ids...)
			}},
			method{"chosePane:", func(self objc.ID, _ objc.SEL, sender objc.ID) {
				bar, ok := ownerOf(self)
				if !ok {
					return
				}
				id := goString(send(sender, "itemIdentifier"))
				go eventloop.Turn(func() { bar.clicked(id, 0) })
			}},
			method{"toolbar:itemForItemIdentifier:willBeInsertedIntoToolbar:", func(self objc.ID, _ objc.SEL, _ objc.ID, identifier objc.ID, _ bool) objc.ID {
				bar, ok := ownerOf(self)
				if !ok {
					return 0
				}
				return bar.items[goString(identifier)]
			}},
			method{"choseSegment:", func(self objc.ID, _ objc.SEL, sender objc.ID) {
				bar, ok := ownerOf(self)
				if !ok {
					return
				}
				id := goString(send(sender, "identifier"))
				index := objc.Send[int](sender, sel("selectedSegment"))
				go eventloop.Turn(func() { bar.clicked(id, index) })
			}},
			method{"chose:", func(self objc.ID, _ objc.SEL, sender objc.ID) {
				bar, ok := ownerOf(self)
				if !ok {
					return
				}
				id := goString(send(sender, "itemIdentifier"))
				index := objc.Send[int](sender, sel("selectedIndex"))
				go eventloop.Turn(func() { bar.clicked(id, index) })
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
// fibers go on meanwhile and a click waiting for the lock can't hold up the main thread. On the
// main thread it runs right away.
func onMainThread(call func()) {
	registerRunner.Do(func() {
		registerClass("PureScriptAppKitMainThread", "NSObject",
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
		runner = retain(send(class("PureScriptAppKitMainThread"), "new"))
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

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func send(receiver objc.ID, selector string, args ...any) objc.ID {
	return receiver.Send(sel(selector), args...)
}

func responds(receiver objc.ID, selector string) bool {
	return objc.Send[bool](receiver, sel("respondsToSelector:"), sel(selector))
}

func retain(object objc.ID) objc.ID { return send(object, "retain") }

func str(text string) objc.ID {
	return send(class("NSString"), "stringWithUTF8String:", text)
}

// appKitString reads one of AppKit's NSString constants.
func appKitString(name string) objc.ID {
	address, err := purego.Dlsym(appKit, name)
	if err != nil {
		panic(err)
	}
	return *(*objc.ID)(unsafe.Pointer(address))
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

func array(objects ...objc.ID) objc.ID {
	result := send(class("NSMutableArray"), "array")
	for _, object := range objects {
		send(result, "addObject:", object)
	}
	return result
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
