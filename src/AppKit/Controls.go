package ffi

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

// widest is how wide a pop-up menu or a field is at least, so a form's controls line up.
const widest = 240.0

// NewPopUpButtonImpl is a pop-up menu of the titles, the one at chosen showing (none for -1).
// The items go in one by one, so two with the same title stay two.
func NewPopUpButtonImpl(titles []string, toolTips []string, chosen int, whenChosen func(int)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(class("NSPopUpButton"), "alloc"), "initWithFrame:pullsDown:", rect{}, false)
		menu := send(made, "menu")
		for index, title := range titles {
			item := send(menu, "addItemWithTitle:action:keyEquivalent:", str(title), objc.SEL(0), str(""))
			if index < len(toolTips) && toolTips[index] != "" {
				send(item, "setToolTip:", str(toolTips[index]))
			}
		}
		send(made, "selectItemAtIndex:", chosen)
		atLeastWide(made)
		whenActed(made, func(sender objc.ID) {
			index := objc.Send[int](sender, sel("indexOfSelectedItem"))
			if index >= 0 {
				go eventloop.Turn(func() { whenChosen(index) })
			}
		})
	})
	return int(uintptr(made))
}

// NewSegmentedControlImpl is the labels side by side, one of them selected (none for -1).
func NewSegmentedControlImpl(labels []string, toolTips []string, chosen int, whenChosen func(int)) int {
	made := objc.ID(0)
	onMainThread(func() {
		names := make([]objc.ID, len(labels))
		for index, label := range labels {
			names[index] = str(label)
		}
		made = send(class("NSSegmentedControl"), "segmentedControlWithLabels:trackingMode:target:action:",
			array(names...), uint(0), controlTarget(), sel("acted:")) // NSSegmentSwitchTrackingSelectOne
		// Kept until it is in a view: the main thread's autorelease pool may drain before that.
		send(made, "retain")
		for index := range labels {
			if index < len(toolTips) && toolTips[index] != "" {
				send(made, "setToolTip:forSegment:", str(toolTips[index]), index)
			}
		}
		send(made, "setSelectedSegment:", chosen)
		whenActed(made, func(sender objc.ID) {
			index := objc.Send[int](sender, sel("selectedSegment"))
			if index >= 0 {
				go eventloop.Turn(func() { whenChosen(index) })
			}
		})
	})
	return int(uintptr(made))
}

// NewTextFieldImpl is a field holding the text; ↵ or leaving it calls back with what is typed.
func NewTextFieldImpl(text string, placeholder string, whenEntered func(string)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(class("NSTextField"), "textFieldWithString:", str(text)), "retain")
		send(made, "setPlaceholderString:", str(placeholder))
		send(send(made, "cell"), "setSendsActionOnEndEditing:", true)
		send(send(made, "cell"), "setScrollable:", true)
		atLeastWide(made)
		whenActed(made, func(sender objc.ID) {
			typed := goString(send(sender, "stringValue"))
			go eventloop.Turn(func() { whenEntered(typed) })
		})
	})
	return int(uintptr(made))
}

// NewLabelImpl is words Mark can select but not change; secondary ones are small, in the
// secondary label colour, and wrap.
func NewLabelImpl(text string, secondary bool) int {
	made := objc.ID(0)
	onMainThread(func() {
		if secondary {
			made = send(send(class("NSTextField"), "wrappingLabelWithString:", str(text)), "retain")
			size := objc.Send[float64](class("NSFont"), sel("smallSystemFontSize"))
			send(made, "setFont:", send(class("NSFont"), "systemFontOfSize:", size))
			send(made, "setTextColor:", send(class("NSColor"), "secondaryLabelColor"))
			send(made, "setPreferredMaxLayoutWidth:", widest+80)
		} else {
			made = send(send(class("NSTextField"), "labelWithString:", str(text)), "retain")
		}
		send(made, "setSelectable:", true)
	})
	return int(uintptr(made))
}

// rowKind is how a form's row is told: a control with a label, a view alone, or space.
const (
	labelledRow   = 0
	unlabelledRow = 1
	rowGap        = 2
)

// gapHeight is the space between two groups of a form's rows.
const gapHeight = 14.0

// NewFormGridImpl is the rows as an NSGridView: labels right-aligned on the left, controls
// left-aligned on the right, every row on its first baseline. A gap is space above the next row.
func NewFormGridImpl(kinds []int, labels []string, views []int) int {
	made := objc.ID(0)
	onMainThread(func() {
		rows := []objc.ID{}
		gapBefore := []bool{}
		gap := false
		for index, kind := range kinds {
			switch kind {
			case rowGap:
				gap = true
				continue
			case labelledRow:
				rows = append(rows, array(send(class("NSTextField"), "labelWithString:", str(labels[index])), objc.ID(uintptr(views[index]))))
			default:
				rows = append(rows, array(send(class("NSGridCell"), "emptyContentView"), objc.ID(uintptr(views[index]))))
			}
			gapBefore = append(gapBefore, gap)
			gap = false
		}
		made = send(send(class("NSGridView"), "gridViewWithViews:", array(rows...)), "retain")
		send(made, "setRowSpacing:", 8.0)
		send(made, "setColumnSpacing:", 8.0)
		send(made, "setRowAlignment:", 2) // NSGridRowAlignmentFirstBaseline
		if len(rows) > 0 {
			send(send(made, "columnAtIndex:", 0), "setXPlacement:", 3) // NSGridCellPlacementTrailing
			send(send(made, "columnAtIndex:", 1), "setXPlacement:", 2) // NSGridCellPlacementLeading
		}
		for index, spaced := range gapBefore {
			if spaced {
				send(send(made, "rowAtIndex:", index), "setTopPadding:", gapHeight)
			}
		}
	})
	return int(uintptr(made))
}

func atLeastWide(view objc.ID) {
	send(send(send(view, "widthAnchor"), "constraintGreaterThanOrEqualToConstant:", widest), "setActive:", true)
}

// ---- the controls' target ---------------------------------------------------------------------

// actions finds what a control's action does by the control.
var actions sync.Map

var registerTarget sync.Once
var target objc.ID

func whenActed(control objc.ID, acted func(objc.ID)) {
	actions.Store(control, acted)
	send(control, "setTarget:", controlTarget())
	send(control, "setAction:", sel("acted:"))
}

// controlTarget is the one target of every control: it finds what the sender's action does.
func controlTarget() objc.ID {
	registerTarget.Do(func() {
		registerClass("PureScriptAppKitControlTarget", "NSObject",
			method{"acted:", func(_ objc.ID, _ objc.SEL, sender objc.ID) {
				if found, ok := actions.Load(sender); ok {
					found.(func(objc.ID))(sender)
				}
			}},
		)
		target = send(send(class("PureScriptAppKitControlTarget"), "new"), "retain")
	})
	return target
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
		registerClass("PureScriptAppKitControlsMainThread", "NSObject",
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
		runner = send(send(class("PureScriptAppKitControlsMainThread"), "new"), "retain")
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

func array(objects ...objc.ID) objc.ID {
	made := send(class("NSMutableArray"), "arrayWithCapacity:", uint(len(objects)))
	for _, object := range objects {
		send(made, "addObject:", object)
	}
	return made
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
