package ffi

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/i-am-the-slime/iris-go/eventloop"
)

const runnerClass = "PureScriptAppKitOutlineViewMainThread"

// Outline is an NSOutlineView in a scroll view, with the rows it shows by their ids.
type Outline = *outline

type outline struct {
	scroll objc.ID
	view   objc.ID
	owner  objc.ID
	roots  []*row
	byId   map[string]*row
	// byObject finds a row by the object NSOutlineView knows it by: an NSString of its id, kept
	// for as long as the outline lives, so a row that comes again is the same item to AppKit and
	// stays expanded.
	byObject map[objc.ID]*row
	objects  map[string]objc.ID
	chosen   func(string)
	command  func(string, int)
	renamed  func(string, string)
	// selectingInCode is set while the outline selects a row because it was asked to, so that is
	// not told as Mark's choice.
	selectingInCode bool
	// cancelled is set when Mark pressed Esc in a title being edited.
	cancelled bool
	autosave  string
	restored  bool
}

type row struct {
	id       string
	object   objc.ID
	title    string
	symbol   string
	group    bool
	parent   *row
	children []*row
}

type point struct{ X, Y float64 }
type size struct{ Width, Height float64 }
type rect struct {
	Origin point
	Size   size
}

// Autoresizing masks.
const (
	widthSizable  = 2
	heightSizable = 16
)

// NewOutlineImpl makes the outline in source-list style, as Finder's and Notes' sidebars are, with
// one column and no header, and its right-click menu with the labels ("" for a separator).
func NewOutlineImpl(autosave string, labels []string, chosen func(string), command func(string, int), renamed func(string, string)) Outline {
	made := &outline{byId: map[string]*row{}, byObject: map[objc.ID]*row{}, objects: map[string]objc.ID{}, chosen: chosen, command: command, renamed: renamed, autosave: autosave}
	onMainThread(func() {
		made.owner = send(send(outlineOwnerClass(), "new"), "retain")
		outlines.Store(made.owner, made)
		frame := rect{Size: size{Width: 240, Height: 400}}
		made.view = send(send(class("NSOutlineView"), "alloc"), "initWithFrame:", frame)
		// The one column is as wide as the outline, now and whenever the sidebar's width changes:
		// a new column is 100 points wide, and an outline only hands a column the change of its
		// own width, never the difference it started with, so the titles would end at 100.
		column := send(send(class("NSTableColumn"), "alloc"), "initWithIdentifier:", str("title"))
		send(column, "setResizingMask:", uint(1)) // NSTableColumnAutoresizingMask
		send(column, "setWidth:", frame.Size.Width)
		send(made.view, "addTableColumn:", column)
		send(made.view, "setOutlineTableColumn:", column)
		send(made.view, "setHeaderView:", objc.ID(0))
		send(made.view, "setColumnAutoresizingStyle:", uint(5)) // NSTableViewFirstColumnOnlyAutoresizingStyle
		send(made.view, "setAutoresizingMask:", uint(widthSizable))
		if responds(made.view, "setStyle:") {
			send(made.view, "setStyle:", 4) // NSTableViewStyleSourceList
		} else {
			send(made.view, "setSelectionHighlightStyle:", 1) // NSTableViewSelectionHighlightStyleSourceList
		}
		send(made.view, "setFloatsGroupRows:", false)
		send(made.view, "setAllowsMultipleSelection:", false)
		send(made.view, "setAllowsEmptySelection:", true)
		send(made.view, "setDataSource:", made.owner)
		send(made.view, "setDelegate:", made.owner)
		send(made.view, "setTarget:", made.owner)
		send(made.view, "setAction:", sel("clicked:"))
		send(made.view, "setMenu:", menuOf(made.owner, labels))
		made.scroll = send(send(class("NSScrollView"), "alloc"), "initWithFrame:", frame)
		send(made.scroll, "setDocumentView:", made.view)
		send(made.scroll, "setHasVerticalScroller:", true)
		send(made.scroll, "setAutohidesScrollers:", true)
		send(made.scroll, "setDrawsBackground:", false)
		send(made.scroll, "setAutoresizingMask:", uint(widthSizable|heightSizable))
		send(made.view, "sizeLastColumnToFit")
		send(made.scroll, "retain")
	})
	return made
}

func menuOf(owner objc.ID, labels []string) objc.ID {
	menu := send(send(class("NSMenu"), "alloc"), "initWithTitle:", str(""))
	for index, label := range labels {
		if label == "" {
			send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem"))
			continue
		}
		item := send(send(class("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:", str(label), sel("menuChose:"), str(""))
		send(item, "setTarget:", owner)
		send(item, "setTag:", index)
		send(menu, "addItem:", item)
	}
	return menu
}

// ScrollViewOfImpl is the scroll view around the outline, to put into a window.
func ScrollViewOfImpl(shown Outline) int { return int(uintptr(shown.scroll)) }

// ShowRowsImpl shows the rows, given in order, each with its parent's id ("" at the top): the
// rows that were expanded and are there still stay expanded.
func ShowRowsImpl(shown Outline, ids []string, parents []string, titles []string, symbols []string, groups []bool) {
	onMainThread(func() {
		expanded := map[string]bool{}
		for id, found := range shown.byId {
			if found.group && objc.Send[bool](shown.view, sel("isItemExpanded:"), found.object) {
				expanded[id] = true
			}
		}
		shown.roots = nil
		shown.byId = map[string]*row{}
		shown.byObject = map[objc.ID]*row{}
		for index, id := range ids {
			made := &row{id: id, object: shown.objectFor(id), title: titles[index], symbol: symbols[index], group: groups[index]}
			if parent, found := shown.byId[parents[index]]; found && parents[index] != "" {
				made.parent = parent
				parent.children = append(parent.children, made)
			} else {
				shown.roots = append(shown.roots, made)
			}
			shown.byId[id] = made
			shown.byObject[made.object] = made
		}
		selected := shown.selectedId()
		shown.selectingInCode = true
		send(shown.view, "reloadData")
		// In a window by now: the column fills what the sidebar gives the outline.
		send(shown.view, "sizeLastColumnToFit")
		if !shown.restored {
			// The rows Mark left expanded last time come back once the rows are there.
			shown.restored = true
			if shown.autosave != "" {
				send(shown.view, "setAutosaveExpandedItems:", true)
				send(shown.view, "setAutosaveName:", str(shown.autosave))
			}
		}
		for id := range expanded {
			if found, ok := shown.byId[id]; ok {
				shown.expandWithParents(found)
			}
		}
		if found, ok := shown.byId[selected]; ok {
			shown.selectRow(found)
		}
		shown.selectingInCode = false
	})
}

// SelectRowImpl selects the row with the id, its parents expanded, scrolled into sight; no row
// for "" or an id the outline doesn't have.
func SelectRowImpl(shown Outline, id string) {
	onMainThread(func() {
		shown.selectingInCode = true
		defer func() { shown.selectingInCode = false }()
		found, ok := shown.byId[id]
		if !ok {
			send(shown.view, "deselectAll:", objc.ID(0))
			return
		}
		shown.selectRow(found)
	})
}

// EditTitleImpl makes the row's title a field, all of it selected, as Finder's Rename does.
func EditTitleImpl(shown Outline, id string) {
	onMainThread(func() {
		found, ok := shown.byId[id]
		if !ok {
			return
		}
		shown.selectingInCode = true
		at := shown.selectRow(found)
		shown.selectingInCode = false
		if at < 0 {
			return
		}
		cell := send(shown.view, "viewAtColumn:row:makeIfNecessary:", 0, at, true)
		field := send(cell, "textField")
		if field == 0 {
			return
		}
		shown.cancelled = false
		send(field, "setEditable:", true)
		send(shown.view, "editColumn:row:withEvent:select:", 0, at, objc.ID(0), true)
	})
}

func (shown Outline) objectFor(id string) objc.ID {
	if object, found := shown.objects[id]; found {
		return object
	}
	object := send(str(id), "retain")
	shown.objects[id] = object
	return object
}

func (shown Outline) selectedId() string {
	at := objc.Send[int](shown.view, sel("selectedRow"))
	if found := shown.rowAt(at); found != nil {
		return found.id
	}
	return ""
}

func (shown Outline) rowAt(at int) *row {
	if at < 0 {
		return nil
	}
	item := send(shown.view, "itemAtRow:", at)
	return shown.byObject[item]
}

func (shown Outline) expandWithParents(found *row) {
	if found.parent != nil {
		shown.expandWithParents(found.parent)
	}
	if found.group {
		send(shown.view, "expandItem:", found.object)
	}
}

// selectRow selects the row and scrolls it into sight, and says where it is now.
func (shown Outline) selectRow(found *row) int {
	if found.parent != nil {
		shown.expandWithParents(found.parent)
	}
	at := objc.Send[int](shown.view, sel("rowForItem:"), found.object)
	if at < 0 {
		return at
	}
	indexes := send(class("NSIndexSet"), "indexSetWithIndex:", uint(at))
	send(shown.view, "selectRowIndexes:byExtendingSelection:", indexes, false)
	send(shown.view, "scrollRowToVisible:", at)
	return at
}

// ---- the outline's data source, delegate and target --------------------------------------------

var outlines sync.Map

func outlineOf(self objc.ID) (Outline, bool) {
	found, ok := outlines.Load(self)
	if !ok {
		return nil, false
	}
	return found.(Outline), true
}

var registerOwner sync.Once
var ownerClass objc.ID

// outlineOwnerClass answers NSOutlineView for the rows, makes their cells (an SF Symbol and the
// title) and hears Mark: a document chosen, a folder clicked, a command of the menu, a title
// edited. What that does in PureScript runs on a goroutine of its own holding the global lock, so
// the main thread never waits for PureScript.
func outlineOwnerClass() objc.ID {
	registerOwner.Do(func() {
		ownerClass = registerClass("PureScriptAppKitOutlineOwner", "NSObject",
			method{"outlineView:numberOfChildrenOfItem:", func(self objc.ID, _ objc.SEL, _ objc.ID, item objc.ID) int {
				shown, ok := outlineOf(self)
				if !ok {
					return 0
				}
				return len(shown.childrenOf(item))
			}},
			method{"outlineView:child:ofItem:", func(self objc.ID, _ objc.SEL, _ objc.ID, index int, item objc.ID) objc.ID {
				shown, ok := outlineOf(self)
				if !ok {
					return 0
				}
				children := shown.childrenOf(item)
				if index < 0 || index >= len(children) {
					return 0
				}
				return children[index].object
			}},
			method{"outlineView:isItemExpandable:", func(self objc.ID, _ objc.SEL, _ objc.ID, item objc.ID) bool {
				shown, ok := outlineOf(self)
				if !ok {
					return false
				}
				found := shown.byObject[item]
				return found != nil && found.group
			}},
			method{"outlineView:persistentObjectForItem:", func(_ objc.ID, _ objc.SEL, _ objc.ID, item objc.ID) objc.ID {
				return item
			}},
			method{"outlineView:itemForPersistentObject:", func(self objc.ID, _ objc.SEL, _ objc.ID, object objc.ID) objc.ID {
				shown, ok := outlineOf(self)
				if !ok {
					return 0
				}
				if found, known := shown.byId[goString(object)]; known {
					return found.object
				}
				return 0
			}},
			method{"outlineView:viewForTableColumn:item:", func(self objc.ID, _ objc.SEL, view objc.ID, _ objc.ID, item objc.ID) objc.ID {
				shown, ok := outlineOf(self)
				if !ok {
					return 0
				}
				found := shown.byObject[item]
				if found == nil {
					return 0
				}
				return shown.cellFor(view, found)
			}},
			method{"outlineView:shouldSelectItem:", func(self objc.ID, _ objc.SEL, _ objc.ID, item objc.ID) bool {
				shown, ok := outlineOf(self)
				if !ok {
					return false
				}
				found := shown.byObject[item]
				return found != nil && !found.group
			}},
			method{"outlineViewSelectionDidChange:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				shown, ok := outlineOf(self)
				if !ok || shown.selectingInCode {
					return
				}
				at := objc.Send[int](shown.view, sel("selectedRow"))
				if found := shown.rowAt(at); found != nil && !found.group {
					id := found.id
					go eventloop.Turn(func() { shown.chosen(id) })
				}
			}},
			method{"clicked:", func(self objc.ID, _ objc.SEL, _ objc.ID) {
				shown, ok := outlineOf(self)
				if !ok {
					return
				}
				found := shown.rowAt(objc.Send[int](shown.view, sel("clickedRow")))
				if found == nil || !found.group {
					return
				}
				if objc.Send[bool](shown.view, sel("isItemExpanded:"), found.object) {
					send(shown.view, "collapseItem:", found.object)
				} else {
					send(shown.view, "expandItem:", found.object)
				}
			}},
			method{"validateMenuItem:", func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
				shown, ok := outlineOf(self)
				if !ok {
					return false
				}
				found := shown.rowAt(objc.Send[int](shown.view, sel("clickedRow")))
				return found != nil && !found.group
			}},
			method{"menuChose:", func(self objc.ID, _ objc.SEL, item objc.ID) {
				shown, ok := outlineOf(self)
				if !ok {
					return
				}
				found := shown.rowAt(objc.Send[int](shown.view, sel("clickedRow")))
				if found == nil || found.group {
					return
				}
				id := found.id
				index := objc.Send[int](item, sel("tag"))
				go eventloop.Turn(func() { shown.command(id, index) })
			}},
			method{"control:textView:doCommandBySelector:", func(self objc.ID, _ objc.SEL, control objc.ID, _ objc.ID, command objc.SEL) bool {
				shown, ok := outlineOf(self)
				if !ok || command != sel("cancelOperation:") {
					return false
				}
				// Esc: the title as it was, and the outline has the keyboard again.
				shown.cancelled = true
				send(send(shown.view, "window"), "makeFirstResponder:", shown.view)
				return true
			}},
			method{"controlTextDidEndEditing:", func(self objc.ID, _ objc.SEL, notification objc.ID) {
				shown, ok := outlineOf(self)
				if !ok {
					return
				}
				field := send(notification, "object")
				send(field, "setEditable:", false)
				found := shown.rowAt(objc.Send[int](shown.view, sel("rowForView:"), field))
				if found == nil {
					return
				}
				typed := goString(send(field, "stringValue"))
				if shown.cancelled || typed == found.title {
					shown.cancelled = false
					send(field, "setStringValue:", str(found.title))
					return
				}
				id := found.id
				go eventloop.Turn(func() { shown.renamed(id, typed) })
			}},
		)
	})
	return ownerClass
}

func (shown Outline) childrenOf(item objc.ID) []*row {
	if item == 0 {
		return shown.roots
	}
	if found := shown.byObject[item]; found != nil {
		return found.children
	}
	return nil
}

const cellIdentifier = "purescript-appkit.outline.cell"

// cellFor is the row's cell, one AppKit had made before when it can: its symbol and its title,
// which is a label until it is edited. The title reaches from the symbol to the cell's right edge
// by constraints, so it gets the column's whole width less the row's indent, and is cut with …
// only where that ends; the cell is as wide as AppKit makes it, whatever the sidebar's width.
func (shown Outline) cellFor(view objc.ID, found *row) objc.ID {
	cell := send(view, "makeViewWithIdentifier:owner:", str(cellIdentifier), shown.owner)
	if cell == 0 {
		cell = newCell(shown.owner)
	}
	field := send(cell, "textField")
	send(field, "setEditable:", false)
	send(field, "setStringValue:", str(found.title))
	send(send(cell, "imageView"), "setImage:", symbolImage(found.symbol, found.title))
	return cell
}

func newCell(owner objc.ID) objc.ID {
	cell := send(send(send(class("NSTableCellView"), "alloc"), "initWithFrame:", rect{Size: size{Width: 200, Height: 24}}), "autorelease")
	send(cell, "setIdentifier:", str(cellIdentifier))
	image := send(send(send(class("NSImageView"), "alloc"), "initWithFrame:", rect{Size: size{Width: symbolSide, Height: symbolSide}}), "autorelease")
	field := send(class("NSTextField"), "labelWithString:", str(""))
	send(field, "setLineBreakMode:", uint(4)) // NSLineBreakByTruncatingTail
	send(field, "setUsesSingleLineMode:", true)
	send(field, "setDelegate:", owner)
	// A long title gives way to the cell's width rather than pushing past it.
	send(field, "setContentCompressionResistancePriority:forOrientation:", float32(250), 0)
	send(field, "setContentHuggingPriority:forOrientation:", float32(1), 0)
	for _, part := range []objc.ID{image, field} {
		send(part, "setTranslatesAutoresizingMaskIntoConstraints:", false)
		send(cell, "addSubview:", part)
	}
	send(cell, "setImageView:", image)
	send(cell, "setTextField:", field)
	activate(
		send(send(image, "leadingAnchor"), "constraintEqualToAnchor:constant:", send(cell, "leadingAnchor"), float64(2)),
		send(send(image, "centerYAnchor"), "constraintEqualToAnchor:", send(cell, "centerYAnchor")),
		send(send(image, "widthAnchor"), "constraintEqualToConstant:", float64(symbolSide)),
		send(send(image, "heightAnchor"), "constraintEqualToConstant:", float64(symbolSide)),
		send(send(field, "leadingAnchor"), "constraintEqualToAnchor:constant:", send(image, "trailingAnchor"), float64(6)),
		send(send(field, "trailingAnchor"), "constraintEqualToAnchor:constant:", send(cell, "trailingAnchor"), float64(-2)),
		send(send(field, "centerYAnchor"), "constraintEqualToAnchor:", send(cell, "centerYAnchor")),
	)
	return cell
}

// The SF Symbol before a title, in points.
const symbolSide = 16

func activate(constraints ...objc.ID) {
	for _, constraint := range constraints {
		send(constraint, "setActive:", true)
	}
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
