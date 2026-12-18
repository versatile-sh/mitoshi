import type { AppConfig } from '../model/types'
import { AccessPage } from '../features/access/AccessPage'
import { RulesPage } from '../features/alerting/RulesPage'
import { SinksPage } from '../features/alerting/SinksPage'
import { AuditPage } from '../features/audit/AuditPage'
import { FailuresPage } from '../features/failures/FailuresPage'
import { InsightsPage } from '../features/insights/InsightsPage'
import { LoginPage } from '../features/login/LoginPage'
import { loginRequired } from '../features/login/read'
import { LocalPage } from '../features/local/LocalPage'
import { LogsPage } from '../features/logs/LogsPage'
import { OverviewPage } from '../features/overview/OverviewPage'
import { PrPage } from '../features/prs/PrPage'
import { PrsPage } from '../features/prs/PrsPage'
import { ReposPage } from '../features/repos/ReposPage'
import { RunPage } from '../features/run/RunPage'
import { RunsPage } from '../features/runs/RunsPage'
import { SettingsPage } from '../features/settings/SettingsPage'
import { TrendsPage } from '../features/trends/TrendsPage'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { useAppSelector } from './hooks'
import { parseRoute, useHash, type Route } from './route'

const Page = ({ route, mode }: { route: Route; mode: AppConfig['mode'] }) => {
  switch (route.name) {
    case 'overview':
      return <OverviewPage />
    case 'repos':
      return <ReposPage />
    case 'runs':
      return <RunsPage repo={route.repo} />
    case 'run':
      return <RunPage key={`${route.repo}/${route.id}/${route.attempt}`} route={route} mode={mode} />
    case 'prs':
      return <PrsPage repo={route.repo} />
    case 'pr':
      return <PrPage key={`${route.repo}/${route.number}`} route={route} />
    case 'insights':
      return <InsightsPage />
    case 'failures':
      return <FailuresPage />
    case 'logs':
      return <LogsPage />
    case 'trends':
      return <TrendsPage />
    case 'local':
      return <LocalPage />
    case 'rules':
      return <RulesPage />
    case 'sinks':
      return <SinksPage />
    case 'access':
      return <AccessPage />
    case 'audit':
      return <AuditPage />
    case 'settings':
      return <SettingsPage />
    default:
      return null
  }
}

export const App = ({ config }: { config: AppConfig }) => {
  const hash = useHash()
  const fallback = useAppSelector((s) => s.ui.repo)
  const route = parseRoute(hash, fallback)
  if (route.name === 'login' || loginRequired(config))
    return (
      <ConfigProvider value={config}>
        <LoginPage {...(route.name === 'login' && route.error ? { error: route.error } : {})} />
      </ConfigProvider>
    )
  return (
    <ConfigProvider value={config}>
      <Shell>
        <Page route={route} mode={config.mode} />
      </Shell>
    </ConfigProvider>
  )
}
