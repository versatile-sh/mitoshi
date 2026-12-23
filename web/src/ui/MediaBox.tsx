import { useState, type CSSProperties, type Ref } from 'react'
import { Button } from './Button'
import type { Cut, Size } from './composite'
import './media.css'

export type MediaBoxProps = {
  kind: 'image' | 'video'
  src: string
  name: string
  controls?: boolean
  actual?: boolean
  veiled?: boolean
  cut?: { part: Cut; file: Size }
  onSize?: (size: Size | null) => void
  ref?: Ref<HTMLSpanElement>
}

const isLoaded = (el: HTMLImageElement | HTMLVideoElement): boolean =>
  el instanceof HTMLVideoElement ? el.readyState >= el.HAVE_METADATA : el.complete && el.naturalWidth > 0

const share = (n: number, of: number): string => `${(100 * n) / of}%`

const windowStyle = ({
  part,
  file,
}: {
  part: Cut
  file: Size
}): Record<'frame' | 'image', CSSProperties> => ({
  frame: { ['--shape' as string]: part.width / part.height },
  image: {
    insetInlineStart: share(-part.x, part.width),
    insetBlockStart: share(-part.y, part.height),
    inlineSize: share(file.width, part.width),
    blockSize: share(file.height, part.height),
  },
})

/** One image or video inside a box that keeps its shape before, while and after the file loads; `actual` shows an image pixel for pixel and scrolls it inside the box, `cut` shows one window of it, `veiled` loads it without showing it, and a file that fails says so and can be asked again. */
export const MediaBox = ({
  kind,
  src,
  name,
  controls = false,
  actual = false,
  veiled = false,
  cut,
  onSize,
  ref,
}: MediaBoxProps) => {
  const [state, setState] = useState<'loading' | 'ready' | 'failed'>('loading')
  const [turn, setTurn] = useState(0)
  const done = (el: HTMLImageElement | HTMLVideoElement) => {
    setState('ready')
    if (el instanceof HTMLImageElement) onSize?.({ width: el.naturalWidth, height: el.naturalHeight })
  }
  const failed = () => {
    setState('failed')
    onSize?.(null)
  }
  const seen = (el: HTMLImageElement | HTMLVideoElement | null) => {
    if (el && isLoaded(el)) done(el)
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
  const styles = cut ? windowStyle(cut) : null
  const image = (
    <img
      key={turn}
      ref={seen}
      src={src}
      alt={name}
      loading="lazy"
      decoding="async"
      onLoad={(e) => done(e.currentTarget)}
      onError={failed}
      {...(styles ? { style: styles.image } : {})}
    />
  )
  return (
    <span
      className={actual ? 'media-box is-actual' : styles ? 'media-box is-cut' : 'media-box'}
      data-state={veiled ? 'loading' : state}
      ref={ref}
      {...(actual ? { role: 'region', tabIndex: 0, 'aria-label': `${name} at its actual size` } : {})}
    >
      {kind === 'image' ? (
        styles ? (
          <span className="media-cut" style={styles.frame}>
            {image}
          </span>
        ) : (
          image
        )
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
          onLoadedMetadata={(e) => done(e.currentTarget)}
          onError={failed}
        />
      )}
    </span>
  )
}
