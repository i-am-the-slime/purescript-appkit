package ffi

import (
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitTextMainThread"

// NSEvent's modifier flags and key codes.
const (
	shiftKey    = uint(1 << 17)
	optionKey   = uint(1 << 19)
	commandKey  = uint(1 << 20)
	returnKey   = 36
	enterKey    = 76
	escapeKey   = 53
	semibold    = 0.3 // NSFontWeightSemibold
	italicTrait = uint(1)
	boldTrait   = uint(2)
)

// NSInlinePresentationIntent.
const (
	emphasized         = uint(1)
	stronglyEmphasized = uint(2)
	code               = uint(4)
	strikethrough      = uint(32)
)

type nsRange struct{ Location, Length uint }

// NewHeadlineImpl is a wrapping label in the semibold system font.
func NewHeadlineImpl(text string, width int) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = wrappingLabel(float64(width))
		size := objc.Send[float64](class("NSFont"), sel("systemFontSize"))
		send(made, "setFont:", send(class("NSFont"), "systemFontOfSize:weight:", size, semibold))
		send(made, "setTextColor:", send(class("NSColor"), "labelColor"))
		send(made, "setStringValue:", str(text))
	})
	return int(uintptr(made))
}

// secondaryBlocks knows which text blocks are in the secondary colour, for their next words.
var secondaryBlocks sync.Map

// NewTextBlockImpl is a wrapping, selectable label showing the words, Markdown read by AppKit.
func NewTextBlockImpl(text string, markdown bool, secondary bool, width int) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = wrappingLabel(float64(width))
		send(made, "setAllowsEditingTextAttributes:", true) // links can be clicked
		secondaryBlocks.Store(made, secondary)
		send(made, "setAttributedStringValue:", attributed(text, markdown, secondary))
	})
	return int(uintptr(made))
}

func SetProseImpl(block int, text string, markdown bool) {
	onMainThread(func() {
		view := objc.ID(uintptr(block))
		secondary := false
		if found, ok := secondaryBlocks.Load(view); ok {
			secondary = found.(bool)
		}
		send(view, "setAttributedStringValue:", attributed(text, markdown, secondary))
		send(view, "invalidateIntrinsicContentSize")
	})
}

func wrappingLabel(width float64) objc.ID {
	made := send(send(class("NSTextField"), "wrappingLabelWithString:", str("")), "retain")
	send(made, "setSelectable:", true)
	send(made, "setDrawsBackground:", false)
	send(made, "setPreferredMaxLayoutWidth:", width)
	send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
	return made
}

// attributed is the text in the system font and the label colour (or the secondary one); Markdown
// is read for its inline syntax, its line breaks kept, and its emphasis, code and struck-through
// words drawn as fonts and lines, which a label doesn't do by itself.
func attributed(text string, markdown bool, secondary bool) objc.ID {
	fontSize := objc.Send[float64](class("NSFont"), sel("systemFontSize"))
	base := send(class("NSFont"), "systemFontOfSize:", fontSize)
	colour := send(class("NSColor"), "labelColor")
	if secondary {
		colour = send(class("NSColor"), "secondaryLabelColor")
	}
	made := objc.ID(0)
	if markdown {
		made = fromMarkdown(text)
	}
	if made == 0 {
		made = send(send(class("NSMutableAttributedString"), "alloc"), "initWithString:", str(text))
	}
	length := objc.Send[uint](made, sel("length"))
	send(made, "addAttribute:value:range:", str("NSColor"), colour, nsRange{0, length})
	manager := send(class("NSFontManager"), "sharedFontManager")
	at := uint(0)
	for at < length {
		var run nsRange
		intent := send(made, "attribute:atIndex:effectiveRange:", str("NSInlinePresentationIntent"), at, unsafe.Pointer(&run))
		if run.Length == 0 {
			run = nsRange{at, length - at}
		}
		font := base
		if intent != 0 {
			bits := objc.Send[uint](intent, sel("unsignedIntegerValue"))
			if bits&code != 0 {
				font = send(class("NSFont"), "monospacedSystemFontOfSize:weight:", fontSize*0.92, 0.0)
			}
			if bits&stronglyEmphasized != 0 {
				font = send(manager, "convertFont:toHaveTrait:", font, boldTrait)
			}
			if bits&emphasized != 0 {
				font = send(manager, "convertFont:toHaveTrait:", font, italicTrait)
			}
			if bits&strikethrough != 0 {
				send(made, "addAttribute:value:range:", str("NSStrikethrough"), send(class("NSNumber"), "numberWithInteger:", 1), run)
			}
		}
		send(made, "addAttribute:value:range:", str("NSFont"), font, run)
		at = run.Location + run.Length
	}
	return send(made, "autorelease")
}

// fromMarkdown is AppKit's reading of the Markdown, inline syntax only with its whitespace kept,
// as a mutable string; none when AppKit can't read it at all.
func fromMarkdown(text string) objc.ID {
	options := send(send(class("NSAttributedStringMarkdownParsingOptions"), "alloc"), "init")
	if options == 0 {
		return 0
	}
	send(options, "setInterpretedSyntax:", 2) // NSAttributedStringMarkdownInterpretedSyntaxInlineOnlyPreservingWhitespace
	send(options, "setFailurePolicy:", 1)     // NSAttributedStringMarkdownParsingFailureReturnPartiallyParsedIfPossible
	var failure objc.ID
	parsed := send(send(class("NSAttributedString"), "alloc"), "initWithMarkdownString:options:baseURL:error:", str(text), options, objc.ID(0), unsafe.Pointer(&failure))
	send(options, "release")
	if parsed == 0 {
		return 0
	}
	mutable := send(send(class("NSMutableAttributedString"), "alloc"), "initWithAttributedString:", parsed)
	send(parsed, "release")
	return mutable
}

// NewSymbolImageImpl is an image view of the SF Symbol, tinted in the secondary label colour.
func NewSymbolImageImpl(symbol string, toolTip string) int {
	made := objc.ID(0)
	onMainThread(func() {
		image := send(class("NSImage"), "imageWithSystemSymbolName:accessibilityDescription:", str(symbol), str(toolTip))
		made = send(send(class("NSImageView"), "imageViewWithImage:", image), "retain")
		send(made, "setContentTintColor:", send(class("NSColor"), "secondaryLabelColor"))
		send(made, "setToolTip:", str(toolTip))
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
	})
	return int(uintptr(made))
}

// ---- the message field ------------------------------------------------------------------------

type messageField struct {
	scroll    objc.ID
	height    objc.ID
	least     int
	lines     int
	shown     float64
	submitted func(bool) func(string)
	escaped   func()
	resized   func()
	// An editor, not a message field: ↵ starts a new line, every change is told, and so is
	// leaving it.
	writing bool
	changed func(string)
	ended   func()
}

// messageFields finds a message field by its text view, for the text view's methods.
var messageFields sync.Map

// textInset is the room around the text inside the field, so it starts well inside the surface.
const textInset = 2.0

// NewMessageFieldImpl is a text view in a scroll view without a border or ground, its height
// following its lines up to maxLines.
func NewMessageFieldImpl(placeholder string, width int, minLines int, maxLines int, submitted func(bool) func(string), escaped func(), resized func()) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = newTextField(placeholder, "", width, &messageField{least: max(1, minLines), lines: max(1, minLines, maxLines), submitted: submitted, escaped: escaped, resized: resized})
	})
	return int(uintptr(made))
}

// NewTextEditorImpl is a text view holding the text in a bezelled scroll view, its height
// following its lines up to maxLines: ↵ starts a new line, every change is told, Esc or a click
// elsewhere leaves it, and leaving it is told.
func NewTextEditorImpl(text string, placeholder string, width int, minLines int, maxLines int, changed func(string), ended func(), resized func()) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = newTextField(placeholder, text, width, &messageField{least: max(1, minLines), lines: max(1, minLines, maxLines), resized: resized, writing: true, changed: changed, ended: ended})
		// No bezel: a quiet rounded fill, as Notes and System Settings draw their text areas.
		send(made, "setWantsLayer:", true)
		layer := send(made, "layer")
		send(layer, "setCornerRadius:", 6.0)
		send(layer, "setMasksToBounds:", true)
		fill := send(class("NSColor"), "quaternarySystemFillColor")
		send(layer, "setBackgroundColor:", send(fill, "CGColor"))
		// A hairline all round, so a filled-in field still reads as something to write in.
		send(layer, "setBorderWidth:", 1.0)
		send(layer, "setBorderColor:", send(send(class("NSColor"), "separatorColor"), "CGColor"))
	})
	return int(uintptr(made))
}

// editorInset is the room around an editor's text inside its border.
const editorInset = 4.0

func newTextField(placeholder string, written string, width int, field *messageField) objc.ID {
	made := send(send(class("NSScrollView"), "alloc"), "initWithFrame:", rect{Size: size{Width: float64(width), Height: 20}})
	send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
	send(made, "setHasVerticalScroller:", true)
	send(made, "setAutohidesScrollers:", true)
	send(made, "setScrollerStyle:", 1) // NSScrollerStyleOverlay
	send(made, "setDrawsBackground:", false)
	send(made, "setBorderType:", 0)
	send(send(made, "contentView"), "setDrawsBackground:", false)
	text := send(send(messageViewClass(), "alloc"), "initWithFrame:", rect{Size: size{Width: float64(width), Height: 20}})
	send(text, "setRichText:", false)
	send(text, "setImportsGraphics:", false)
	send(text, "setAllowsUndo:", true)
	send(text, "setDrawsBackground:", false)
	send(text, "setFont:", send(class("NSFont"), "systemFontOfSize:", objc.Send[float64](class("NSFont"), sel("systemFontSize"))))
	send(text, "setTextColor:", send(class("NSColor"), "labelColor"))
	send(text, "setTextContainerInset:", size{Width: field.inset(), Height: field.inset()})
	send(text, "setVerticallyResizable:", true)
	send(text, "setHorizontallyResizable:", false)
	send(text, "setAutoresizingMask:", uint(2)) // NSViewWidthSizable
	send(text, "setMinSize:", size{Width: 0, Height: 0})
	send(text, "setMaxSize:", size{Width: math.MaxFloat32, Height: math.MaxFloat32})
	container := send(text, "textContainer")
	send(container, "setWidthTracksTextView:", true)
	send(container, "setLineFragmentPadding:", 0.0)
	if objc.Send[bool](text, sel("respondsToSelector:"), sel("setPlaceholderString:")) {
		send(text, "setPlaceholderString:", str(placeholder))
	}
	if written != "" {
		send(text, "setString:", str(written))
	}
	send(made, "setDocumentView:", text)
	field.scroll = made
	field.shown = field.heightNeeded(text)
	field.height = send(send(made, "heightAnchor"), "constraintEqualToConstant:", field.shown)
	send(field.height, "setActive:", true)
	messageFields.Store(text, field)
	return made
}

// inset is the room around the text inside the field, above and below and, for an editor, at the
// sides too.
func (field *messageField) inset() float64 {
	if field.writing {
		return editorInset
	}
	return textInset
}

// heightNeeded is as high as the field's lines, `least` at the least and `lines` at the most.
func (field *messageField) heightNeeded(text objc.ID) float64 {
	layout := send(text, "layoutManager")
	container := send(text, "textContainer")
	send(layout, "ensureLayoutForTextContainer:", container)
	used := objc.Send[rect](layout, sel("usedRectForTextContainer:"), container).Size.Height
	line := objc.Send[float64](layout, sel("defaultLineHeightForFont:"), send(text, "font"))
	return math.Ceil(min(max(used, line*float64(field.least)), line*float64(field.lines)) + 2*field.inset())
}

// fit grows or shrinks the field to its lines, and says so when it did.
func (field *messageField) fit(text objc.ID) {
	needed := field.heightNeeded(text)
	if needed == field.shown {
		return
	}
	field.shown = needed
	send(field.height, "setConstant:", needed)
	resized := field.resized
	go eventloop.Turn(resized)
}

func (field *messageField) submit(text objc.ID, command bool) {
	typed := goString(send(text, "string"))
	submitted := field.submitted
	go eventloop.Turn(func() { submitted(command)(typed) })
}

var registerMessageView sync.Once
var messageView objc.ID

// messageViewClass is NSTextView, but ↵ and ⌘↵ send, ⇧↵ (and ⌥↵) start a new line, Esc goes to the
// field's owner, and the field follows its lines.
func messageViewClass() objc.ID {
	registerMessageView.Do(func() {
		messageView = registerClass("PureScriptAppKitMessageTextView", "NSTextView",
			method{"keyDown:", func(self objc.ID, _ objc.SEL, event objc.ID) {
				field := fieldOf(self)
				if field == nil || objc.Send[bool](self, sel("hasMarkedText")) {
					self.SendSuper(sel("keyDown:"), event)
					return
				}
				key := objc.Send[uint16](event, sel("keyCode"))
				flags := objc.Send[uint](event, sel("modifierFlags"))
				if field.writing {
					if key == escapeKey {
						send(send(self, "window"), "makeFirstResponder:", objc.ID(0))
					} else {
						self.SendSuper(sel("keyDown:"), event)
					}
					return
				}
				switch {
				case (key == returnKey || key == enterKey) && flags&(shiftKey|optionKey) != 0:
					send(self, "insertNewlineIgnoringFieldEditor:", self)
				case key == returnKey || key == enterKey:
					field.submit(self, flags&commandKey != 0)
				case key == escapeKey:
					go eventloop.Turn(field.escaped)
				default:
					self.SendSuper(sel("keyDown:"), event)
				}
			}},
			// ⌘↵ may come as a key equivalent before it comes as a key.
			method{"performKeyEquivalent:", func(self objc.ID, _ objc.SEL, event objc.ID) bool {
				field := fieldOf(self)
				key := objc.Send[uint16](event, sel("keyCode"))
				flags := objc.Send[uint](event, sel("modifierFlags"))
				focused := send(send(self, "window"), "firstResponder") == self
				if field != nil && !field.writing && focused && (key == returnKey || key == enterKey) && flags&commandKey != 0 && !objc.Send[bool](self, sel("hasMarkedText")) {
					field.submit(self, true)
					return true
				}
				return objc.SendSuper[bool](self, sel("performKeyEquivalent:"), event)
			}},
			method{"didChangeText", func(self objc.ID, _ objc.SEL) {
				self.SendSuper(sel("didChangeText"))
				if field := fieldOf(self); field != nil {
					field.fit(self)
					if field.changed != nil {
						typed := goString(send(self, "string"))
						changed := field.changed
						go eventloop.Turn(func() { changed(typed) })
					}
				}
			}},
			method{"resignFirstResponder", func(self objc.ID, _ objc.SEL) bool {
				resigned := objc.SendSuper[bool](self, sel("resignFirstResponder"))
				if field := fieldOf(self); resigned && field != nil && field.ended != nil {
					go eventloop.Turn(field.ended)
				}
				return resigned
			}},
		)
	})
	return messageView
}

func fieldOf(text objc.ID) *messageField {
	if found, ok := messageFields.Load(text); ok {
		return found.(*messageField)
	}
	return nil
}

// textOf is the text view of a message field, given its scroll view (or the text view itself).
func textOf(view objc.ID) objc.ID {
	if objc.Send[bool](view, sel("isKindOfClass:"), class("NSScrollView")) {
		return send(view, "documentView")
	}
	return view
}

func MessageTextImpl(view int) string {
	typed := ""
	onMainThread(func() {
		typed = goString(send(textOf(objc.ID(uintptr(view))), "string"))
	})
	return typed
}

func SetMessageTextImpl(view int, text string) {
	onMainThread(func() {
		shown := textOf(objc.ID(uintptr(view)))
		send(shown, "setString:", str(text))
		if field := fieldOf(shown); field != nil {
			field.fit(shown)
		}
	})
}

// GiveKeyboardImpl makes the view (a message field's text) the first responder of its window.
func GiveKeyboardImpl(view int) {
	onMainThread(func() {
		target := textOf(objc.ID(uintptr(view)))
		if window := send(target, "window"); window != 0 {
			send(window, "makeFirstResponder:", target)
		}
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
