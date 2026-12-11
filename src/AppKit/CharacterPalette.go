package ffi

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitCharacterPaletteMainThread"

// ShowCharacterPaletteImpl opens the Mac's Emoji & Symbols palette, as Edit › Emoji & Symbols
// does: what is chosen in it goes to the field that has the focus.
func ShowCharacterPaletteImpl() {
	_ = appKit
	onMainThread(func() {
		application := send(class("NSApplication"), "sharedApplication")
		send(application, "orderFrontCharacterPalette:", objc.ID(0))
	})
}

// characterFields finds what a character field tells, by the field.
var characterFields sync.Map

// NewCharacterFieldImpl is a small field for one character, an emoji, say, showing it centred, or
// the placeholder when there is none. A click opens Emoji & Symbols for it, with what it shows
// selected, so what is chosen there takes its place; each change is told with what the field
// holds then, and what it holds is selected again for the next one.
func NewCharacterFieldImpl(character string, placeholder string, toolTip string, changed func(string)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(send(characterFieldClass(), "alloc"), "initWithFrame:", rect{Size: size{Width: characterWidth, Height: characterWidth}}), "retain")
		send(made, "setStringValue:", str(character))
		send(made, "setPlaceholderString:", str(placeholder))
		send(made, "setToolTip:", str(toolTip))
		send(made, "setBezeled:", false)
		send(made, "setBordered:", false)
		send(made, "setDrawsBackground:", false)
		send(made, "setAlignment:", 1) // NSTextAlignmentCenter
		send(made, "setFont:", send(class("NSFont"), "systemFontOfSize:", 15.0))
		send(send(made, "cell"), "setScrollable:", true)
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(send(send(made, "widthAnchor"), "constraintEqualToConstant:", characterWidth), "setActive:", true)
		characterFields.Store(made, changed)
	})
	return int(uintptr(made))
}

// characterWidth is how wide a character field is, in points: room for one emoji.
const characterWidth = 26.0

var registerCharacterField sync.Once
var characterField objc.ID

func characterFieldClass() objc.ID {
	registerCharacterField.Do(func() {
		characterField = registerClass("PureScriptAppKitCharacterField", "NSTextField",
			method{"mouseDown:", func(self objc.ID, _ objc.SEL, event objc.ID) {
				self.SendSuper(sel("mouseDown:"), event)
				if editor := send(self, "currentEditor"); editor != 0 {
					send(editor, "selectAll:", objc.ID(0))
				}
				send(send(class("NSApplication"), "sharedApplication"), "orderFrontCharacterPalette:", objc.ID(0))
			}},
			method{"textDidChange:", func(self objc.ID, _ objc.SEL, notification objc.ID) {
				self.SendSuper(sel("textDidChange:"), notification)
				editor := send(notification, "object")
				typed := goString(send(editor, "string"))
				if found, ok := characterFields.Load(self); ok {
					changed := found.(func(string))
					go eventloop.Turn(func() { changed(typed) })
				}
				send(editor, "selectAll:", objc.ID(0))
			}},
		)
	})
	return characterField
}

// SetCharacterImpl is what the character field shows from now on: the character, or the
// placeholder for none.
func SetCharacterImpl(field int, character string) {
	onMainThread(func() {
		shown := objc.ID(uintptr(field))
		send(shown, "setStringValue:", str(character))
		if editor := send(shown, "currentEditor"); editor != 0 {
			send(editor, "selectAll:", objc.ID(0))
		}
	})
}

type point struct{ X, Y float64 }
type size struct{ Width, Height float64 }
type rect struct {
	Origin point
	Size   size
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
