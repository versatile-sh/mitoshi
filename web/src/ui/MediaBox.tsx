import { useState } from 'react'
import { Button } from './Button'
import './media.css'

export type MediaBoxProps = {
  kind: 'image' | 'video'
  src: string
  name: string
  controls?: boolean
}

const isLoaded = (el: HTMLImageElement | HTMLVideoElement): boolean =>
  el instanceof HTMLVideoElement ? el.readyState >= el.HAVE_METADATA : el.complete && el.naturalWidth > 0

/** One image or video inside a box that keeps its shape before, while and after the file loads; a file that fails says so and can be asked again. */
export const MediaBox = ({ kind, src, name, controls = false }: MediaBoxProps) => {
  const [state, setState] = useState<'loading' | 'ready' | 'failed'>('loading')
  const [turn, setTurn] = useState(0)
  const done = () => setState('ready')
  const failed = () => setState('failed')
  const seen = (el: HTMLImageElement | HTMLVideoElement | null) => {
    if (el && isLoaded(el)) done()
  }
  if (state === 'failed')
    return (
      <span className="media-box is-off">
        <span className="media-off">
          {name} could not be loaded. It may have expired, or too many files were asked at once.
        </span>
        {controls ? (
          <Button
            variant="secondary"
            icon="refresh"
            onClick={() => {
              setState('loading')
              setTurn(turn + 1)
            }}
          >
            Try again
          </Button>
        ) : null}
      </span>
    )
  return (
    <span className="media-box" data-state={state}>
      {kind === 'image' ? (
        <img
          key={turn}
          ref={seen}
          src={src}
          alt={name}
          loading="lazy"
          decoding="async"
          onLoad={done}
          onError={failed}
        />
      ) : (
        <video
          key={turn}
          ref={seen}
          src={src}
          aria-label={name}
          preload="metadata"
          muted
          playsInline
          controls={controls}
          onLoadedMetadata={done}
          onError={failed}
        />
      )}
    </span>
  )
}
