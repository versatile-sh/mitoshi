import { useNeedsRefresh, useRefreshBusy, useRefreshNow } from '../../app/refresh'
import { Button, Note } from '../../ui'

/** Tells the person a running run is not updating by itself on an on-demand server, and offers the refresh. */
export const RunStale = ({ running }: { running: boolean }) => {
  const needsRefresh = useNeedsRefresh()
  const refreshNow = useRefreshNow()
  const busy = useRefreshBusy()
  if (!running || !needsRefresh) return null
  return (
    <Note
      icon="refresh"
      action={
        <Button variant="ghost" icon="refresh" aria-busy={busy} aria-disabled={busy} onClick={refreshNow}>
          Refresh
        </Button>
      }
    >
      Running, refresh to update. This server follows a run only when you ask, or on the auto refresh you
      pick.
    </Note>
  )
}
