import type { AppConfig } from '../model/types'
import { OverviewPage } from '../features/overview/OverviewPage'
import { PrPage } from '../features/prs/PrPage'
import { PrsPage } from '../features/prs/PrsPage'
import { RunPage } from '../features/run/RunPage'
import { RunsPage } from '../features/runs/RunsPage'
import { useAppSelector } from './hooks'
import { parseRoute, useHash } from './route'

export const App = ({ config }: { config: AppConfig }) => {
  const hash = useHash()
  const fallback = useAppSelector((s) => s.ui.repo)
  const route = parseRoute(hash, fallback)
  switch (route.name) {
    case 'overview':
      return <OverviewPage mode={config.mode} />
    case 'run':
      return <RunPage key={`${route.repo}/${route.id}/${route.attempt}`} route={route} mode={config.mode} />
    case 'prs':
      return <PrsPage repo={route.repo} mode={config.mode} />
    case 'pr':
      return <PrPage key={`${route.repo}/${route.number}`} route={route} mode={config.mode} />
    default:
      return <RunsPage repo={route.repo} repos={config.repos} mode={config.mode} />
  }
}
