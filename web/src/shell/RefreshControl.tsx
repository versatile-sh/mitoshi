import { useConfig } from '../app/config'
import { refreshIntervals, refreshLabel, setRefresh, useRefresh, isRefresh } from '../app/refresh'
import { Button, Picker } from '../ui'
import { defaultRefresh, useAnyFetching, useRefreshNow } from './refresh'

export const RefreshControl = () => {
  const { mode } = useConfig()
  const interval = useRefresh(defaultRefresh(mode))
  const refreshNow = useRefreshNow()
  const fetching = useAnyFetching()
  return (
    <div className="refresh">
      <Button
        variant="ghost"
        icon="refresh"
        aria-label="Refresh now"
        title="Refresh now"
        className={fetching ? 'is-spinning' : ''}
        aria-busy={fetching}
        onClick={refreshNow}
      />
      <Picker
        label="Refresh interval"
        title={interval === 'off' ? 'Auto refresh is off' : `Refreshes every ${refreshLabel[interval]}`}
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
        trigger={<span className="topbar-btn-text">{refreshLabel[interval]}</span>}
      />
    </div>
  )
}
