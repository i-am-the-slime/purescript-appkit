-- | A native button, NSButton: borderless, only an SF Symbol, as the buttons along the bottom of
-- | Notes' sidebar are. It goes where a view goes, in a split view's bottom bar, say.
-- |
-- |     plus <- symbolButton { symbol: SymbolName "plus", label: ItemLabel "New Document", toolTip: ToolTip "New Document (⌘N)" } (log "new")
-- |     earlier <- disclosureButton { caption: Caption "3 earlier", unfolded: false } (log "unfold")
-- |
-- | It is made on the main thread, as AppKit wants; a click runs holding the lock Aff fibers
-- | share, as a fiber's step would.
module AppKit.Button (symbolButton, disclosureButton) where

import Prelude

import AppKit.Controls (Caption(..))
import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (ItemLabel(..), SymbolName(..), ToolTip(..))
import Data.Newtype (un)
import Effect (Effect)

-- | A borderless button with the symbol, its label for VoiceOver, and its tool tip.
symbolButton :: { symbol :: SymbolName, label :: ItemLabel, toolTip :: ToolTip } -> Effect Unit -> Effect ViewAddress
symbolButton { symbol, label, toolTip } clicked = newSymbolButtonImpl (un SymbolName symbol) (un ItemLabel label) (un ToolTip toolTip) clicked <#> ViewAddress

foreign import newSymbolButtonImpl :: String -> String -> String -> Effect Unit -> Effect Int

-- | A borderless button of quiet words in the secondary label colour, a chevron before them that
-- | points right while what it stands for is folded away and down once it is unfolded, as the
-- | rows in Finder's list that open in place.
disclosureButton :: { caption :: Caption, unfolded :: Boolean } -> Effect Unit -> Effect ViewAddress
disclosureButton { caption, unfolded } clicked = newDisclosureButtonImpl (un Caption caption) unfolded clicked <#> ViewAddress

foreign import newDisclosureButtonImpl :: String -> Boolean -> Effect Unit -> Effect Int
