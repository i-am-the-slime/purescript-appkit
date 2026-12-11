-- | A window split as Finder's and Notes' are, NSSplitViewController: a sidebar on the left, in
-- | Liquid Glass on macOS 26, and beside it what the window showed before (a Wails window's web
-- | view, say). The sidebar collapses and comes back with AppKit's own animation, by the
-- | toolbar's sidebar button (`AppKit.Toolbar.SidebarToggle`), by `toggleSidebar`, or by a
-- | shortcut; AppKit remembers its width and whether it was collapsed.
-- |
-- |     split <- splitWindow window { sidebar: outlineScrollView outline, bottomBar: [ plus ], autosaveName: AutosaveName "documents", width: { minimum: 180, maximum: 400 } }
-- |     toggleSidebarOnCommandKey split (Key "\\")
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made.
module AppKit.SplitView
  ( SplitView
  , Key(..)
  , splitWindow
  , toggleSidebar
  , toggleSidebarOnCommandKey
  ) where

import Prelude

import AppKit.OutlineView (AutosaveName(..))
import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (WindowAddress(..))
import Data.Newtype (class Newtype, un)
import Effect (Effect)

-- | A window's NSSplitViewController.
foreign import data SplitView :: Type

-- | A key, by the character it types without modifiers: `\`.
newtype Key = Key String

derive instance Newtype Key _
derive newtype instance Eq Key
derive newtype instance Show Key

-- | Makes the window's content the split view's content pane, as it is, and puts the sidebar
-- | beside it, the buttons in a bar along its bottom (`AppKit.Button`). The window keeps its
-- | frame. Its width and whether it was collapsed are remembered under the name: the next
-- | start shows it as it was left.
splitWindow
  :: WindowAddress
  -> { sidebar :: ViewAddress, bottomBar :: Array ViewAddress, autosaveName :: AutosaveName, width :: { minimum :: Int, maximum :: Int } }
  -> Effect SplitView
splitWindow window { sidebar, bottomBar, autosaveName, width } =
  splitWindowImpl (un WindowAddress window) (un ViewAddress sidebar) (bottomBar <#> un ViewAddress) (un AutosaveName autosaveName) width.minimum width.maximum

foreign import splitWindowImpl :: Int -> Int -> Array Int -> String -> Int -> Int -> Effect SplitView

-- | Collapses the sidebar, or brings it back, animated.
toggleSidebar :: SplitView -> Effect Unit
toggleSidebar = toggleSidebarImpl

foreign import toggleSidebarImpl :: SplitView -> Effect Unit

-- | ⌘ and the key toggle the sidebar wherever the keyboard is in the window; what has the
-- | keyboard (a web view) doesn't hear it then.
toggleSidebarOnCommandKey :: SplitView -> Key -> Effect Unit
toggleSidebarOnCommandKey split key = toggleSidebarOnCommandKeyImpl split (un Key key)

foreign import toggleSidebarOnCommandKeyImpl :: SplitView -> String -> Effect Unit
