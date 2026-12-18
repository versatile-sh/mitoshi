import { Cell } from '../ui/Cell'
import { Page } from '../ui/Page'
import { Skeleton } from '../ui/Skeleton'

const placeholders = ['a', 'b', 'c', 'd'] as const

export const RouteFallback = () => (
  <Page title="Loading" subtitle="Fetching the page.">
    <div className="panel-grid">
      {placeholders.map((id) => (
        <div key={id} className="panel" style={{ ['--span' as string]: 6 }}>
          <Cell title="Loading">
            <Skeleton lines={5} />
          </Cell>
        </div>
      ))}
    </div>
  </Page>
)
