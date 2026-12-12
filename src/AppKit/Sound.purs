-- | Sound the Mac plays, NSSound: MP3, AAC, WAV or AIFF, from the bytes it is in, without a file.
-- |
-- |     soundOf mp3 >>= traverse_ \sound -> do
-- |       playSound sound
-- |       stillPlaying <- soundIsPlaying sound
-- |       when stillPlaying (stopSound sound)
module AppKit.Sound
  ( Sound
  , soundOf
  , playSound
  , stopSound
  , soundIsPlaying
  ) where

import Prelude

import Data.Maybe (Maybe(..))
import Effect (Effect)
import Go.Bytes (Bytes)

-- | A sound, ready to play. Kept as long as it is reachable; let go of, it is stopped and freed.
foreign import data Sound :: Type

-- | The sound in the bytes, or `Nothing` when the Mac can't read them as sound.
soundOf :: Bytes -> Effect (Maybe Sound)
soundOf = soundOfImpl Nothing Just

foreign import soundOfImpl :: forall r. r -> (Sound -> r) -> Bytes -> Effect r

-- | Starts playing it, from the start, and goes on at once; it plays to its end by itself.
playSound :: Sound -> Effect Unit
playSound = playSoundImpl

foreign import playSoundImpl :: Sound -> Effect Unit

-- | Stops it, if it plays.
stopSound :: Sound -> Effect Unit
stopSound = stopSoundImpl

foreign import stopSoundImpl :: Sound -> Effect Unit

-- | Whether it is playing now: not before `playSound`, after `stopSound`, or once it ended.
soundIsPlaying :: Sound -> Effect Boolean
soundIsPlaying = soundIsPlayingImpl

foreign import soundIsPlayingImpl :: Sound -> Effect Boolean
