import { absoluteTime, relative, relativeShort } from '../lib/format'
import { Tooltip } from './Tooltip'

/** An instant as how long ago it was, with the full local and UTC time in a tooltip. */
export const RelativeTime = ({ at, now, short = false }: { at: string; now: number; short?: boolean }) => {
  const full = absoluteTime(at)
  return (
    <Tooltip
      title={
        <>
          <span>{full.local}</span>
          <span>{full.utc}</span>
        </>
      }
    >
      {(bind) => (
        <time dateTime={at} {...bind}>
          {short ? relativeShort(at, now) : relative(at, now)}
        </time>
      )}
    </Tooltip>
  )
}
