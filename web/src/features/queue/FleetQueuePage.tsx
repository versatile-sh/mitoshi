import type { PerformanceRoute } from '../../app/performance'
import { Page } from '../../ui'
import { ViewBody } from '../performance/ViewBody'
import { QueuePanels } from './QueuePanels'

/** How long jobs wait for a runner across the followed repositories, or in the one that is chosen. */
export const FleetQueuePage = ({ route }: { route: Extract<PerformanceRoute, { name: 'queue' }> }) => (
  <Page
    title="Queue"
    subtitle="Which jobs wait for a runner, when, and how many machines would be enough."
    width="wide"
  >
    <ViewBody view="queue">
      <QueuePanels repo={route.only ?? ''} />
    </ViewBody>
  </Page>
)
