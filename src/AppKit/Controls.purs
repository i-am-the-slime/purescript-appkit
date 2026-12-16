-- | AppKit's own controls for a form, as macOS's settings windows have them: a pop-up menu
-- | (NSPopUpButton), one of fonts each shown in itself, segments side by side (NSSegmentedControl), a field to type in
-- | (NSTextField), words (a label), and the form that holds them (NSGridView), its labels on the
-- | left, right-aligned, its controls on the right, in the system font with AppKit's spacing.
-- | Besides, for an inspector's rows: a switch (NSSwitch), a title renamed in place, and a small
-- | ring that fills as time passes; and a field to send a line from, as a sidebar's chat has.
-- |
-- |     on <- switchControl { on: true, toolTip: ToolTip "On" } \now -> log (show now)
-- |     name <- titleField { text: FieldText "Roter Faden", placeholder: Placeholder "Name" } \(FieldText typed) -> log typed
-- |     ask <- sendingField { placeholder: Placeholder "Tell the agent…" } \(FieldText typed) -> log typed
-- |     ring <- progressRing (ToolTip "Runs in 40 s")
-- |     setRing ring (FillingFor 40.0)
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
  , FontFamily(..)
  , FontChoice
  , fontPopUpButton
  , installedFontFamilies
  , segmentedControl
  , textField
  , sendingField
  , setFieldText
  , label
  , secondaryLabel
  , FormRow(..)
  , formGrid
  , switchControl
  , titleField
  , setEnabled
  , setToolTip
  , RingFill(..)
  , progressRing
  , setRing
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

-- | A font family installed on the Mac, by its name: `Avenir Next`.
newtype FontFamily = FontFamily String

derive instance Newtype FontFamily _
derive newtype instance Eq FontFamily
derive newtype instance Ord FontFamily
derive newtype instance Show FontFamily

-- | A font pop-up's choice: its words, and the family they are shown in (the system's font for
-- | none, or for a family of symbols, which would show no words).
type FontChoice = { caption :: Caption, shownIn :: Maybe FontFamily }

-- | A pop-up menu of fonts, each choice shown in its own family at the menu's size, the chosen one
-- | showing (or none yet). Choosing one shows it at once and calls back with it.
fontPopUpButton :: { choices :: Array FontChoice, chosen :: Maybe ChoiceIndex } -> (ChoiceIndex -> Effect Unit) -> Effect ViewAddress
fontPopUpButton { choices, chosen } whenChosen =
  newFontPopUpButtonImpl (choices <#> _.caption >>> un Caption) (choices <#> _.shownIn >>> maybe "" (un FontFamily)) (indexOrNone chosen) (whenChosen <<< ChoiceIndex) <#> ViewAddress

foreign import newFontPopUpButtonImpl :: Array String -> Array String -> Int -> (Int -> Effect Unit) -> Effect Int

-- | Every font family installed on the Mac, as NSFontManager knows them, in its order.
installedFontFamilies :: Effect (Array FontFamily)
installedFontFamilies = installedFontFamiliesImpl <#> map FontFamily

foreign import installedFontFamiliesImpl :: Effect (Array String)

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

-- | A field for one line to send, as a chat's is, in a rounded bezel: ↵ hands what is typed to
-- | the callback (emptying the field is the caller's, with `setFieldText`); leaving the field
-- | sends nothing and keeps what is typed.
sendingField :: { placeholder :: Placeholder } -> (FieldText -> Effect Unit) -> Effect ViewAddress
sendingField { placeholder } whenSent =
  newSendingFieldImpl (un Placeholder placeholder) (whenSent <<< FieldText) <#> ViewAddress

foreign import newSendingFieldImpl :: String -> (String -> Effect Unit) -> Effect Int

-- | Writes the text into a text, title or sending field; it isn't told as typed.
setFieldText :: ViewAddress -> FieldText -> Effect Unit
setFieldText field text = setFieldTextImpl (un ViewAddress field) (un FieldText text)

foreign import setFieldTextImpl :: Int -> String -> Effect Unit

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

-- | A switch, on or off. Flipping it shows it at once and calls back with whether it is on now.
switchControl :: { on :: Boolean, toolTip :: ToolTip } -> (Boolean -> Effect Unit) -> Effect ViewAddress
switchControl { on, toolTip } whenFlipped = newSwitchImpl on (un ToolTip toolTip) whenFlipped <#> ViewAddress

foreign import newSwitchImpl :: Boolean -> String -> (Boolean -> Effect Unit) -> Effect Int

-- | A title Mark renames in place: words in the semibold system font, without a border or ground,
-- | as narrow as its row lets it be. It calls back with what is typed when Mark presses ↵ or
-- | leaves it.
titleField :: { text :: FieldText, placeholder :: Placeholder } -> (FieldText -> Effect Unit) -> Effect ViewAddress
titleField { text, placeholder } whenEntered =
  newTitleFieldImpl (un FieldText text) (un Placeholder placeholder) (whenEntered <<< FieldText) <#> ViewAddress

foreign import newTitleFieldImpl :: String -> String -> (String -> Effect Unit) -> Effect Int

-- | The control can be used, or is greyed out and can't.
setEnabled :: ViewAddress -> Boolean -> Effect Unit
setEnabled view enabled = setEnabledImpl (un ViewAddress view) enabled

foreign import setEnabledImpl :: Int -> Boolean -> Effect Unit

-- | What the pointer resting on the view shows from now on.
setToolTip :: ViewAddress -> ToolTip -> Effect Unit
setToolTip view toolTip = setToolTipImpl (un ViewAddress view) (un ToolTip toolTip)

foreign import setToolTipImpl :: Int -> String -> Effect Unit

-- | How a ring fills: from empty to full, evenly, over so many seconds; or calmly, from where it
-- | stands, to full or to empty.
data RingFill = FillingFor Number | Full | Empty

derive instance Eq RingFill

instance Show RingFill where
  show = case _ of
    FillingFor seconds -> "(FillingFor " <> show seconds <> ")"
    Full -> "Full"
    Empty -> "Empty"

-- | A small ring, 14 points across, empty: a track in the separator colour and its fill in the
-- | secondary label colour, from the top, clockwise; light or dark as the window is.
progressRing :: ToolTip -> Effect ViewAddress
progressRing toolTip = newRingImpl (un ToolTip toolTip) <#> ViewAddress

foreign import newRingImpl :: String -> Effect Int

-- | The ring fills, by Core Animation: nothing ticks meanwhile.
setRing :: ViewAddress -> RingFill -> Effect Unit
setRing view = case _ of
  FillingFor seconds -> setRingImpl (un ViewAddress view) seconds false
  Full -> setRingImpl (un ViewAddress view) 0.0 true
  Empty -> setRingImpl (un ViewAddress view) 0.0 false

foreign import setRingImpl :: Int -> Number -> Boolean -> Effect Unit
