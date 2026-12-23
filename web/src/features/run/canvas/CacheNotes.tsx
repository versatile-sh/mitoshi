import { plural } from '../../../lib/format'
import { usePrefs } from '../../../lib/prefs'
import { Icon } from '../../../ui'
import type { CacheCount } from './strip'
import './strip.css'

type NoteProps = {
  kind: 'miss' | 'hit'
  count: number
  at: CacheCount['first']
  nameOf: (job: number) => string
}

const several = { miss: 'cache misses', hit: 'cache hits' }

const Note = ({ kind, count, at, nameOf }: NoteProps) => {
  if (!at) return null
  const name = nameOf(at.job)
  return (
    <span
      className={`strip-note strip-cache is-${kind}`}
      data-job={at.job}
      data-piece={at.step}
      data-full={plural(count, `cache ${kind}`, several[kind])}
      data-note={count > 1 ? `Open the first one, in ${name}` : `Open its log in ${name}`}
    >
      <span className="strip-figure">
        <Icon name="bolt" size={12} />
        {count}
      </span>
      <span className="strip-word">{kind}</span>
    </span>
  )
}

export type CacheNotesProps = {
  caches: CacheCount
  nameOf: (job: number) => string
  /** Keeps the hits also while they are not coloured, where their room is there anyway. */
  always?: boolean
}

/** What the caches gave a job or a matrix, each as a small box that opens the log of the first: the misses, and the hits while the reader has them shown. */
export const CacheNotes = ({ caches, nameOf, always = false }: CacheNotesProps) => {
  const { cacheHits } = usePrefs()
  return (
    <>
      <Note kind="miss" count={caches.miss} at={caches.first} nameOf={nameOf} />
      {always || cacheHits === 'shown' ? (
        <Note kind="hit" count={caches.hit} at={caches.firstHit} nameOf={nameOf} />
      ) : null}
    </>
  )
}
