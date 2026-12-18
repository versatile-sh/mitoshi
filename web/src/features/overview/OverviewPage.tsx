import { Header, LivePill } from '../../shell/Header'
import { Cell, Skeleton } from '../../ui'
import { usePanelsQuery, useOverview } from './api'
import { defaultPanels } from './panelConfig'
import { panelRegistry } from './panels'
import './overview.css'

export const OverviewPage = ({ mode }: { mode: string }) => {
  const { data: panels, isLoading } = usePanelsQuery()
  const { isError } = useOverview()
  return (
    <>
      <Header live={<LivePill state={isError ? 'retrying' : 'live'} mode={mode} />} />
      <main className="page">
        <h1 className="visually-hidden">Overview</h1>
        {isLoading ? (
          <Cell title="Overview">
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
      </main>
    </>
  )
}
