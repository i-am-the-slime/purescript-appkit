-- | What a Mac app does to its windows besides their content: a settings window kept out of the
-- | Window menu, and where it was kept for next time. And a window of AppKit's own, with nothing
-- | but native views in it, as high as what it shows.
-- |
-- |     settings <- newFixedWindow { width: Points 560 }
-- |     keepOutOfWindowsMenu settings
-- |     rememberFrame settings (FrameName "Settings")
-- |     setTitle settings (WindowTitle "Agent")
-- |     showContent settings form
-- |     bringToFront settings
module AppKit.Window
  ( FrameName(..)
  , keepOutOfWindowsMenu
  , rememberFrame
  , useWindowBackground
  , Points(..)
  , WindowTitle(..)
  , newFixedWindow
  , setTitle
  , showContent
  , bringToFront
  ) where

import Prelude

import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (WindowAddress(..))
import Data.Newtype (class Newtype, un)
import Effect (Effect)

-- | What a window's frame is kept under, in the app's defaults: `Settings`.
newtype FrameName = FrameName String

derive instance Newtype FrameName _
derive newtype instance Eq FrameName
derive newtype instance Show FrameName

-- | The window isn't listed in the Window menu, as a settings window isn't.
keepOutOfWindowsMenu :: WindowAddress -> Effect Unit
keepOutOfWindowsMenu window = keepOutOfWindowsMenuImpl (un WindowAddress window)

foreign import keepOutOfWindowsMenuImpl :: Int -> Effect Unit

-- | The window goes where it was when it was last kept under that name, if it ever was, and from
-- | now on AppKit keeps where it is whenever it moves or changes size.
rememberFrame :: WindowAddress -> FrameName -> Effect Unit
rememberFrame window name = rememberFrameImpl (un WindowAddress window) (un FrameName name)

foreign import rememberFrameImpl :: Int -> String -> Effect Unit

-- | The window's ground is macOS's own for windows, light or dark as the Mac is, and it is opaque:
-- | for a window whose page draws none, as a settings window's.
useWindowBackground :: WindowAddress -> Effect Unit
useWindowBackground window = useWindowBackgroundImpl (un WindowAddress window)

foreign import useWindowBackgroundImpl :: Int -> Effect Unit

-- | A length on screen, in points.
newtype Points = Points Int

derive instance Newtype Points _
derive newtype instance Eq Points
derive newtype instance Show Points

-- | What a window's title bar says: `Agent`.
newtype WindowTitle = WindowTitle String

derive instance Newtype WindowTitle _
derive newtype instance Eq WindowTitle
derive newtype instance Show WindowTitle

-- | A window of AppKit's own, that wide, hidden until `bringToFront`, in the middle of the screen
-- | until it is remembered elsewhere (`rememberFrame`). Mark can't resize, minimise or zoom it,
-- | only close it: by its close button, ⌘W, or Esc, as a settings window. Closed, it is only
-- | hidden; `bringToFront` shows it again as it was.
newFixedWindow :: { width :: Points } -> Effect WindowAddress
newFixedWindow { width } = newFixedWindowImpl (un Points width) <#> WindowAddress

foreign import newFixedWindowImpl :: Int -> Effect Int

setTitle :: WindowAddress -> WindowTitle -> Effect Unit
setTitle window title = setTitleImpl (un WindowAddress window) (un WindowTitle title)

foreign import setTitleImpl :: Int -> String -> Effect Unit

-- | The view fills the window in place of what it showed, at the top in the middle, and the window
-- | grows or shrinks to be as high as the view needs, its top edge staying where it is: animated,
-- | as macOS's settings windows change panes, when the window is on screen.
showContent :: WindowAddress -> ViewAddress -> Effect Unit
showContent window view = showContentImpl (un WindowAddress window) (un ViewAddress view)

foreign import showContentImpl :: Int -> Int -> Effect Unit

-- | The window in front of all others, the one keys go to, with its app active.
bringToFront :: WindowAddress -> Effect Unit
bringToFront window = bringToFrontImpl (un WindowAddress window)

foreign import bringToFrontImpl :: Int -> Effect Unit
