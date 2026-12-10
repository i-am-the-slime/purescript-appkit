-- | A native popover, NSPopover: a view of any kind (a web view, say) shown over a window with an
-- | arrow pointing at a rectangle in one of its views, in Liquid Glass on macOS 26. It closes on
-- | Esc or a click anywhere else, as macOS's own popovers do (the emoji picker's, Calendar's), and
-- | the window it points into gets the keyboard back then.
-- |
-- |     popover <- newPopover { content: card, whenClosed: log "closed" }
-- |     showPopover popover { anchor: page, at: { x: 120, y: 340, width: 16, height: 18 }, size: { width: 352, height: 200 }, edge: Below }
-- |     movePopover popover { x: 120, y: 290, width: 16, height: 18 }
-- |     resizePopover popover { width: 352, height: 260 }
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made; `whenClosed`
-- | runs holding the lock Aff fibers share, as a fiber's step would. Views are found by their
-- | address in memory: `webViewIn` finds a window's web view, such as a Wails window's.
module AppKit.Popover
  ( Popover
  , ViewAddress(..)
  , Rect
  , Size
  , Edge(..)
  , newPopover
  , showPopover
  , movePopover
  , resizePopover
  , closePopover
  , webViewIn
  ) where

import Prelude

import AppKit.Toolbar (WindowAddress(..))
import Data.Maybe (Maybe(..))
import Data.Newtype (class Newtype, un)
import Effect (Effect)

-- | An NSPopover and the view it shows.
foreign import data Popover :: Type

-- | Where an NSView is in memory, as the Objective-C runtime knows it.
newtype ViewAddress = ViewAddress Int

derive instance Newtype ViewAddress _
derive newtype instance Eq ViewAddress
derive newtype instance Show ViewAddress

-- | A rectangle in a view, in points from the view's top left, whichever way the view counts.
type Rect = { x :: Int, y :: Int, width :: Int, height :: Int }

type Size = { width :: Int, height :: Int }

-- | Which side of the rectangle the popover would rather open on; AppKit takes the other one when
-- | there is no room.
data Edge = Below | Above

derive instance Eq Edge

-- | A popover showing the view, not shown yet. It closes on its own (Esc, a click elsewhere) or by
-- | `closePopover`, and then calls `whenClosed`.
newPopover :: { content :: ViewAddress, whenClosed :: Effect Unit } -> Effect Popover
newPopover { content, whenClosed } = newPopoverImpl (un ViewAddress content) whenClosed

foreign import newPopoverImpl :: Int -> Effect Unit -> Effect Popover

-- | Shows the popover that big, its arrow at the rectangle in the anchor view, and gives it the
-- | keyboard. Shown already, it moves there.
showPopover :: Popover -> { anchor :: ViewAddress, at :: Rect, size :: Size, edge :: Edge } -> Effect Unit
showPopover popover { anchor, at, size, edge } = showPopoverImpl popover (un ViewAddress anchor) at.x at.y at.width at.height size.width size.height (edge == Below)

foreign import showPopoverImpl :: Popover -> Int -> Int -> Int -> Int -> Int -> Int -> Int -> Boolean -> Effect Unit

-- | Points the shown popover at another rectangle in its anchor view, as when what it points at
-- | scrolled.
movePopover :: Popover -> Rect -> Effect Unit
movePopover popover at = movePopoverImpl popover at.x at.y at.width at.height

foreign import movePopoverImpl :: Popover -> Int -> Int -> Int -> Int -> Effect Unit

resizePopover :: Popover -> Size -> Effect Unit
resizePopover popover size = resizePopoverImpl popover size.width size.height

foreign import resizePopoverImpl :: Popover -> Int -> Int -> Effect Unit

-- | Closes the popover, if it is shown, as Esc would.
closePopover :: Popover -> Effect Unit
closePopover = closePopoverImpl

foreign import closePopoverImpl :: Popover -> Effect Unit

-- | The window's web view (WKWebView), the first one in its views; none when it has none.
webViewIn :: WindowAddress -> Effect (Maybe ViewAddress)
webViewIn window = webViewInImpl (un WindowAddress window) <#> case _ of
  0 -> Nothing
  address -> Just (ViewAddress address)

foreign import webViewInImpl :: Int -> Effect Int
