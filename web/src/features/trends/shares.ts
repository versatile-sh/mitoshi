import type { QueueGroup } from '../../model/types'
import type { ShareDatum } from '../../ui'

/** Jobs started per runner label. */
export const jobsByLabel = (labels: readonly QueueGroup[]): ShareDatum[] =>
  labels.map((g) => ({ key: g.label, label: g.label, value: g.jobs }))
