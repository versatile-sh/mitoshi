import { duration } from '../../lib/format'
import { usePrefs } from '../../lib/prefs'
import { hasTrend, SlotTip, Trendline } from '../../ui'
import { isSlower, slotTitle, type HistoryWindow, type RepoHistory } from './history'

const readSlot = ({ from = 0, p50_s, main }: RepoHistory, i: number): string => {
  if (i < from) return 'older runs are not held'
  const median = p50_s[i]
  return median == null
    ? `no finished run of ${main.workflow}`
    : `${main.workflow} usually took ${duration(median)}`
}

export type MedianLineProps = { history: RepoHistory; window: HistoryWindow; change: string | null }

/** How long the main workflow of a repository took slot by slot, in the warning colour when it got slower. */
export const MedianLine = ({ history, window, change }: MedianLineProps) => {
  const { timezone } = usePrefs()
  if (!hasTrend(history.p50_s)) return null
  const whole = `Usual duration of ${history.main.workflow}${change ? `, newer half ${change}` : ''}`
  return (
    <SlotTip
      className="rl-trend"
      slots={history.p50_s.length}
      marks="edge-to-edge"
      whole={whole}
      read={(i) => ({ title: slotTitle(window, i, timezone), description: readSlot(history, i) })}
    >
      {(at) => (
        <Trendline
          values={history.p50_s}
          tone={isSlower(history) ? 'warn' : 'neutral'}
          label={whole}
          {...(at === null ? {} : { mark: at })}
        />
      )}
    </SlotTip>
  )
}
