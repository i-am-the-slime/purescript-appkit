-- | A window split as Finder's and Notes' are, NSSplitViewController: a sidebar on the left, in
-- | Liquid Glass on macOS 26, and beside it what the window showed before (a Wails window's web
-- | view, say), or under it, the sidebar's glass over the content (`UnderTheSidebar`). The
-- | sidebar collapses and comes back with AppKit's own animation, by the toolbar's sidebar button
-- | (`AppKit.Toolbar.SidebarToggle`), by `toggleSidebar`, or by a shortcut; AppKit remembers its
-- | width and whether it was collapsed, and says where it goes (`whenSidebarMoves`).
-- |
-- |     split <- splitWindow window { sidebar: outlineScrollView outline, bottomBar: [ plus ], autosaveName: AutosaveName "documents", width: { minimum: 200, initial: 240, maximum: 400 }, content: UnderTheSidebar }
-- |     toggleSidebarOnCommandKey split (Key "\\")
-- |     whenSidebarMoves split \place motion -> keepClearOf place motion
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made.
module AppKit.SplitView
  ( SplitView
  , Key(..)
  , SidebarWidth
  , ContentPlacement(..)
  , SidebarPlace(..)
  , SidebarMotion(..)
  , Seconds(..)
  , splitWindow
  , whenSidebarMoves
  , toggleSidebar
  , toggleSidebarOnCommandKey
  ) where

import Prelude

import AppKit.OutlineView (AutosaveName(..))
import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (WindowAddress(..))
import Data.Newtype (class Newtype, un)
import Effect (Effect)
import Effect.Uncurried (EffectFn3, mkEffectFn3)

-- | A window's NSSplitViewController.
foreign import data SplitView :: Type

-- | How wide the sidebar may be and starts out, in points.
type SidebarWidth = { minimum :: Int, initial :: Int, maximum :: Int }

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
-- | under it, and puts the buttons in a bar along the sidebar's bottom (`AppKit.Button`). The
-- | window keeps its frame. The sidebar's width and whether it was collapsed are remembered under
-- | the name: the next start shows it as it was left; the first start shows it at its initial
-- | width (kept between the minimum and the maximum), which Mark can drag between the two.
splitWindow
  :: WindowAddress
  -> { sidebar :: ViewAddress, bottomBar :: Array ViewAddress, autosaveName :: AutosaveName, width :: SidebarWidth, content :: ContentPlacement }
  -> Effect SplitView
splitWindow window { sidebar, bottomBar, autosaveName, width, content } =
  splitWindowImpl (un WindowAddress window) (un ViewAddress sidebar) (bottomBar <#> un ViewAddress) (un AutosaveName autosaveName) width.minimum (clamp width.minimum width.maximum width.initial) width.maximum (content == UnderTheSidebar)

foreign import splitWindowImpl :: Int -> Int -> Array Int -> String -> Int -> Int -> Int -> Boolean -> Effect SplitView

-- | Tells where the sidebar is, right away, and then wherever it goes and how: sliding when it is
-- | toggled (told as it starts, with how long it takes), at once when its edge is dragged or the
-- | window grows or shrinks past it. A later call replaces the earlier one.
whenSidebarMoves :: SplitView -> (SidebarPlace -> SidebarMotion -> Effect Unit) -> Effect Unit
whenSidebarMoves split moved = whenSidebarMovesImpl split (mkEffectFn3 told)
  where
  told shown width seconds = moved (if shown then SidebarShown width else SidebarCollapsed) (if seconds > 0.0 then SlidingFor (Seconds seconds) else AtOnce)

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
