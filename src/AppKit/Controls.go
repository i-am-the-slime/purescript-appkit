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

// NewFontPopUpButtonImpl is a pop-up menu of the titles like NewPopUpButtonImpl, each shown in
// the family beside it at the menu's size: in the system font for "", a family that isn't there,
// or one of symbols (Webdings, Zapf Dingbats …), whose letters would show no words.
func NewFontPopUpButtonImpl(titles []string, families []string, chosen int, whenChosen func(int)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(class("NSPopUpButton"), "alloc"), "initWithFrame:pullsDown:", rect{}, false)
		menu := send(made, "menu")
		size := objc.Send[float64](send(made, "font"), sel("pointSize"))
		fonts := send(class("NSFontManager"), "sharedFontManager")
		for index, title := range titles {
			item := send(menu, "addItemWithTitle:action:keyEquivalent:", str(title), objc.SEL(0), str(""))
			if index >= len(families) || families[index] == "" {
				continue
			}
			font := send(fonts, "fontWithFamily:traits:weight:size:", str(families[index]), uint(0), 5, size)
			if font == 0 || ofSymbols(font) {
				continue
			}
			attributes := send(class("NSDictionary"), "dictionaryWithObject:forKey:", font, str("NSFont"))
			shown := send(send(send(class("NSAttributedString"), "alloc"), "initWithString:attributes:", str(title), attributes), "autorelease")
			send(item, "setAttributedTitle:", shown)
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

// ofSymbols is whether the font's family class is symbols (NSFontDescriptorClassSymbolic).
func ofSymbols(font objc.ID) bool {
	traits := objc.Send[uint32](send(font, "fontDescriptor"), sel("symbolicTraits"))
	return traits&0xF0000000 == 12<<28
}

// InstalledFontFamiliesImpl is every font family installed on the Mac, as NSFontManager lists them.
func InstalledFontFamiliesImpl() []string {
	families := []string{}
	onMainThread(func() {
		listed := send(send(class("NSFontManager"), "sharedFontManager"), "availableFontFamilies")
		count := objc.Send[uint](listed, sel("count"))
		for index := uint(0); index < count; index++ {
			families = append(families, goString(send(listed, "objectAtIndex:", index)))
		}
	})
	return families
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

// NewSendingFieldImpl is a field for one line to send, in a rounded bezel: only ↵ calls back with what
// is typed; leaving the field keeps it there unsent.
func NewSendingFieldImpl(placeholder string, whenSent func(string)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(class("NSTextField"), "textFieldWithString:", str("")), "retain")
		send(made, "setPlaceholderString:", str(placeholder))
		send(made, "setBezelStyle:", 1) // NSTextFieldRoundedBezel
		send(send(made, "cell"), "setSendsActionOnEndEditing:", false)
		send(send(made, "cell"), "setScrollable:", true)
		whenActed(made, func(sender objc.ID) {
			typed := goString(send(sender, "stringValue"))
			go eventloop.Turn(func() { whenSent(typed) })
		})
	})
	return int(uintptr(made))
}

// SetFieldTextImpl writes the text into a field (a text, title or sending field), unannounced.
func SetFieldTextImpl(view int, text string) {
	onMainThread(func() {
		send(objc.ID(uintptr(view)), "setStringValue:", str(text))
	})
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

// NewSwitchImpl is an NSSwitch, on or off; flipping it calls back with whether it is on now.
func NewSwitchImpl(on bool, toolTip string, whenFlipped func(bool)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(send(class("NSSwitch"), "alloc"), "initWithFrame:", rect{}), "retain")
		send(made, "setControlSize:", 1) // NSControlSizeSmall
		send(made, "setState:", stateOf(on))
		if toolTip != "" {
			send(made, "setToolTip:", str(toolTip))
		}
		whenActed(made, func(sender objc.ID) {
			now := objc.Send[int](sender, sel("state")) == 1
			go eventloop.Turn(func() { whenFlipped(now) })
		})
	})
	return int(uintptr(made))
}

func stateOf(on bool) int {
	if on {
		return 1 // NSControlStateValueOn
	}
	return 0
}

// NewTitleFieldImpl is a field without a border or ground, in the semibold system font, as a
// title is renamed in place; ↵ or leaving it calls back with what is typed. It is as narrow as
// its row lets it be.
func NewTitleFieldImpl(text string, placeholder string, whenEntered func(string)) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(class("NSTextField"), "textFieldWithString:", str(text)), "retain")
		send(made, "setPlaceholderString:", str(placeholder))
		send(made, "setBezeled:", false)
		send(made, "setBordered:", false)
		send(made, "setDrawsBackground:", false)
		send(made, "setFocusRingType:", 1) // NSFocusRingTypeNone: the caret says where it is
		fontSize := objc.Send[float64](class("NSFont"), sel("systemFontSize"))
		send(made, "setFont:", send(class("NSFont"), "systemFontOfSize:weight:", fontSize, 0.3)) // semibold
		send(send(made, "cell"), "setSendsActionOnEndEditing:", true)
		send(send(made, "cell"), "setScrollable:", true)
		send(send(made, "cell"), "setLineBreakMode:", 4) // NSLineBreakByTruncatingTail
		whenActed(made, func(sender objc.ID) {
			typed := goString(send(sender, "stringValue"))
			go eventloop.Turn(func() { whenEntered(typed) })
		})
	})
	return int(uintptr(made))
}

// SetEnabledImpl lets the control be used, or greys it out.
func SetEnabledImpl(view int, enabled bool) {
	onMainThread(func() {
		send(objc.ID(uintptr(view)), "setEnabled:", enabled)
	})
}

// SetToolTipImpl is what the pointer resting on the view shows from now on.
func SetToolTipImpl(view int, toolTip string) {
	onMainThread(func() {
		send(objc.ID(uintptr(view)), "setToolTip:", str(toolTip))
	})
}

// ---- the ring ---------------------------------------------------------------------------------

// ringSize is the ring's diameter, its line's width, and how long it takes to fill or empty
// calmly, in seconds.
const (
	ringSize      = 14.0
	ringLine      = 2.0
	ringSettling  = 1.2
	ringAnimation = "fill"
)

type ring struct{ track, fill objc.ID }

// rings finds a ring's layers by its view.
var rings sync.Map

// NewRingImpl is a small ring, empty, its track in the separator colour and its fill in the
// secondary label colour, starting at the top and going clockwise.
func NewRingImpl(toolTip string) int {
	made := objc.ID(0)
	onMainThread(func() {
		made = send(send(send(ringViewClass(), "alloc"), "initWithFrame:", rect{Size: size{Width: ringSize, Height: ringSize}}), "retain")
		send(made, "setWantsLayer:", true)
		send(made, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		activate(send(send(made, "widthAnchor"), "constraintEqualToConstant:", ringSize))
		activate(send(send(made, "heightAnchor"), "constraintEqualToConstant:", ringSize))
		if toolTip != "" {
			send(made, "setToolTip:", str(toolTip))
		}
		path := send(class("NSBezierPath"), "bezierPath")
		send(path, "appendBezierPathWithArcWithCenter:radius:startAngle:endAngle:clockwise:", point{X: ringSize / 2, Y: ringSize / 2}, (ringSize-ringLine)/2, 90.0, -270.0, true)
		shape := send(path, "CGPath")
		drawn := ring{track: ringLayer(shape), fill: ringLayer(shape)}
		send(drawn.fill, "setStrokeEnd:", 0.0)
		layer := send(made, "layer")
		send(layer, "addSublayer:", drawn.track)
		send(layer, "addSublayer:", drawn.fill)
		rings.Store(made, drawn)
		colourRing(made, drawn)
	})
	return int(uintptr(made))
}

func ringLayer(shape objc.ID) objc.ID {
	layer := send(send(class("CAShapeLayer"), "layer"), "retain")
	send(layer, "setFrame:", rect{Size: size{Width: ringSize, Height: ringSize}})
	send(layer, "setPath:", shape)
	send(layer, "setFillColor:", objc.ID(0))
	send(layer, "setLineWidth:", ringLine)
	send(layer, "setLineCap:", str("round"))
	return layer
}

// colourRing draws the ring in the colours of the view's appearance, light or dark.
func colourRing(view objc.ID, drawn ring) {
	colour := func() {
		send(drawn.track, "setStrokeColor:", send(send(class("NSColor"), "separatorColor"), "CGColor"))
		send(drawn.fill, "setStrokeColor:", send(send(class("NSColor"), "secondaryLabelColor"), "CGColor"))
	}
	appearance := send(view, "effectiveAppearance")
	if responds(appearance, "performAsCurrentDrawingAppearance:") {
		block := objc.NewBlock(func(_ objc.Block) { colour() })
		send(appearance, "performAsCurrentDrawingAppearance:", block)
		block.Release()
	} else {
		colour()
	}
}

// ringViewClass is NSView, drawing its ring anew in the colours of a new appearance.
var registerRingView sync.Once
var ringView objc.ID

func ringViewClass() objc.ID {
	registerRingView.Do(func() {
		ringView = registerClass("PureScriptAppKitRingView", "NSView",
			method{"viewDidChangeEffectiveAppearance", func(self objc.ID, _ objc.SEL) {
				self.SendSuper(sel("viewDidChangeEffectiveAppearance"))
				if found, ok := rings.Load(self); ok {
					colourRing(self, found.(ring))
				}
			}},
		)
	})
	return ringView
}

// SetRingImpl fills the ring: from empty to full, evenly, over the seconds (when positive); else
// calmly to full or to empty from where it stands now.
func SetRingImpl(view int, fillingFor float64, full bool) {
	onMainThread(func() {
		found, ok := rings.Load(objc.ID(uintptr(view)))
		if !ok {
			return
		}
		fill := found.(ring).fill
		from := objc.Send[float64](fill, sel("strokeEnd"))
		if presented := send(fill, "presentationLayer"); presented != 0 {
			from = objc.Send[float64](presented, sel("strokeEnd"))
		}
		to, seconds, timing := 0.0, ringSettling, "easeOut"
		switch {
		case fillingFor > 0:
			from, to, seconds, timing = 0, 1, fillingFor, "linear"
		case full:
			to = 1
		}
		send(class("CATransaction"), "begin")
		send(class("CATransaction"), "setDisableActions:", true)
		send(fill, "removeAnimationForKey:", str(ringAnimation))
		send(fill, "setStrokeEnd:", to)
		animation := send(class("CABasicAnimation"), "animationWithKeyPath:", str("strokeEnd"))
		send(animation, "setFromValue:", send(class("NSNumber"), "numberWithDouble:", from))
		send(animation, "setToValue:", send(class("NSNumber"), "numberWithDouble:", to))
		send(animation, "setDuration:", seconds)
		send(animation, "setTimingFunction:", send(class("CAMediaTimingFunction"), "functionWithName:", str(timing)))
		send(fill, "addAnimation:forKey:", animation, str(ringAnimation))
		send(class("CATransaction"), "commit")
	})
}

func activate(constraint objc.ID) { send(constraint, "setActive:", true) }

func responds(receiver objc.ID, selector string) bool {
	return objc.Send[bool](receiver, sel("respondsToSelector:"), sel(selector))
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
