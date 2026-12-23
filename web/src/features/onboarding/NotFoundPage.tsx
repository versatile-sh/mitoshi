import { Page } from '../../ui'
import { GuidedEmpty, routeAction } from './empty'

/** What an address that names no page opens: says what was asked for and offers the way back. */
export const NotFoundPage = ({ path }: { path: string }) => (
  <Page title="Page not found" width="wide">
    <div className="page-body">
      <GuidedEmpty
        title={path}
        why="Mitoshi has no page at this address. The link may be old, or a part of it is missing. Go Home, or search for what you need."
        action={routeAction({ name: 'overview' }, 'Go Home')}
      />
    </div>
  </Page>
)
