-- | Words in AppKit's own text views: a headline, a block of text Mark can select and copy but not
-- | change (Markdown shown as AppKit reads it, `NSAttributedString(markdown:)`), a small symbol,
-- | and a field to write a message in (an NSTextView) where ↵ sends, ⇧↵ starts a new line, ⌘↵
-- | sends too, told apart, and Esc is the field's to hand on. None of them paints a ground of its
-- | own.
-- |
-- |     title <- headline { caption: Caption "On the cursor", width: Points 260 }
-- |     said <- textBlock { prose: Markdown "Three **rewrites**.", tone: Primary, width: Points 320 }
-- |     setProse said (Markdown "Three **rewrites**, and one more.")
-- |     field <- messageField { placeholder: Placeholder "Follow-up …", width: Points 320, minLines: 1, maxLines: 5 }
-- |       { submitted: \how (FieldText typed) -> log (show how <> typed), escaped: log "esc", resized: pure unit }
-- |     giveKeyboard field
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made; what a field
-- | hears runs holding the lock Aff fibers share, as a fiber's step would.
module AppKit.Text
  ( Prose(..)
  , Tone(..)
  , Submission(..)
  , headline
  , textBlock
  , setProse
  , symbolImage
  , messageField
  , textEditor
  , messageText
  , setMessageText
  , giveKeyboard
  ) where

import Prelude

import AppKit.Controls (Caption(..), FieldText(..), Placeholder(..))
import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (SymbolName(..), ToolTip(..))
import AppKit.Window (Points(..))
import Data.Newtype (un)
import Effect (Effect)

-- | Words as they are, or Markdown: its emphasis, code and links shown, its lines kept.
data Prose = Plain String | Markdown String

derive instance Eq Prose

instance Show Prose where
  show = case _ of
    Plain words -> "(Plain " <> show words <> ")"
    Markdown words -> "(Markdown " <> show words <> ")"

-- | In the label colour, or in the secondary one, for what is said less loudly.
data Tone = Primary | Secondary

derive instance Eq Tone

-- | How a message was sent: by ↵, or by ⌘↵.
data Submission = ByReturn | ByCommandReturn

derive instance Eq Submission

instance Show Submission where
  show = case _ of
    ByReturn -> "ByReturn"
    ByCommandReturn -> "ByCommandReturn"

-- | The words in the system font, semibold, wrapped at `width`.
headline :: { caption :: Caption, width :: Points } -> Effect ViewAddress
headline { caption, width } = newHeadlineImpl (un Caption caption) (un Points width) <#> ViewAddress

foreign import newHeadlineImpl :: String -> Int -> Effect Int

-- | The words in the system font, wrapped at `width`, selectable, links clickable.
textBlock :: { prose :: Prose, tone :: Tone, width :: Points } -> Effect ViewAddress
textBlock { prose, tone, width } = newTextBlockImpl (proseText prose) (isMarkdown prose) (tone == Secondary) (un Points width) <#> ViewAddress

foreign import newTextBlockImpl :: String -> Boolean -> Boolean -> Int -> Effect Int

-- | The text block shows these words instead, in its tone, as they come in.
setProse :: ViewAddress -> Prose -> Effect Unit
setProse block prose = setProseImpl (un ViewAddress block) (proseText prose) (isMarkdown prose)

foreign import setProseImpl :: Int -> String -> Boolean -> Effect Unit

-- | An SF Symbol in the secondary label colour, its tool tip saying what it means.
symbolImage :: { symbol :: SymbolName, toolTip :: ToolTip } -> Effect ViewAddress
symbolImage { symbol, toolTip } = newSymbolImageImpl (un SymbolName symbol) (un ToolTip toolTip) <#> ViewAddress

foreign import newSymbolImageImpl :: String -> String -> Effect Int

-- | A field to write a message in, `width` wide, `minLines` high at first and growing up to
-- | `maxLines` (then it scrolls), telling `resized` when it grew or shrank. ↵ and ⌘↵ hand what
-- | is written to `submitted` (the field keeps it: emptying it is the caller's), ⇧↵ starts a new
-- | line, Esc goes to `escaped`; while an input method composes, keys are its own.
messageField
  :: { placeholder :: Placeholder, width :: Points, minLines :: Int, maxLines :: Int }
  -> { submitted :: Submission -> FieldText -> Effect Unit, escaped :: Effect Unit, resized :: Effect Unit }
  -> Effect ViewAddress
messageField { placeholder, width, minLines, maxLines } { submitted, escaped, resized } =
  newMessageFieldImpl (un Placeholder placeholder) (un Points width) minLines maxLines (\command typed -> submitted (if command then ByCommandReturn else ByReturn) (FieldText typed)) escaped resized <#> ViewAddress

foreign import newMessageFieldImpl :: String -> Int -> Int -> Int -> (Boolean -> String -> Effect Unit) -> Effect Unit -> Effect Unit -> Effect Int

-- | A field to write prose in, holding the text, an NSTextView in a bezel as AppKit's own forms
-- | have it: `width` wide, `minLines` high at first and growing up to `maxLines` (then it scrolls),
-- | telling `resized` when it grew or shrank. ↵ starts a new line; every change is told to
-- | `changed` with all that is written, and leaving it (Esc, a click elsewhere) to `ended`.
-- | `messageText` and `setMessageText` read and write it too; what they write is not told.
textEditor
  :: { text :: FieldText, placeholder :: Placeholder, width :: Points, minLines :: Int, maxLines :: Int }
  -> { changed :: FieldText -> Effect Unit, ended :: Effect Unit, resized :: Effect Unit }
  -> Effect ViewAddress
textEditor { text, placeholder, width, minLines, maxLines } { changed, ended, resized } =
  newTextEditorImpl (un FieldText text) (un Placeholder placeholder) (un Points width) minLines maxLines (changed <<< FieldText) ended resized <#> ViewAddress

foreign import newTextEditorImpl :: String -> String -> Int -> Int -> Int -> (String -> Effect Unit) -> Effect Unit -> Effect Unit -> Effect Int

-- | What is written in the message field now.
messageText :: ViewAddress -> Effect FieldText
messageText field = messageTextImpl (un ViewAddress field) <#> FieldText

foreign import messageTextImpl :: Int -> Effect String

setMessageText :: ViewAddress -> FieldText -> Effect Unit
setMessageText field text = setMessageTextImpl (un ViewAddress field) (un FieldText text)

foreign import setMessageTextImpl :: Int -> String -> Effect Unit

-- | Keys go to the view (into a message field's text), once it is in a window.
giveKeyboard :: ViewAddress -> Effect Unit
giveKeyboard view = giveKeyboardImpl (un ViewAddress view)

foreign import giveKeyboardImpl :: Int -> Effect Unit

proseText :: Prose -> String
proseText = case _ of
  Plain words -> words
  Markdown words -> words

isMarkdown :: Prose -> Boolean
isMarkdown = case _ of
  Plain _ -> false
  Markdown _ -> true
