import { useState } from 'react'
import { Button } from './Button'
import { capped } from './capped'
import { Icon } from './Icon'
import { MediaBox } from './MediaBox'
import { MediaDialog } from './MediaDialog'
import { ownName } from './mediaName'
import './media.css'

export type MediaItem = {
  id: string
  kind: 'image' | 'video'
  name: string
  src: string
  off?: string
}

export type MediaViewerProps = { label: string; items: MediaItem[] }

type Titled = MediaItem & { what: string; own: string; title: string }

const kindLabel = { image: 'Screenshot', video: 'Video' } as const

/** Gives each item a title said once: its kind with its own name, or a number when several of a kind have no name of their own. */
const titled = (items: readonly MediaItem[]): Titled[] => {
  const bare = items.map((i) => ownName(kindLabel[i.kind], i.name) === '')
  return items.map((i, at) => {
    const kind = kindLabel[i.kind]
    const own = bare[at] ? '' : i.name
    const alike = items.filter((x, n) => bare[n] && x.kind === i.kind).length
    const place = items.slice(0, at + 1).filter((x, n) => bare[n] && x.kind === i.kind).length
    const what = bare[at] && alike > 1 ? `${kind} ${place}` : kind
    return { ...i, what, own, title: own || what }
  })
}

const Name = ({ item }: { item: Titled }) => (
  <span className="media-name">
    <Icon name={item.kind === 'video' ? 'play' : 'image'} size={14} />
    <span>{item.what}</span>
    {item.own ? <span className="clip muted">{item.own}</span> : null}
  </span>
)

/** The screenshots and videos of a test: the first screenshot large, the others as rows with a small picture. Each opens in a dialog at the end of the page; an item that cannot be shown says why in its row. */
export const MediaViewer = ({ label, items }: MediaViewerProps) => {
  const [open, setOpen] = useState<string | null>()
  const [all, setAll] = useState(false)
  const every = titled(items)
  const visible = every.filter((i) => i.off === undefined)
  const lead = visible.find((i) => i.kind === 'image') ?? visible[0]
  const rest = every.filter((i) => i !== lead)
  const { rows, hidden } = capped(rest, all ? rest.length : undefined)
  return (
    <>
      <ul className="media-set" aria-label={label}>
        {[...(lead ? [lead] : []), ...rows].map((i) => (
          <li key={i.id}>
            {i.off === undefined ? (
              <button
                type="button"
                className={i === lead ? 'media-open' : 'media-open is-row'}
                aria-haspopup="dialog"
                onClick={() => setOpen(i.id)}
              >
                <MediaBox kind={i.kind} src={i.src} name={i.title} />
                <Name item={i} />
              </button>
            ) : (
              <span className="media-open is-off">
                <Name item={i} />
                <span className="media-off">{i.off}</span>
              </span>
            )}
          </li>
        ))}
      </ul>
      {hidden > 0 ? (
        <Button variant="ghost" className="media-more" onClick={() => setAll(true)}>
          Show {hidden} more
        </Button>
      ) : null}
      {open === undefined ? null : (
        <MediaDialog
          label={label}
          items={lead ? [lead, ...rest.filter((i) => i.off === undefined)] : []}
          open={open}
          onOpen={setOpen}
        />
      )}
    </>
  )
}
