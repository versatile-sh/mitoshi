import type { ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import './history.css'
import './opened.css'

const ROOM = '(min-width: 64rem) and (min-height: 50rem)'

/** How the list of results takes its height: the rest of the sheet, where it scrolls by itself, or all of its rows in a sheet that scrolls as a whole. */
export type PastSize = { size: 'fill'; scroll: true } | { size: 'grow' }

type PastPanelsProps = {
  over: boolean
  compared?: boolean
  past: ReactNode
  list: (size: PastSize) => ReactNode
}

const classOf = (compared: boolean, room: boolean): string => {
  if (compared) return 'panel-frame e2e-history is-compared'
  return room ? 'panel-frame e2e-history has-room' : 'panel-frame e2e-history'
}

/** The past of a test: its drawing over the list of its results, which takes the rest of a window with room for both. In a short or a narrow one the sheet scrolls as a whole. `compared` keeps the list beside a second panel of the past where the sheet has the width. */
export const PastPanels = ({ over, compared = false, past, list }: PastPanelsProps) => {
  const room = useMedia(ROOM)
  if (over)
    return (
      <div className="e2e-panels">
        <div className="e2e-side">
          {past}
          {compared ? null : list({ size: 'grow' })}
        </div>
        {compared ? list({ size: 'grow' }) : null}
      </div>
    )
  return (
    <div className={classOf(compared, room)}>
      <div>{past}</div>
      {list(room && !compared ? { size: 'fill', scroll: true } : { size: 'grow' })}
    </div>
  )
}
