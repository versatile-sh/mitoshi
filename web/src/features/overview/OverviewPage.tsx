import { timeLabel, useTimeRange } from '../../app/range'
import { Cell, Page, Row, Skeleton, useFirstLoad } from '../../ui'
import { usePanelsQuery } from './api'
import { RecentFailures, SlowestPipelines } from './Attention'
import { defaultPanels } from './panelConfig'
import { panelRegistry } from './panels'
import { Tiles } from './Tiles'
import { WelcomeHint } from './WelcomeHint'
import './overview.css'

/** Home: headline tiles, what needs attention and the configured workspace panels. */
export const OverviewPage = () => {
  const { data: panels, isLoading } = usePanelsQuery()
  const first = useFirstLoad(isLoading, panels !== undefined)
  const time = useTimeRange()
  return (
    <Page title="Home" subtitle={`Your pipelines at a glance, ${timeLabel(time).toLowerCase()}.`}>
      <WelcomeHint />
      <Tiles />
      <Row title="Needs attention" meta="failures and slow pipelines">
        <div className="pair">
          <RecentFailures />
          <SlowestPipelines />
        </div>
      </Row>
      <Row title="Workspace" meta="from the dashboard configuration">
        {first ? (
          <Cell title="Workspace" body="list">
            <Skeleton lines={6} />
          </Cell>
        ) : (
          <div className="panel-grid">
            {(panels ?? defaultPanels).map((spec) => {
              const Panel = panelRegistry[spec.type]
              return (
                <div
                  key={spec.id}
                  className={`panel panel-${spec.type}`}
                  style={{ ['--span' as string]: spec.span }}
                >
                  <Panel spec={spec} />
                </div>
              )
            })}
          </div>
        )}
      </Row>
    </Page>
  )
}
