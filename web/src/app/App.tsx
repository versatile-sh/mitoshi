import type { AppConfig } from '../model/types'
import { RunPage } from '../features/run/RunPage'
import { RunsPage } from '../features/runs/RunsPage'
import { useAppSelector } from './hooks'
import { parseRoute, useHash } from './route'

export const App = ({ config }: { config: AppConfig }) => {
  const hash = useHash()
  const fallback = useAppSelector((s) => s.ui.repo)
  const route = parseRoute(hash, fallback)
  return route.name === 'run' ? (
    <RunPage key={`${route.repo}/${route.id}/${route.attempt}`} route={route} mode={config.mode} />
  ) : (
    <RunsPage repo={route.repo} repos={config.repos} mode={config.mode} />
  )
}
