-- | Look Up, as a Mac app's text has it: the dictionary, Wikipedia and more for a word, in a
-- | panel pointing at the word.
-- |
-- |     showDefinition (WindowAddress window) { x: 120.0, y: 340.0 } "Faden"
module AppKit.LookUp
  ( showDefinition
  ) where

import Prelude

import AppKit.Toolbar (WindowAddress(..))
import Data.Newtype (un)
import Effect (Effect)

-- | Look Up's panel for the text, at the point where its baseline starts in the window's web view
-- | (or its content view), counted from the top left as a page counts it.
showDefinition :: WindowAddress -> { x :: Number, y :: Number } -> String -> Effect Unit
showDefinition window at text = showDefinitionImpl (un WindowAddress window) text at.x at.y

foreign import showDefinitionImpl :: Int -> String -> Number -> Number -> Effect Unit
