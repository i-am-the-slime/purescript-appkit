-- | A native popover, NSPopover: a view of any kind (a web view, say) shown over a window with an
-- | arrow pointing at a rectangle in one of its views, in Liquid Glass on macOS 26. It closes on
-- | Esc or a click elsewhere in the window it points into, as macOS's own popovers do (Calendar's),
-- | and that window gets the keyboard back then. For a moment after it shows it stays, whatever
-- | AppKit thinks: the click that opened it is no click elsewhere.
-- |
-- |     popover <- newPopover { content: card, whenClosed: \how -> log ("closed " <> show how) }
-- |     showPopover popover { anchor: page, at: { x: 120, y: 340, width: 16, height: 18 }, size: { width: 352, height: 200 }, edge: Below }
-- |     movePopover popover { x: 120, y: 290, width: 16, height: 18 }
-- |     resizePopover popover { width: 352, height: 260 }
-- |
-- | A popover of native views is as high as they are, laid out by Auto Layout at its width, and
-- | fits them again when they changed:
-- |
-- |     popover <- newFittedPopover { content: column, focus: Just field, width: 352, whenClosed: \_ -> pure unit }
-- |     showFittedPopover popover { anchor: page, at: { x: 120, y: 340, width: 16, height: 18 }, edge: Below }
-- |     refitPopover popover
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
  , Closed(..)
  , newPopover
  , newFittedPopover
  , showFittedPopover
  , refitPopover
  , showPopover
  , movePopover
  , resizePopover
  , closePopover
  , webViewIn
  ) where

import Prelude

import AppKit.Toolbar (WindowAddress(..))
import Data.Maybe (Maybe(..), maybe)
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

-- | How the popover closed: by `closePopover`, or on its own (Esc, a click elsewhere).
data Closed = Asked | OnItsOwn

derive instance Eq Closed

instance Show Closed where
  show = case _ of
    Asked -> "Asked"
    OnItsOwn -> "OnItsOwn"

-- | A popover showing the view, not shown yet. It closes on its own (Esc, a click elsewhere) or by
-- | `closePopover`, and then calls `whenClosed` with how.
newPopover :: { content :: ViewAddress, whenClosed :: Closed -> Effect Unit } -> Effect Popover
newPopover { content, whenClosed } = newPopoverImpl (un ViewAddress content) (\asked -> whenClosed (if asked then Asked else OnItsOwn))

foreign import newPopoverImpl :: Int -> (Boolean -> Effect Unit) -> Effect Popover

-- | A popover showing the view, laid out by Auto Layout at that width and as high as it needs,
-- | not shown yet; once it shows, `focus` (else the view) gets the keyboard. It closes as
-- | `newPopover`'s does.
newFittedPopover :: { content :: ViewAddress, focus :: Maybe ViewAddress, width :: Int, whenClosed :: Closed -> Effect Unit } -> Effect Popover
newFittedPopover { content, focus, width, whenClosed } =
  newFittedPopoverImpl (un ViewAddress content) (maybe 0 (un ViewAddress) focus) width (\asked -> whenClosed (if asked then Asked else OnItsOwn))

foreign import newFittedPopoverImpl :: Int -> Int -> Int -> (Boolean -> Effect Unit) -> Effect Popover

-- | Shows a fitted popover as high as its view, its arrow at the rectangle in the anchor view.
showFittedPopover :: Popover -> { anchor :: ViewAddress, at :: Rect, edge :: Edge } -> Effect Unit
showFittedPopover popover { anchor, at, edge } = showFittedPopoverImpl popover (un ViewAddress anchor) at.x at.y at.width at.height (edge == Below)

foreign import showFittedPopoverImpl :: Popover -> Int -> Int -> Int -> Int -> Int -> Boolean -> Effect Unit

-- | A fitted popover is as high as its view again, after the view changed: animated, as macOS's
-- | popovers grow.
refitPopover :: Popover -> Effect Unit
refitPopover = refitPopoverImpl

foreign import refitPopoverImpl :: Popover -> Effect Unit

-- | Shows the popover that big, its arrow at the rectangle in the anchor view, and gives it the
-- | keyboard on the main thread's next turn, once it is up. Shown already, it moves there.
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
