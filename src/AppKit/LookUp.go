package ffi

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitLookUpMainThread"

type point struct{ X, Y float64 }

type rect struct {
	Origin point
	Size   struct{ Width, Height float64 }
}

var showDefinition = func() func(objc.ID, objc.SEL, objc.ID, point) {
	library, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	var call func(objc.ID, objc.SEL, objc.ID, point)
	purego.RegisterLibFunc(&call, library, "objc_msgSend")
	return call
}()

// ShowDefinitionImpl shows Look Up's panel for the text, its baseline starting at x, y in the
// window's web view, counted from its top left as a page counts. Without a web view, in the
// window's content view.
func ShowDefinitionImpl(window int, text string, x float64, y float64) {
	_ = appKit
	onMainThread(func() {
		content := send(objc.ID(uintptr(window)), "contentView")
		if content == 0 {
			return
		}
		view := webViewIn(content)
		if view == 0 {
			view = content
		}
		at := point{X: x, Y: y}
		if !objc.Send[bool](view, sel("isFlipped")) {
			bounds := objc.Send[rect](view, sel("bounds"))
			at.Y = bounds.Size.Height - y
		}
		attributed := send(send(class("NSAttributedString"), "alloc"), "initWithString:", str(text))
		showDefinition(view, sel("showDefinitionForAttributedString:atPoint:"), attributed, at)
		send(attributed, "release")
	})
}

// webViewIn is the first WKWebView in the view or below it.
func webViewIn(view objc.ID) objc.ID {
	webView := class("WKWebView")
	if webView != 0 && objc.Send[bool](view, sel("isKindOfClass:"), webView) {
		return view
	}
	subviews := send(view, "subviews")
	count := objc.Send[uint](subviews, sel("count"))
	for index := uint(0); index < count; index++ {
		if found := webViewIn(send(subviews, "objectAtIndex:", index)); found != 0 {
			return found
		}
	}
	return 0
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
