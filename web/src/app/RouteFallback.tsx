import { Cell } from '../ui/Cell'
import { Page } from '../ui/Page'
import { Skeleton } from '../ui/Skeleton'

export const RouteFallback = () => (
  <Page title="Loading" subtitle="Fetching the page.">
    <Cell title="Loading" size="fill">
      <Skeleton lines={5} />
    </Cell>
  </Page>
)
