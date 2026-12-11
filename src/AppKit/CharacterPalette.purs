-- | The Mac's Emoji & Symbols palette, as Edit › Emoji & Symbols (⌃⌘Space) opens it, and a small
-- | field for one character that opens it when clicked.
-- |
-- |     showCharacterPalette
-- |     emoji <- characterField { character: Just "🧵", placeholder: Placeholder "⚑", toolTip: ToolTip "Choose an emoji" } \(FieldText typed) -> log typed
-- |     setCharacter emoji Nothing
module AppKit.CharacterPalette
  ( showCharacterPalette
  , characterField
  , setCharacter
  ) where

import Prelude

import AppKit.Controls (FieldText(..), Placeholder(..))
import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (ToolTip(..))
import Data.Maybe (Maybe, fromMaybe)
import Data.Newtype (un)
import Effect (Effect)

-- | Opens the palette; what is chosen in it goes to the field that has the focus.
showCharacterPalette :: Effect Unit
showCharacterPalette = showCharacterPaletteImpl

foreign import showCharacterPaletteImpl :: Effect Unit

-- | A field for one character, an emoji say, showing it centred, or the placeholder when there is
-- | none. A click opens the palette for it, what it shows selected, so what Mark picks there (or
-- | types) takes its place. Each change calls back with all the field holds then (empty once Mark
-- | deleted it); what the field shows is the caller's to set (`setCharacter`).
characterField :: { character :: Maybe String, placeholder :: Placeholder, toolTip :: ToolTip } -> (FieldText -> Effect Unit) -> Effect ViewAddress
characterField { character, placeholder, toolTip } changed =
  newCharacterFieldImpl (fromMaybe "" character) (un Placeholder placeholder) (un ToolTip toolTip) (changed <<< FieldText) <#> ViewAddress

foreign import newCharacterFieldImpl :: String -> String -> String -> (String -> Effect Unit) -> Effect Int

-- | The field shows the character from now on, or its placeholder for none.
setCharacter :: ViewAddress -> Maybe String -> Effect Unit
setCharacter field character = setCharacterImpl (un ViewAddress field) (fromMaybe "" character)

foreign import setCharacterImpl :: Int -> String -> Effect Unit
