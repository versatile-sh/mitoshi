import { plural } from '../../../lib/format'
import { Icon } from '../../../ui'
import type { CacheCount } from './strip'
import './strip.css'

/** The cache misses of a job or of a matrix as a small box, which opens the log of the first of them. */
export const MissNote = ({ caches, nameOf }: { caches: CacheCount; nameOf: (job: number) => string }) => {
  const { miss, first } = caches
  if (!first) return null
  const name = nameOf(first.job)
  return (
    <span
      className="strip-note strip-miss"
      data-job={first.job}
      data-piece={first.step}
      data-full={plural(miss, 'cache miss', 'cache misses')}
      data-note={miss > 1 ? `Open the first one, in ${name}` : `Open its log in ${name}`}
    >
      <span className="strip-figure">
        <Icon name="bolt" size={12} />
        {miss}
      </span>
      <span className="strip-word">miss</span>
    </span>
  )
}
