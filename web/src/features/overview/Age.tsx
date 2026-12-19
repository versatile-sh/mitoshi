import { relative, relativeShort } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'

/** How long ago an instant was in a few characters; the full wording is there for a screen reader. */
export const Age = ({ at }: { at: string }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <time dateTime={at}>
      <span aria-hidden="true">{relativeShort(at, now)}</span>
      <span className="visually-hidden">{relative(at, now)}</span>
    </time>
  )
}
