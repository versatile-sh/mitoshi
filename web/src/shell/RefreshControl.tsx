import { useConfig } from '../app/config'
import {
  defaultRefresh,
  isRefresh,
  refreshIntervals,
  refreshLabel,
  setRefresh,
  useRefresh,
  useRefreshBusy,
  useRefreshNow,
} from '../app/refresh'
import { Button, Picker, Tooltip } from '../ui'
import { firstReadShort, type FirstRead } from '../features/fleet/firstRead'
import { useOverview } from '../features/overview/api'
import { relativeShort } from '../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../lib/now'
import { useSyncAge } from './syncAge'

const agoText = (at: number | undefined, now: number): string => {
  if (at === undefined) return ''
  const short = relativeShort(new Date(at).toISOString(), now)
  return short === 'now' ? ', updated now' : `, updated ${short} ago`
}

/** How old the data is, or how far its first reading is, with the button and the interval that refresh it. */
export const RefreshControl = ({ read }: { read: FirstRead | null }) => {
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  const age = useSyncAge()
  const refreshNow = useRefreshNow()
  const busy = useRefreshBusy()
  const now = useNow(RELATIVE_TICK_MS)
  const { fulfilledTimeStamp } = useOverview()
  const label = age ? 'Refresh from GitHub' : 'Refresh now'
  return (
    <div className="refresh">
      {read ? (
        <span className="refresh-age muted">{firstReadShort(read)}</span>
      ) : age ? (
        <span
          className="refresh-age muted"
          title="When the runs were last checked with GitHub. A page you open is checked again behind what it shows."
        >
          {age.text}
        </span>
      ) : null}
      <Tooltip title={age ? label : `${label}${agoText(fulfilledTimeStamp, now)}`} placement="below">
        {(bind) => (
          <Button
            {...bind}
            variant="ghost"
            icon="refresh"
            aria-label={label}
            className={busy ? 'is-spinning' : ''}
            aria-busy={busy}
            aria-disabled={busy}
            onClick={refreshNow}
          />
        )}
      </Tooltip>
      <Picker
        label="Refresh interval"
        tip={
          interval !== 'off'
            ? `Refreshes every ${refreshLabel[interval]}`
            : age
              ? 'Only an open run updates by itself'
              : 'Auto refresh is off'
        }
        tipPlacement="below"
        triggerClassName={interval === 'off' ? 'topbar-btn is-bare' : 'topbar-btn'}
        placement="end"
        value={interval}
        options={refreshIntervals.map((r) => ({
          value: r,
          text: r !== 'off' ? `Every ${refreshLabel[r]}` : age ? 'Open run only' : 'Off',
        }))}
        onSelect={(v) => {
          if (isRefresh(v)) setRefresh(v)
        }}
        trigger={
          interval === 'off' ? null : <span className="topbar-btn-text">{refreshLabel[interval]}</span>
        }
      />
    </div>
  )
}
