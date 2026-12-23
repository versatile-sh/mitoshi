import { Cell, Page } from '../../ui'
import { GuidedEmpty, routeAction } from './empty'

/** What an address that names no page opens: says what was asked for and offers the way back. */
export const NotFoundPage = ({ path }: { path: string }) => (
  <Page title="Page not found" subtitle="This address does not open a page of the dashboard." width="wide">
    <div className="page-body">
      <Cell id="not-found" size="fill" title="Nothing here">
        <GuidedEmpty
          title="No page at this address"
          why={
            <>
              <span className="mono">{path}</span> is not a page of this dashboard. Check the address, or
              search for the page from the top bar.
            </>
          }
          action={routeAction({ name: 'overview' }, 'Open the overview')}
        />
      </Cell>
    </div>
  </Page>
)
