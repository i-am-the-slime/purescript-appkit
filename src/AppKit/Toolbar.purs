-- | A native toolbar for a window, unified with its title bar as in macOS 26, its items Liquid
-- | Glass buttons with SF Symbols: toggles, segmented controls (symbols only, or symbols with
-- | their words), and space between them.
-- |
-- |     toolbar <- showToolbar window
-- |       [ Toggle { id: ItemId "sidebar", symbol: SymbolName "sidebar.left", label: ItemLabel "Sidebar", toolTip: ToolTip "Show or hide the sidebar" }
-- |       , FlexibleSpace
-- |       , Segments { id: ItemId "view", label: ItemLabel "View", segments: [ { symbol: SymbolName "list.bullet", label: ItemLabel "List" }, { symbol: SymbolName "square.grid.2x2", label: ItemLabel "Grid" } ] }
-- |       ]
-- |       \clicked -> log (show clicked)
-- |     setSelectedSegment toolbar (ItemId "view") (SegmentIndex 1)
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made; what a click
-- | does runs holding the lock Aff fibers share, as a fiber's step would. The window is any
-- | NSWindow, by its address: Wails' `nativeWindow` gives it for a Wails window.
module AppKit.Toolbar
  ( Toolbar
  , WindowAddress(..)
  , ItemId(..)
  , SymbolName(..)
  , ItemLabel(..)
  , ToolTip(..)
  , SegmentIndex(..)
  , Item(..)
  , Segment
  , Clicked(..)
  , Toggled(..)
  , Presence(..)
  , showToolbar
  , setToggled
  , setSelectedSegment
  , setSegmentToolTip
  , setPresence
  , clickedOn
  , Pane
  , showPaneToolbar
  , selectPane
  ) where

import Prelude

import Data.Array as Array
import Data.Foldable (for_)
import Data.Maybe (Maybe(..))
import Data.Newtype (class Newtype, un)
import Effect (Effect)
import Effect.Uncurried (EffectFn2, mkEffectFn2)

-- | A window's NSToolbar and the items on it.
foreign import data Toolbar :: Type

-- | Where an NSWindow is in memory, as the Objective-C runtime knows it.
newtype WindowAddress = WindowAddress Int

derive instance Newtype WindowAddress _
derive newtype instance Eq WindowAddress
derive newtype instance Show WindowAddress

-- | What an item is known by, on the toolbar and in what a click says: `sidebar`.
newtype ItemId = ItemId String

derive instance Newtype ItemId _
derive newtype instance Eq ItemId
derive newtype instance Show ItemId

-- | An SF Symbol, by the name the SF Symbols app shows: `sidebar.left`.
newtype SymbolName = SymbolName String

derive instance Newtype SymbolName _
derive newtype instance Eq SymbolName
derive newtype instance Show SymbolName

-- | What an item is called, for VoiceOver and the toolbar's text-only mode.
newtype ItemLabel = ItemLabel String

derive instance Newtype ItemLabel _
derive newtype instance Eq ItemLabel
derive newtype instance Show ItemLabel

-- | What the pointer resting on an item shows: `Show or hide the sidebar (⌘\)`.
newtype ToolTip = ToolTip String

derive instance Newtype ToolTip _
derive newtype instance Eq ToolTip
derive newtype instance Show ToolTip

-- | A segment of a segmented control, counted from 0 on the left.
newtype SegmentIndex = SegmentIndex Int

derive instance Newtype SegmentIndex _
derive newtype instance Eq SegmentIndex
derive newtype instance Ord SegmentIndex
derive newtype instance Show SegmentIndex

type Segment = { symbol :: SymbolName, label :: ItemLabel }

-- | What the toolbar holds, from left to right after the window's traffic lights.
data Item
  -- | A button that is on or off: a sidebar shown or hidden.
  = Toggle { id :: ItemId, symbol :: SymbolName, label :: ItemLabel, toolTip :: ToolTip }
  -- | Buttons side by side of which one is chosen: a mode.
  | Segments { id :: ItemId, label :: ItemLabel, segments :: Array Segment }
  -- | An NSSegmentedControl whose segments show their words beside their symbols, one of them
  -- | chosen: a switch that has to say what it switches between.
  | LabelledSegments { id :: ItemId, label :: ItemLabel, segments :: Array Segment }
  -- | Room that grows with the window: what comes after it is on the right.
  | FlexibleSpace
  -- | AppKit's own sidebar button, which collapses and brings back the sidebar of the window's
  -- | split view (`AppKit.SplitView`); it says nothing to `showToolbar`'s callback.
  | SidebarToggle
  -- | Where the sidebar ends: what comes before it stays over the sidebar, what comes after it
  -- | over the content beside it, as the sidebar is dragged wider or collapsed.
  | SidebarTrackingSeparator
  -- | Where the inspector starts (`AppKit.SplitView`'s `Inspector`): what comes after it stays
  -- | over the inspector while it is shown.
  | InspectorTrackingSeparator
  -- | AppKit's own inspector button, which collapses and brings back the inspector of the
  -- | window's split view; it says nothing to `showToolbar`'s callback.
  | InspectorToggle

derive instance Eq Item

-- | What Mark clicked: a toggle, or a segment of a segmented control.
data Clicked = ToggleClicked ItemId | SegmentChosen ItemId SegmentIndex

derive instance Eq Clicked

instance Show Clicked where
  show = case _ of
    ToggleClicked id -> "(ToggleClicked " <> show id <> ")"
    SegmentChosen id index -> "(SegmentChosen " <> show id <> " " <> show index <> ")"

data Toggled = ToggledOn | ToggledOff

derive instance Eq Toggled

instance Show Toggled where
  show = case _ of
    ToggledOn -> "ToggledOn"
    ToggledOff -> "ToggledOff"

-- | Whether an item is on the toolbar now; one that is away leaves no gap.
data Presence = Present | Away

derive instance Eq Presence

instance Show Presence where
  show = case _ of
    Present -> "Present"
    Away -> "Away"

-- | Puts a toolbar with the items on the window, in place of any it had. It is unified with the
-- | title bar, its items show their symbols only, and Mark can't customise it. A click calls back
-- | with what was clicked; a toggle or a segment shows itself clicked at once, and keeps showing
-- | that until `setToggled` or `setSelectedSegment` say otherwise.
showToolbar :: WindowAddress -> Array Item -> (Clicked -> Effect Unit) -> Effect Toolbar
showToolbar window items whenClicked = do
  toolbar <- newToolbarImpl (un WindowAddress window) (mkEffectFn2 clicked)
  for_ items (addItem toolbar)
  attachImpl toolbar
  pure toolbar
  where
  clicked id index = for_ (clickedOn items (ItemId id) (SegmentIndex index)) whenClicked
  addItem toolbar = case _ of
    Toggle toggle -> addToggleImpl toolbar (un ItemId toggle.id) (un SymbolName toggle.symbol) (un ItemLabel toggle.label) (un ToolTip toggle.toolTip)
    Segments control -> addSegmentsImpl toolbar (un ItemId control.id) (un ItemLabel control.label) (control.segments <#> _.symbol >>> un SymbolName) (control.segments <#> _.label >>> un ItemLabel)
    LabelledSegments control -> addLabelledSegmentsImpl toolbar (un ItemId control.id) (un ItemLabel control.label) (control.segments <#> _.symbol >>> un SymbolName) (control.segments <#> _.label >>> un ItemLabel)
    FlexibleSpace -> addSystemItemImpl toolbar "NSToolbarFlexibleSpaceItemIdentifier"
    SidebarToggle -> addSystemItemImpl toolbar "NSToolbarToggleSidebarItemIdentifier"
    SidebarTrackingSeparator -> addSystemItemImpl toolbar "NSToolbarSidebarTrackingSeparatorItemIdentifier"
    InspectorTrackingSeparator -> addSystemItemImpl toolbar "NSToolbarInspectorTrackingSeparatorItemIdentifier"
    InspectorToggle -> addSystemItemImpl toolbar "NSToolbarToggleInspectorItemIdentifier"

foreign import newToolbarImpl :: Int -> EffectFn2 String Int Unit -> Effect Toolbar
foreign import addToggleImpl :: Toolbar -> String -> String -> String -> String -> Effect Unit
foreign import addSegmentsImpl :: Toolbar -> String -> String -> Array String -> Array String -> Effect Unit
foreign import addLabelledSegmentsImpl :: Toolbar -> String -> String -> Array String -> Array String -> Effect Unit
-- | One of AppKit's own items, by the name of the constant that is its identifier.
foreign import addSystemItemImpl :: Toolbar -> String -> Effect Unit
foreign import attachImpl :: Toolbar -> Effect Unit

-- | What a click on the item with that id means: nothing for an id the toolbar doesn't hold or a
-- | segment a segmented control doesn't have.
clickedOn :: Array Item -> ItemId -> SegmentIndex -> Maybe Clicked
clickedOn items id index = Array.findMap meant items
  where
  meant = case _ of
    Toggle toggle | toggle.id == id -> Just (ToggleClicked id)
    Segments control | control.id == id && within control.segments -> Just (SegmentChosen id index)
    LabelledSegments control | control.id == id && within control.segments -> Just (SegmentChosen id index)
    _ -> Nothing
  within segments = index >= SegmentIndex 0 && un SegmentIndex index < Array.length segments

-- | Shows the toggle on or off.
setToggled :: Toolbar -> ItemId -> Toggled -> Effect Unit
setToggled toolbar id toggled = setToggledImpl toolbar (un ItemId id) (toggled == ToggledOn)

foreign import setToggledImpl :: Toolbar -> String -> Boolean -> Effect Unit

-- | Shows that segment of the segmented control chosen.
setSelectedSegment :: Toolbar -> ItemId -> SegmentIndex -> Effect Unit
setSelectedSegment toolbar id index = setSelectedSegmentImpl toolbar (un ItemId id) (un SegmentIndex index)

foreign import setSelectedSegmentImpl :: Toolbar -> String -> Int -> Effect Unit

-- | What a segment says when the pointer rests on it, in place of its words: what a click on it
-- | will do, say, while that differs from its words.
setSegmentToolTip :: Toolbar -> ItemId -> SegmentIndex -> ToolTip -> Effect Unit
setSegmentToolTip toolbar id index toolTip = setSegmentToolTipImpl toolbar (un ItemId id) (un SegmentIndex index) (un ToolTip toolTip)

foreign import setSegmentToolTipImpl :: Toolbar -> String -> Int -> String -> Effect Unit

-- | Puts the item on the toolbar or takes it away; before macOS 15, an item that is away is
-- | greyed out instead.
setPresence :: Toolbar -> ItemId -> Presence -> Effect Unit
setPresence toolbar id presence = setPresentImpl toolbar (un ItemId id) (presence == Present)

foreign import setPresentImpl :: Toolbar -> String -> Boolean -> Effect Unit

-- | A pane of a settings window: an SF Symbol over its name.
type Pane = { id :: ItemId, symbol :: SymbolName, label :: ItemLabel }

-- | Puts a settings window's toolbar on the window, as macOS's own settings have it: the panes'
-- | symbols over their names, in the middle, the chosen one selected, the window's title above
-- | them. Choosing a pane selects it at once and calls back with its id.
showPaneToolbar :: WindowAddress -> Array Pane -> ItemId -> (ItemId -> Effect Unit) -> Effect Toolbar
showPaneToolbar window panes chosen whenChosen = do
  toolbar <- newToolbarImpl (un WindowAddress window) (mkEffectFn2 \id _ -> chosenPane (ItemId id))
  for_ panes \pane -> addPaneImpl toolbar (un ItemId pane.id) (un SymbolName pane.symbol) (un ItemLabel pane.label)
  attachPanesImpl toolbar (un ItemId chosen)
  pure toolbar
  where
  chosenPane id = when (Array.any (\pane -> pane.id == id) panes) (whenChosen id)

foreign import addPaneImpl :: Toolbar -> String -> String -> String -> Effect Unit
foreign import attachPanesImpl :: Toolbar -> String -> Effect Unit

-- | Shows that pane of a settings window's toolbar selected.
selectPane :: Toolbar -> ItemId -> Effect Unit
selectPane toolbar id = selectPaneImpl toolbar (un ItemId id)

foreign import selectPaneImpl :: Toolbar -> String -> Effect Unit
