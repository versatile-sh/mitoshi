import { useState, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import { Button, LinkButton } from './Button'
import { Dialog } from './Dialog'
import { Icon } from './Icon'
import { MediaBox } from './MediaBox'
import './media.css'

export type MediaItem = {
  id: string
  kind: 'image' | 'video'
  name: string
  src: string
  off?: string
}

export type MediaViewerProps = { label: string; items: MediaItem[] }

const kindLabel = { image: 'Screenshot', video: 'Video' } as const

const Name = ({ item: { kind, name } }: { item: MediaItem }) => (
  <span className="media-name">
    <Icon name={kind === 'video' ? 'play' : 'image'} size={14} />
    <span>{kindLabel[kind]}</span>
    <span className="clip muted">{name}</span>
  </span>
)

/** The screenshots and videos of a test as equal boxes; one opens in a dialog at the end of the page where the arrow keys move to the next. An item that cannot be shown keeps its box and says why. */
export const MediaViewer = ({ label, items }: MediaViewerProps) => {
  const [open, setOpen] = useState<string | null>()
  const shown = items.filter((i) => i.off === undefined)
  const at = shown.findIndex((i) => i.id === open)
  const item = shown[at]
  const move = (by: number) => {
    const next = shown[(at + by + shown.length) % shown.length]
    if (next) setOpen(next.id)
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.target instanceof HTMLVideoElement || at < 0 || shown.length < 2) return
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
    e.preventDefault()
    move(e.key === 'ArrowRight' ? 1 : -1)
  }
  return (
    <>
      <ul className="media-grid" aria-label={label}>
        {items.map((i) => (
          <li key={i.id} className="media-item">
            {i.off === undefined ? (
              <button
                type="button"
                className="media-open"
                aria-haspopup="dialog"
                onClick={() => setOpen(i.id)}
              >
                <MediaBox kind={i.kind} src={i.src} name={i.name} />
                <Name item={i} />
              </button>
            ) : (
              <span className="media-open is-off">
                <span className="media-box is-off">
                  <span className="media-off">{i.off}</span>
                </span>
                <Name item={i} />
              </span>
            )}
          </li>
        ))}
      </ul>
      {open === undefined
        ? null
        : createPortal(
            <div onKeyDown={onKeyDown}>
              <Dialog
                open={item !== undefined}
                onClose={() => setOpen(null)}
                title={item?.name ?? label}
                size="lg"
              >
                {item ? (
                  <div className="media-stage">
                    <MediaBox key={item.id} kind={item.kind} src={item.src} name={item.name} controls />
                    <div className="media-bar">
                      {shown.length > 1 ? (
                        <>
                          <Button variant="secondary" icon="arrow-left" onClick={() => move(-1)}>
                            Previous
                          </Button>
                          <Button variant="secondary" icon="arrow-right" onClick={() => move(1)}>
                            Next
                          </Button>
                          <span className="muted mono" role="status">
                            {at + 1} of {shown.length}
                          </span>
                        </>
                      ) : null}
                      <LinkButton href={item.src} icon="download" download={item.name}>
                        Download
                      </LinkButton>
                    </div>
                  </div>
                ) : null}
              </Dialog>
            </div>,
            document.body,
          )}
    </>
  )
}
