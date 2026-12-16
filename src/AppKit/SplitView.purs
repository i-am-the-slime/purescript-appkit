-- | A window split as Finder's and Notes' are, NSSplitViewController: a sidebar on the left, in
-- | Liquid Glass on macOS 26, and beside it what the window showed before (a Wails window's web
-- | view, say), or under it, the sidebar's glass over the content (`UnderTheSidebar`); and, if
-- | asked for, an inspector on the right, as Xcode's and Keynote's are. The sidebar and the
-- | inspector collapse and come back with AppKit's own animation, by the toolbar's buttons
-- | (`AppKit.Toolbar.SidebarToggle`, `AppKit.Toolbar.InspectorToggle`), by `toggleSidebar` and
-- | `toggleInspector`, or by a shortcut; AppKit remembers their widths and whether they were
-- | collapsed, and says where they go (`whenSidebarMoves`, `whenInspectorMoves`).
-- |
-- |     split <- splitWindow window { sidebar: outlineScrollView outline, bottomField: Just ask, bottomBar: [ plus ], autosaveName: AutosaveName "documents", width: { minimum: 200, initial: 240, maximum: 400 }, content: UnderTheSidebar, inspector: Just { view: pane, width: { minimum: 260, initial: 320, maximum: 440 } } }
-- |     toggleSidebarOnCommandKey split (Key "\\")
-- |     toggleInspectorOnCommandKey split (Key ".")
-- |     onCommandKey split (Key "l") (giveKeyboard ask)
-- |     whenSidebarMoves split \place motion -> keepClearOf place motion
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made.
module AppKit.SplitView
  ( SplitView
  , Key(..)
  , SidebarWidth
  , Inspector
  , ContentPlacement(..)
  , SidebarPlace(..)
  , SidebarMotion(..)
  , Seconds(..)
  , splitWindow
  , whenSidebarMoves
  , toggleSidebar
  , toggleSidebarOnCommandKey
  , whenInspectorMoves
  , toggleInspector
  , toggleInspectorOnCommandKey
  , onCommandKey
  ) where

import Prelude

import AppKit.OutlineView (AutosaveName(..))
import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (WindowAddress(..))
import Data.Maybe (Maybe, maybe)
import Data.Newtype (class Newtype, un)
import Effect (Effect)
import Effect.Uncurried (EffectFn3, mkEffectFn3)

-- | A window's NSSplitViewController.
foreign import data SplitView :: Type

-- | How wide the sidebar may be and starts out, in points.
type SidebarWidth = { minimum :: Int, initial :: Int, maximum :: Int }

-- | The inspector on the window's right: what it shows (a column that scrolls, say) and how wide
-- | it may be and starts out, in points.
type Inspector = { view :: ViewAddress, width :: SidebarWidth }

-- | A key, by the character it types without modifiers: `\`.
newtype Key = Key String

derive instance Newtype Key _
derive newtype instance Eq Key
derive newtype instance Show Key

-- | Where the window's content goes: beside the sidebar, shrinking and growing as the sidebar
-- | slides; or under it, as Finder, Notes and Mail have it on macOS 26: the content spans the whole
-- | window, the sidebar's glass lies over its left edge, and the content never changes size when
-- | the sidebar slides. Content under the sidebar keeps what matters clear of it itself
-- | (`whenSidebarMoves`). Before macOS 26 the content is always beside it.
data ContentPlacement = BesideTheSidebar | UnderTheSidebar

derive instance Eq ContentPlacement

instance Show ContentPlacement where
  show = case _ of
    BesideTheSidebar -> "BesideTheSidebar"
    UnderTheSidebar -> "UnderTheSidebar"

-- | Where the sidebar is: shown, so many points wide, or collapsed.
data SidebarPlace = SidebarShown Number | SidebarCollapsed

derive instance Eq SidebarPlace

instance Show SidebarPlace where
  show = case _ of
    SidebarShown width -> "(SidebarShown " <> show width <> ")"
    SidebarCollapsed -> "SidebarCollapsed"

-- | How the sidebar gets there: sliding, ease-in-out, for so long; or at once, as when its edge
-- | is dragged or the window resized.
data SidebarMotion = SlidingFor Seconds | AtOnce

derive instance Eq SidebarMotion

instance Show SidebarMotion where
  show = case _ of
    SlidingFor seconds -> "(SlidingFor " <> show seconds <> ")"
    AtOnce -> "AtOnce"

-- | A length of time, in seconds.
newtype Seconds = Seconds Number

derive instance Newtype Seconds _
derive newtype instance Eq Seconds
derive newtype instance Show Seconds

-- | Makes the window's content the split view's content pane, as it is, beside the sidebar or
-- | under it (and under the inspector), and puts the buttons in a bar along the sidebar's bottom
-- | (`AppKit.Button`), and the field, if any, across the sidebar right above them
-- | (`AppKit.Controls.sendingField`). The window keeps its frame. The sidebar's and the
-- | inspector's widths and whether they were collapsed are remembered under the name: the next
-- | start shows them as they were left; the first start shows the sidebar at its initial width
-- | (kept between the minimum and the maximum), which Mark can drag between the two, and the
-- | inspector collapsed, at its initial width once it comes.
splitWindow
  :: WindowAddress
  -> { sidebar :: ViewAddress, bottomField :: Maybe ViewAddress, bottomBar :: Array ViewAddress, autosaveName :: AutosaveName, width :: SidebarWidth, content :: ContentPlacement, inspector :: Maybe Inspector }
  -> Effect SplitView
splitWindow window { sidebar, bottomField, bottomBar, autosaveName, width, content, inspector } =
  splitWindowImpl (un WindowAddress window) (un ViewAddress sidebar) (maybe 0 (un ViewAddress) bottomField) (bottomBar <#> un ViewAddress) (un AutosaveName autosaveName) width.minimum (clamp width.minimum width.maximum width.initial) width.maximum (content == UnderTheSidebar)
    inspectorView inspectorWidth.minimum (clamp inspectorWidth.minimum inspectorWidth.maximum inspectorWidth.initial) inspectorWidth.maximum
  where
  inspectorView = maybe 0 (_.view >>> un ViewAddress) inspector
  inspectorWidth = maybe { minimum: 0, initial: 0, maximum: 0 } _.width inspector

foreign import splitWindowImpl :: Int -> Int -> Int -> Array Int -> String -> Int -> Int -> Int -> Boolean -> Int -> Int -> Int -> Int -> Effect SplitView

-- | Tells where the sidebar is, right away, and then wherever it goes and how: sliding when it is
-- | toggled (told as it starts, with how long it takes), at once when its edge is dragged or the
-- | window grows or shrinks past it. A later call replaces the earlier one.
whenSidebarMoves :: SplitView -> (SidebarPlace -> SidebarMotion -> Effect Unit) -> Effect Unit
whenSidebarMoves split moved = whenSidebarMovesImpl split (mkEffectFn3 (toldWhere moved))

foreign import whenSidebarMovesImpl :: SplitView -> EffectFn3 Boolean Number Number Unit -> Effect Unit

-- | Collapses the sidebar, or brings it back, animated.
toggleSidebar :: SplitView -> Effect Unit
toggleSidebar = toggleSidebarImpl

foreign import toggleSidebarImpl :: SplitView -> Effect Unit

-- | ⌘ and the key toggle the sidebar wherever the keyboard is in the window; what has the
-- | keyboard (a web view) doesn't hear it then.
toggleSidebarOnCommandKey :: SplitView -> Key -> Effect Unit
toggleSidebarOnCommandKey split key = toggleSidebarOnCommandKeyImpl split (un Key key)

foreign import toggleSidebarOnCommandKeyImpl :: SplitView -> String -> Effect Unit

-- | Tells where the inspector is, as `whenSidebarMoves` the sidebar: `SidebarShown` with its width,
-- | or `SidebarCollapsed`. A window split without an inspector tells nothing.
whenInspectorMoves :: SplitView -> (SidebarPlace -> SidebarMotion -> Effect Unit) -> Effect Unit
whenInspectorMoves split moved = whenInspectorMovesImpl split (mkEffectFn3 (toldWhere moved))

foreign import whenInspectorMovesImpl :: SplitView -> EffectFn3 Boolean Number Number Unit -> Effect Unit

-- | Collapses the inspector, or brings it back, animated.
toggleInspector :: SplitView -> Effect Unit
toggleInspector = toggleInspectorImpl

foreign import toggleInspectorImpl :: SplitView -> Effect Unit

-- | ⌘ and the key toggle the inspector wherever the keyboard is in the window, as
-- | `toggleSidebarOnCommandKey` the sidebar.
toggleInspectorOnCommandKey :: SplitView -> Key -> Effect Unit
toggleInspectorOnCommandKey split key = toggleInspectorOnCommandKeyImpl split (un Key key)

foreign import toggleInspectorOnCommandKeyImpl :: SplitView -> String -> Effect Unit

-- | ⌘ and the key do what is asked wherever the keyboard is in the window (give a field the
-- | keyboard, say), as `toggleSidebarOnCommandKey` toggles the sidebar; what has the keyboard
-- | doesn't hear it then.
onCommandKey :: SplitView -> Key -> Effect Unit -> Effect Unit
onCommandKey split key action = onCommandKeyImpl split (un Key key) action

foreign import onCommandKeyImpl :: SplitView -> String -> Effect Unit -> Effect Unit

toldWhere :: (SidebarPlace -> SidebarMotion -> Effect Unit) -> Boolean -> Number -> Number -> Effect Unit
toldWhere moved shown width seconds = moved (if shown then SidebarShown width else SidebarCollapsed) (if seconds > 0.0 then SlidingFor (Seconds seconds) else AtOnce)
