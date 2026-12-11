-- | A native outline, NSOutlineView, in source-list style: a sidebar's list as in Finder and
-- | Notes, rows with an SF Symbol and a title, groups that expand and collapse, a right-click menu,
-- | and titles edited in place as Finder renames.
-- |
-- |     outline <- newOutline
-- |       { autosaveName: AutosaveName "documents"
-- |       , menu: [ Command (CommandLabel "Open"), Separator, Command (CommandLabel "Move to Trash") ]
-- |       , whenChosen: \id -> log ("open " <> show id)
-- |       , whenCommand: \command id -> log (show command <> " on " <> show id)
-- |       , whenRenamed: \id title -> log (show id <> " is now " <> title)
-- |       }
-- |     showRows outline
-- |       [ Group { id: RowId "talks", title: "talks", symbol: SymbolName "folder", children: [ Leaf { id: RowId "talks/one.md", title: "One", symbol: SymbolName "doc.text" } ] } ]
-- |     selectRow outline (Just (RowId "talks/one.md"))
-- |     editTitle outline (RowId "talks/one.md")
-- |
-- | Only leaves are chosen, renamed and offered the menu; a click on a group expands or collapses
-- | it. Every call runs on the main thread, as AppKit wants, from wherever it is made; what Mark
-- | does runs holding the lock Aff fibers share, as a fiber's step would.
module AppKit.OutlineView
  ( Outline
  , RowId(..)
  , AutosaveName(..)
  , CommandLabel(..)
  , Row(..)
  , MenuEntry(..)
  , FlatRow
  , newOutline
  , outlineScrollView
  , showRows
  , selectRow
  , editTitle
  , flatRows
  , commandAt
  ) where

import Prelude

import AppKit.Popover (ViewAddress(..))
import AppKit.Toolbar (SymbolName(..))
import Data.Array as Array
import Data.Foldable (for_)
import Data.Maybe (Maybe(..), maybe)
import Data.Newtype (class Newtype, un)
import Effect (Effect)
import Effect.Uncurried (EffectFn2, mkEffectFn2)

-- | An NSOutlineView in its scroll view, and the rows it shows.
foreign import data Outline :: Type

-- | What a row is known by, in what Mark's choices say: unique in the outline.
newtype RowId = RowId String

derive instance Newtype RowId _
derive newtype instance Eq RowId
derive newtype instance Ord RowId
derive newtype instance Show RowId

-- | Under what name AppKit keeps which groups were expanded, for the next start.
newtype AutosaveName = AutosaveName String

derive instance Newtype AutosaveName _
derive newtype instance Eq AutosaveName
derive newtype instance Show AutosaveName

-- | What a command of the right-click menu says: `Rename…`.
newtype CommandLabel = CommandLabel String

derive instance Newtype CommandLabel _
derive newtype instance Eq CommandLabel
derive newtype instance Show CommandLabel

-- | A row: a group with the rows in it, or a leaf.
data Row
  = Group { id :: RowId, title :: String, symbol :: SymbolName, children :: Array Row }
  | Leaf { id :: RowId, title :: String, symbol :: SymbolName }

derive instance Eq Row

instance Show Row where
  show = case _ of
    Group group -> "(Group " <> show group.id <> " " <> show group.title <> " " <> show group.children <> ")"
    Leaf leaf -> "(Leaf " <> show leaf.id <> " " <> show leaf.title <> ")"

-- | What the right-click menu on a leaf holds, from the top.
data MenuEntry = Command CommandLabel | Separator

derive instance Eq MenuEntry

-- | An outline, not in a window yet: `outlineScrollView` is the view to put there. A leaf chosen
-- | (clicked, or reached with the arrow keys) calls `whenChosen`; a command of the menu,
-- | `whenCommand` with the command's label; a title edited and changed, `whenRenamed` with what
-- | Mark typed. Esc leaves the title as it was and says nothing.
newOutline
  :: { autosaveName :: AutosaveName
     , menu :: Array MenuEntry
     , whenChosen :: RowId -> Effect Unit
     , whenCommand :: CommandLabel -> RowId -> Effect Unit
     , whenRenamed :: RowId -> String -> Effect Unit
     }
  -> Effect Outline
newOutline { autosaveName, menu, whenChosen, whenCommand, whenRenamed } =
  newOutlineImpl (un AutosaveName autosaveName) (menu <#> labelOf) (whenChosen <<< RowId) (mkEffectFn2 commanded) (mkEffectFn2 renamed)
  where
  labelOf = case _ of
    Command (CommandLabel label) -> label
    Separator -> ""
  commanded id index = for_ (commandAt menu index) \label -> whenCommand label (RowId id)
  renamed id title = whenRenamed (RowId id) title

foreign import newOutlineImpl :: String -> Array String -> (String -> Effect Unit) -> EffectFn2 String Int Unit -> EffectFn2 String String Unit -> Effect Outline

-- | The command at that place in the menu: none for a separator or a place the menu doesn't have.
commandAt :: Array MenuEntry -> Int -> Maybe CommandLabel
commandAt menu index = Array.index menu index >>= case _ of
  Command label -> Just label
  Separator -> Nothing

-- | The scroll view the outline is in: what goes into a window or a split view's sidebar.
outlineScrollView :: Outline -> ViewAddress
outlineScrollView outline = ViewAddress (scrollViewOfImpl outline)

foreign import scrollViewOfImpl :: Outline -> Int

-- | Shows these rows in place of those before; groups that were expanded and are there still stay
-- | expanded, the selected row stays selected. The first time, the groups expanded when the app
-- | last ran are expanded again.
showRows :: Outline -> Array Row -> Effect Unit
showRows outline rows = do
  let flat = flatRows rows
  showRowsImpl outline (flat <#> _.id >>> un RowId) (flat <#> _.parent >>> maybe "" (un RowId)) (flat <#> _.title) (flat <#> _.symbol >>> un SymbolName) (flat <#> _.group)

foreign import showRowsImpl :: Outline -> Array String -> Array String -> Array String -> Array String -> Array Boolean -> Effect Unit

-- | A row as the outline is told it: every row after its parent.
type FlatRow = { id :: RowId, parent :: Maybe RowId, title :: String, symbol :: SymbolName, group :: Boolean }

-- | The rows from the top, depth first: a parent before what is in it.
flatRows :: Array Row -> Array FlatRow
flatRows = Array.concatMap (flatten Nothing)
  where
  flatten parent = case _ of
    Leaf leaf -> [ { id: leaf.id, parent, title: leaf.title, symbol: leaf.symbol, group: false } ]
    Group group -> [ { id: group.id, parent, title: group.title, symbol: group.symbol, group: true } ] <> Array.concatMap (flatten (Just group.id)) group.children

-- | Selects the row, the groups it is in expanded, scrolled into sight; nothing selected for
-- | `Nothing` or a row the outline doesn't show. Mark didn't choose it: `whenChosen` stays quiet.
selectRow :: Outline -> Maybe RowId -> Effect Unit
selectRow outline id = selectRowImpl outline (maybe "" (un RowId) id)

foreign import selectRowImpl :: Outline -> String -> Effect Unit

-- | Makes the row's title a field with all of it selected, as Finder's Rename does: ↵ or a click
-- | elsewhere is done (`whenRenamed`, when it changed), Esc leaves it as it was.
editTitle :: Outline -> RowId -> Effect Unit
editTitle outline id = editTitleImpl outline (un RowId id)

foreign import editTitleImpl :: Outline -> String -> Effect Unit
