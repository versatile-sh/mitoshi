import type { Mode } from '../model/types'
import { useState } from 'react'
import { useConfig } from '../app/config'
import { useAppSelector } from '../app/hooks'
import { clock } from '../lib/format'
import { MOTION } from '../lib/motion'
import { useOverview, useOverviewReadAt } from '../features/overview/api'
import { Banner, Collapse, useLinger } from '../ui'

export type Outage = 'reconnecting' | 'offline'

export const outageOf = (mode: Mode, live: string, unreachable: boolean): Outage | null => {
  if (mode === 'demo') return null
  if (live === 'retrying') return 'reconnecting'
  if (unreachable) return 'offline'
  return null
}

const isUnreachable = (error: unknown): boolean =>
  typeof error === 'object' && error !== null && 'status' in error && error.status === 'FETCH_ERROR'

export const ConnectionBanner = () => {
  const { mode } = useConfig()
  const live = useAppSelector((s) => s.ui.live)
  const { error } = useOverview()
  const readAt = useOverviewReadAt()
  const outage = outageOf(mode, live.state, isUnreachable(error))
  const [dismissed, setDismissed] = useState<Outage | null>(null)
  const [kept, setKept] = useState<Outage | null>(null)
  if (outage === null && dismissed !== null) setDismissed(null)
  if (outage !== null && kept !== outage) setKept(outage)
  const visible = outage !== null && dismissed !== outage
  const shown = useLinger(visible, MOTION.settle)
  if (!shown || kept === null) return null
  const last = readAt ?? live.at
  return (
    <Collapse open={visible} appear>
      <Banner tone={kept === 'offline' ? 'danger' : 'warn'} onDismiss={() => setDismissed(kept)}>
        {kept === 'reconnecting'
          ? 'Reconnecting… data may be stale.'
          : last
            ? `Offline, showing the last snapshot at ${clock(new Date(last).toISOString())}.`
            : 'Offline, no snapshot available yet.'}
      </Banner>
    </Collapse>
  )
}
