import { useRef, useState, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import { Button, LinkButton } from './Button'
import { Dialog } from './Dialog'
import { MediaBox } from './MediaBox'
import './media.css'

export type MediaDialogItem = {
  id: string
  kind: 'image' | 'video'
  name: string
  title: string
  src: string
}

export type MediaDialogProps = {
  label: string
  items: readonly MediaDialogItem[]
  open: string | null
  onOpen: (id: string | null) => void
}

const STEP = 60
const PAN: Record<string, readonly [x: number, y: number]> = {
  ArrowRight: [1, 0],
  ArrowLeft: [-1, 0],
  ArrowDown: [0, 1],
  ArrowUp: [0, -1],
  PageDown: [0, 8],
  PageUp: [0, -8],
}
const TURN: Record<string, 1 | -1> = { ArrowRight: 1, ArrowLeft: -1 }

/** One screenshot or video in a dialog as large as the window, with the ones beside it a key or a button away. An image fits the room it has, or shows at its actual size, and then the arrow keys scroll it. */
export const MediaDialog = ({ label, items, open, onOpen }: MediaDialogProps) => {
  const [actual, setActual] = useState(false)
  const box = useRef<HTMLSpanElement>(null)
  const at = items.findIndex((i) => i.id === open)
  const item = items[at]
  const zoomed = actual && item?.kind === 'image'
  const turn = (by: number) => {
    const next = items[(at + by + items.length) % items.length]
    if (next) onOpen(next.id)
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.target instanceof HTMLVideoElement || !item) return
    const pan = zoomed ? PAN[e.key] : undefined
    if (pan && e.target === box.current) return
    const by = zoomed || items.length < 2 ? undefined : TURN[e.key]
    if (!pan && by === undefined) return
    e.preventDefault()
    if (pan) box.current?.scrollBy({ left: pan[0] * STEP, top: pan[1] * STEP })
    else if (by !== undefined) turn(by)
  }
  return createPortal(
    <div onKeyDown={onKeyDown}>
      <Dialog open={item !== undefined} onClose={() => onOpen(null)} title={item?.title ?? label} size="full">
        {item ? (
          <div className="media-stage">
            <MediaBox
              key={item.id}
              ref={box}
              kind={item.kind}
              src={item.src}
              name={item.title}
              actual={zoomed}
              controls
            />
            <div className="media-bar">
              <span className="media-bar-part">
                {items.length > 1 ? (
                  <>
                    <Button variant="secondary" icon="arrow-left" onClick={() => turn(-1)}>
                      Previous
                    </Button>
                    <Button variant="secondary" icon="arrow-right" onClick={() => turn(1)}>
                      Next
                    </Button>
                    <span className="muted mono" role="status">
                      {at + 1} of {items.length}
                    </span>
                  </>
                ) : null}
              </span>
              <span className="media-bar-part">
                {item.kind === 'image' ? (
                  <Button variant="secondary" aria-pressed={actual} onClick={() => setActual(!actual)}>
                    Actual size
                  </Button>
                ) : null}
                <LinkButton href={item.src} icon="download" download={item.name}>
                  Download
                </LinkButton>
              </span>
            </div>
          </div>
        ) : null}
      </Dialog>
    </div>,
    document.body,
  )
}
