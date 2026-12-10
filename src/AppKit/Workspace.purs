-- | The Mac's workspace, NSWorkspace: what Finder does for an application.
-- |
-- |     revealInFinder (FilePath "/Users/mark/notes/today.md")
module AppKit.Workspace
  ( revealInFinder
  ) where

import Prelude

import Data.Newtype (un)
import Effect (Effect)
import Go.FilePath (FilePath(..))

-- | A Finder window on the file's folder, the file selected in it, in front; as Finder's own
-- | Show in Enclosing Folder does. A file that isn't there shows its folder, if that is.
revealInFinder :: FilePath -> Effect Unit
revealInFinder path = revealInFinderImpl (un FilePath path)

foreign import revealInFinderImpl :: String -> Effect Unit
