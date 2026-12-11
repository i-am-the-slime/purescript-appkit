-- | Views laid out by AppKit's own stack view, NSStackView, with Auto Layout: a column of views
-- | each as wide as the column, a row with views on the left and on the right, and a column that
-- | scrolls once it is higher than it may be. Nothing paints a ground of its own, so what is
-- | behind shows through (a popover's Liquid Glass).
-- |
-- |     title <- label (Caption "On the cursor")
-- |     row <- stackRow { leading: [ title ], trailing: [ done ] }
-- |     said <- scrollingColumn { maxHeight: Points 480, spacing: Points 8, views: [ reply ] }
-- |     card <- stackColumn { insets: Points 16, spacing: Points 10, views: [ row, said ] }
-- |     setColumnViews card [ row ]
-- |
-- | Every call runs on the main thread, as AppKit wants, from wherever it is made.
module AppKit.Stack
  ( stackColumn
  , stackRow
  , scrollingColumn
  , scrollingPane
  , setColumnViews
  , scrollToEnd
  ) where

import Prelude

import AppKit.Popover (ViewAddress(..))
import AppKit.Window (Points(..))
import Data.Newtype (un)
import Effect (Effect)

-- | The views one under the other, each as wide as the column within its insets, the space
-- | between them `spacing`.
stackColumn :: { insets :: Points, spacing :: Points, views :: Array ViewAddress } -> Effect ViewAddress
stackColumn { insets, spacing, views } = newColumnImpl (un Points insets) (un Points spacing) (views <#> un ViewAddress) <#> ViewAddress

foreign import newColumnImpl :: Int -> Int -> Array Int -> Effect Int

-- | The column shows these views instead of the ones it showed.
setColumnViews :: ViewAddress -> Array ViewAddress -> Effect Unit
setColumnViews column views = setColumnViewsImpl (un ViewAddress column) (views <#> un ViewAddress)

foreign import setColumnViewsImpl :: Int -> Array Int -> Effect Unit

-- | A row: the `leading` views from its left edge, the `trailing` ones up to its right edge,
-- | centred on one line, eight points apart.
stackRow :: { leading :: Array ViewAddress, trailing :: Array ViewAddress } -> Effect ViewAddress
stackRow { leading, trailing } = newRowImpl (leading <#> un ViewAddress) (trailing <#> un ViewAddress) <#> ViewAddress

foreign import newRowImpl :: Array Int -> Array Int -> Effect Int

-- | A column without insets that is as high as its views, up to `maxHeight`; higher, it scrolls,
-- | its scroller shown only while it scrolls.
scrollingColumn :: { maxHeight :: Points, spacing :: Points, views :: Array ViewAddress } -> Effect ViewAddress
scrollingColumn { maxHeight, spacing, views } = newScrollingColumnImpl (un Points maxHeight) (un Points spacing) (views <#> un ViewAddress) <#> ViewAddress

foreign import newScrollingColumnImpl :: Int -> Int -> Array Int -> Effect Int

-- | The view at the top of a pane that fills what it is put in (a split view's inspector), as wide
-- | as the pane; higher than the pane, it scrolls, its scroller shown only while it scrolls.
scrollingPane :: ViewAddress -> Effect ViewAddress
scrollingPane shown = newScrollingPaneImpl (un ViewAddress shown) <#> ViewAddress

foreign import newScrollingPaneImpl :: Int -> Effect Int

-- | A scrolling column shows its end, where the latest is.
scrollToEnd :: ViewAddress -> Effect Unit
scrollToEnd scrolling = scrollToEndImpl (un ViewAddress scrolling)

foreign import scrollToEndImpl :: Int -> Effect Unit
