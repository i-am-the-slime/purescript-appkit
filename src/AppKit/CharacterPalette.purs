-- | The Mac's Emoji & Symbols palette, as Edit › Emoji & Symbols (⌃⌘Space) opens it.
-- |
-- |     showCharacterPalette
module AppKit.CharacterPalette
  ( showCharacterPalette
  ) where

import Prelude (Unit)

import Effect (Effect)

-- | Opens the palette; what is chosen in it goes to the field that has the focus.
showCharacterPalette :: Effect Unit
showCharacterPalette = showCharacterPaletteImpl

foreign import showCharacterPaletteImpl :: Effect Unit
