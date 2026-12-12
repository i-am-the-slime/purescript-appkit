package ffi

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitSoundMainThread"

// Sound is an NSSound this program owns; once Go lets go of it, it is released on the main
// thread, which stops it if it still plays.
type Sound = *sound

type sound struct{ id objc.ID }

func SoundOfImpl[R any](unreadable R, readable func(Sound) R, data []byte) R {
	_ = appKit
	if len(data) == 0 {
		return unreadable
	}
	made := objc.ID(0)
	onMainThread(func() {
		bytes := send(class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&data[0]), uint(len(data)))
		made = send(send(class("NSSound"), "alloc"), "initWithData:", bytes)
	})
	runtime.KeepAlive(data)
	if made == 0 {
		return unreadable
	}
	owned := &sound{id: made}
	runtime.AddCleanup(owned, func(id objc.ID) {
		send(id, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("release"), objc.ID(0), false)
	}, made)
	return readable(owned)
}

func PlaySoundImpl(playing Sound) {
	onMainThread(func() {
		send(playing.id, "stop")
		send(playing.id, "play")
	})
	runtime.KeepAlive(playing)
}

func StopSoundImpl(playing Sound) {
	onMainThread(func() { send(playing.id, "stop") })
	runtime.KeepAlive(playing)
}

func SoundIsPlayingImpl(playing Sound) bool {
	answer := false
	onMainThread(func() { answer = objc.Send[bool](playing.id, sel("isPlaying")) })
	runtime.KeepAlive(playing)
	return answer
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
