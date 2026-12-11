package ffi

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitButtonMainThread"

// buttons finds what a button's click does by the button's target.
var buttons sync.Map

var registerTarget sync.Once
var targetClass objc.ID

// NewSymbolButtonImpl is a borderless button showing only the SF Symbol, as the buttons along the
// bottom of Notes' sidebar are; a click runs on a goroutine of its own holding the global lock.
func NewSymbolButtonImpl(symbol string, label string, toolTip string, clicked func()) int {
	made := objc.ID(0)
	onMainThread(func() {
		target := send(send(buttonTargetClass(), "new"), "retain")
		buttons.Store(target, clicked)
		made = send(class("NSButton"), "buttonWithImage:target:action:", symbolImage(symbol, label), target, sel("clicked:"))
		send(made, "setBordered:", false)
		send(made, "setImagePosition:", uint(1)) // NSImageOnly
		send(made, "setToolTip:", str(toolTip))
		send(made, "setContentTintColor:", send(class("NSColor"), "secondaryLabelColor"))
		send(made, "retain")
	})
	return int(uintptr(made))
}

// NewDisclosureButtonImpl is a borderless button with the title after a chevron, right while
// folded and down while unfolded, all in the secondary label colour and the small system font.
func NewDisclosureButtonImpl(title string, unfolded bool, clicked func()) int {
	made := objc.ID(0)
	onMainThread(func() {
		target := send(send(buttonTargetClass(), "new"), "retain")
		buttons.Store(target, clicked)
		chevron := "chevron.right"
		if unfolded {
			chevron = "chevron.down"
		}
		made = send(class("NSButton"), "buttonWithTitle:image:target:action:", str(title), symbolImage(chevron, ""), target, sel("clicked:"))
		send(made, "setBordered:", false)
		send(made, "setImagePosition:", uint(7)) // NSImageLeading
		send(made, "setAlignment:", 0)           // NSTextAlignmentLeft, also when it is made wider
		send(made, "setImageScaling:", uint(0))  // NSImageScaleProportionallyDown
		small := objc.Send[float64](class("NSFont"), sel("smallSystemFontSize"))
		send(made, "setFont:", send(class("NSFont"), "systemFontOfSize:", small))
		send(made, "setContentTintColor:", send(class("NSColor"), "secondaryLabelColor"))
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(made, "retain")
	})
	return int(uintptr(made))
}

// NewLinkButtonImpl is a borderless button of words in the link colour, left-aligned, its tool tip
// saying where it leads, as a link in an inspector is.
func NewLinkButtonImpl(title string, toolTip string, clicked func()) int {
	made := objc.ID(0)
	onMainThread(func() {
		target := send(send(buttonTargetClass(), "new"), "retain")
		buttons.Store(target, clicked)
		made = send(class("NSButton"), "buttonWithTitle:target:action:", str(title), target, sel("clicked:"))
		send(made, "setBordered:", false)
		send(made, "setAlignment:", 0) // NSTextAlignmentLeft, also when it is made wider
		send(made, "setContentTintColor:", send(class("NSColor"), "linkColor"))
		send(made, "setToolTip:", str(toolTip))
		send(send(made, "cell"), "setLineBreakMode:", 4) // NSLineBreakByTruncatingTail
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(made, "retain")
	})
	return int(uintptr(made))
}

func buttonTargetClass() objc.ID {
	registerTarget.Do(func() {
		targetClass = registerClass("PureScriptAppKitButtonTarget", "NSObject",
			method{"clicked:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if found, ok := buttons.Load(self); ok {
					clicked := found.(func())
					go eventloop.Turn(clicked)
				}
			}},
		)
	})
	return targetClass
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
