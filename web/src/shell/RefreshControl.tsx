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
import { useSyncAge } from './syncAge'

/** How old the data is, or how far its first reading is, with the button and the interval that refresh it. */
export const RefreshControl = ({ read }: { read: FirstRead | null }) => {
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  const age = useSyncAge()
  const refreshNow = useRefreshNow()
  const busy = useRefreshBusy()
  return (
    <div className="refresh">
      {read ? (
        <span className="refresh-age muted">{firstReadShort(read)}</span>
      ) : age ? (
        <span className="refresh-age muted" title="This server reads GitHub only when you refresh.">
          {age.text}
        </span>
      ) : null}
      <Tooltip title={age ? 'Refresh from GitHub' : 'Refresh now'} placement="below">
        {(bind) => (
          <Button
            {...bind}
            variant="ghost"
            icon="refresh"
            aria-label={age ? 'Refresh from GitHub' : 'Refresh now'}
            className={busy ? 'is-spinning' : ''}
            aria-busy={busy}
            aria-disabled={busy}
            onClick={refreshNow}
          />
        )}
      </Tooltip>
      <Picker
        label="Refresh interval"
        tip={interval === 'off' ? 'Auto refresh is off' : `Refreshes every ${refreshLabel[interval]}`}
        tipPlacement="below"
        triggerClassName="topbar-btn"
        placement="end"
        value={interval}
        options={refreshIntervals.map((r) => ({
          value: r,
          text: r === 'off' ? 'Off' : `Every ${refreshLabel[r]}`,
        }))}
        onSelect={(v) => {
          if (isRefresh(v)) setRefresh(v)
        }}
        trigger={
          <span className="topbar-btn-text">
            {interval === 'off' ? 'Auto off' : `Auto ${refreshLabel[interval]}`}
          </span>
        }
      />
    </div>
  )
}
