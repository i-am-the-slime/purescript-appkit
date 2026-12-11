-- | What a Mac app does to its windows besides their content: a settings window kept out of the
-- | Window menu, and where it was kept for next time.
-- |
-- |     keepOutOfWindowsMenu (WindowAddress settings)
-- |     rememberFrame (WindowAddress settings) (FrameName "Settings")
module AppKit.Window
  ( FrameName(..)
  , keepOutOfWindowsMenu
  , rememberFrame
  , useWindowBackground
  ) where

import Prelude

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
