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

export const RefreshControl = () => {
  const { mode } = useConfig()
  const interval = useRefresh(defaultRefresh(mode))
  const refreshNow = useRefreshNow()
  const busy = useRefreshBusy()
  return (
    <div className="refresh">
      <Tooltip title="Refresh now" placement="below">
        {(bind) => (
          <Button
            {...bind}
            variant="ghost"
            icon="refresh"
            aria-label="Refresh now"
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
