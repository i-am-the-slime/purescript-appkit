-- | AppKit's own controls for a form, as macOS's settings windows have them: a pop-up menu
-- | (NSPopUpButton), segments side by side (NSSegmentedControl), a field to type in
-- | (NSTextField), words (a label), and the form that holds them (NSGridView), its labels on the
-- | left, right-aligned, its controls on the right, in the system font with AppKit's spacing.
-- |
-- |     model <- popUpButton { choices: [ { caption: Caption "Opus", toolTip: ToolTip "" }, { caption: Caption "Haiku", toolTip: ToolTip "Fastest" } ], chosen: Just (ChoiceIndex 0) } \(ChoiceIndex index) -> log (show index)
-- |     thinking <- segmentedControl { choices: [ { caption: Caption "Low", toolTip: ToolTip "" }, { caption: Caption "High", toolTip: ToolTip "" } ], chosen: Nothing } \_ -> pure unit
-- |     form <- formGrid [ LabelledRow { label: Caption "Model:", control: model }, RowGap, LabelledRow { label: Caption "Thinking:", control: thinking } ]
-- |
-- | Every control is made on the main thread, as AppKit wants, from wherever it is asked for;
-- | what a control's choice does runs holding the lock Aff fibers share, as a fiber's step would.
-- | A form goes where a view goes: in a window by `AppKit.Window.showContent`.
module AppKit.Controls
  ( Caption(..)
  , ChoiceIndex(..)
  , Placeholder(..)
  , FieldText(..)
  , Choice
  , popUpButton
  , segmentedControl
  , textField
  , label
  , secondaryLabel
  , FormRow(..)
  , formGrid
  ) where

import Prelude

import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (ToolTip(..))
import Data.Maybe (Maybe, maybe)
import Data.Newtype (class Newtype, un)
import Effect (Effect)

-- | Words a control or a label shows: `Model:`.
newtype Caption = Caption String

derive instance Newtype Caption _
derive newtype instance Eq Caption
derive newtype instance Show Caption

-- | One of a control's choices, counted from 0 at the top or on the left.
newtype ChoiceIndex = ChoiceIndex Int

derive instance Newtype ChoiceIndex _
derive newtype instance Eq ChoiceIndex
derive newtype instance Ord ChoiceIndex
derive newtype instance Show ChoiceIndex

-- | What an empty field shows, greyed out: `bunx some-acp-agent`.
newtype Placeholder = Placeholder String

derive instance Newtype Placeholder _
derive newtype instance Eq Placeholder
derive newtype instance Show Placeholder

-- | What is typed in a field.
newtype FieldText = FieldText String

derive instance Newtype FieldText _
derive newtype instance Eq FieldText
derive newtype instance Show FieldText

-- | A choice's words, and what the pointer resting on it shows (nothing when empty).
type Choice = { caption :: Caption, toolTip :: ToolTip }

-- | A pop-up menu of the choices, the chosen one showing (or none yet). Choosing one shows it at
-- | once and calls back with it.
popUpButton :: { choices :: Array Choice, chosen :: Maybe ChoiceIndex } -> (ChoiceIndex -> Effect Unit) -> Effect ViewAddress
popUpButton { choices, chosen } whenChosen =
  newPopUpButtonImpl (choices <#> _.caption >>> un Caption) (choices <#> _.toolTip >>> un ToolTip) (indexOrNone chosen) (whenChosen <<< ChoiceIndex) <#> ViewAddress

foreign import newPopUpButtonImpl :: Array String -> Array String -> Int -> (Int -> Effect Unit) -> Effect Int

-- | The choices side by side, one of them chosen (or none yet). Choosing one shows it at once and
-- | calls back with it.
segmentedControl :: { choices :: Array Choice, chosen :: Maybe ChoiceIndex } -> (ChoiceIndex -> Effect Unit) -> Effect ViewAddress
segmentedControl { choices, chosen } whenChosen =
  newSegmentedControlImpl (choices <#> _.caption >>> un Caption) (choices <#> _.toolTip >>> un ToolTip) (indexOrNone chosen) (whenChosen <<< ChoiceIndex) <#> ViewAddress

foreign import newSegmentedControlImpl :: Array String -> Array String -> Int -> (Int -> Effect Unit) -> Effect Int

-- | A field to type in, holding the text. It calls back with what is typed when Mark presses ↵
-- | or leaves the field, as macOS's settings take a field's text.
textField :: { text :: FieldText, placeholder :: Placeholder } -> (FieldText -> Effect Unit) -> Effect ViewAddress
textField { text, placeholder } whenEntered =
  newTextFieldImpl (un FieldText text) (un Placeholder placeholder) (whenEntered <<< FieldText) <#> ViewAddress

foreign import newTextFieldImpl :: String -> String -> (String -> Effect Unit) -> Effect Int

-- | Words in the system font that Mark can select and copy but not change.
label :: Caption -> Effect ViewAddress
label caption = newLabelImpl (un Caption caption) false <#> ViewAddress

-- | Words below a control that say more about it, or what went wrong: small, in the secondary
-- | label colour, wrapped.
secondaryLabel :: Caption -> Effect ViewAddress
secondaryLabel caption = newLabelImpl (un Caption caption) true <#> ViewAddress

foreign import newLabelImpl :: String -> Boolean -> Effect Int

-- | A row of a form: a control with its label on the left, a view under the controls with no
-- | label, or space between two groups of rows.
data FormRow
  = LabelledRow { label :: Caption, control :: ViewAddress }
  | UnlabelledRow ViewAddress
  | RowGap

-- | The rows as a form: labels right-aligned in the left column, controls left-aligned in the
-- | right one, each row on its first baseline.
formGrid :: Array FormRow -> Effect ViewAddress
formGrid rows = newFormGridImpl (rows <#> kind) (rows <#> caption) (rows <#> view) <#> ViewAddress
  where
  kind = case _ of
    LabelledRow _ -> 0
    UnlabelledRow _ -> 1
    RowGap -> 2
  caption = case _ of
    LabelledRow row -> un Caption row.label
    _ -> ""
  view = case _ of
    LabelledRow row -> un ViewAddress row.control
    UnlabelledRow shown -> un ViewAddress shown
    RowGap -> 0

foreign import newFormGridImpl :: Array Int -> Array String -> Array Int -> Effect Int

indexOrNone :: Maybe ChoiceIndex -> Int
indexOrNone = maybe (-1) (un ChoiceIndex)
