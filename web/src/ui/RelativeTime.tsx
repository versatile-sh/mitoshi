import type { ReactNode } from 'react'
import { absoluteTime, relative, relativeShort } from '../lib/format'
import { Tooltip } from './Tooltip'

const InFull = ({ at }: { at: string }) => {
  const full = absoluteTime(at)
  return (
    <>
      <span>{full.local}</span>
      <span>{full.utc}</span>
    </>
  )
}

/** An instant in the words of the caller, with the full local and UTC time in a tooltip. */
export const Moment = ({ at, children }: { at: string; children: ReactNode }) => (
  <Tooltip title={<InFull at={at} />} described={false}>
    {(bind) => (
      <time dateTime={at} {...bind}>
        {children}
      </time>
    )}
  </Tooltip>
)

/** An instant as how long ago it was, with the full local and UTC time in a tooltip. */
export const RelativeTime = ({ at, now, short = false }: { at: string; now: number; short?: boolean }) => (
  <Moment at={at}>{short ? relativeShort(at, now) : relative(at, now)}</Moment>
)
