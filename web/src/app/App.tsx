import { lazy, Suspense } from 'react'
import type { AppConfig } from '../model/types'
import { loginRequired } from '../features/login/read'
import { OverviewPage } from '../features/overview/OverviewPage'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { useAppSelector } from './hooks'
import { parseRoute, useHash, type Route } from './route'
import { RouteFallback } from './RouteFallback'

const AccessPage = lazy(() =>
  import('../features/access/AccessPage').then((m) => ({ default: m.AccessPage })),
)
const PolicyPage = lazy(() =>
  import('../features/policy/PolicyPage').then((m) => ({ default: m.PolicyPage })),
)
const CompliancePage = lazy(() =>
  import('../features/compliance/CompliancePage').then((m) => ({ default: m.CompliancePage })),
)
const RulesPage = lazy(() => import('../features/alerting/RulesPage').then((m) => ({ default: m.RulesPage })))
const SinksPage = lazy(() => import('../features/alerting/SinksPage').then((m) => ({ default: m.SinksPage })))
const AuditPage = lazy(() => import('../features/audit/AuditPage').then((m) => ({ default: m.AuditPage })))
const FailuresPage = lazy(() =>
  import('../features/failures/FailuresPage').then((m) => ({ default: m.FailuresPage })),
)
const InsightsPage = lazy(() =>
  import('../features/insights/InsightsPage').then((m) => ({ default: m.InsightsPage })),
)
const LoginPage = lazy(() => import('../features/login/LoginPage').then((m) => ({ default: m.LoginPage })))
const IntegrationsPage = lazy(() =>
  import('../features/integrations/IntegrationsPage').then((m) => ({ default: m.IntegrationsPage })),
)
const LocalPage = lazy(() => import('../features/local/LocalPage').then((m) => ({ default: m.LocalPage })))
const LogsPage = lazy(() => import('../features/logs/LogsPage').then((m) => ({ default: m.LogsPage })))
const PrPage = lazy(() => import('../features/prs/PrPage').then((m) => ({ default: m.PrPage })))
const PrsPage = lazy(() => import('../features/prs/PrsPage').then((m) => ({ default: m.PrsPage })))
const ReposPage = lazy(() => import('../features/repos/ReposPage').then((m) => ({ default: m.ReposPage })))
const RunPage = lazy(() => import('../features/run/RunPage').then((m) => ({ default: m.RunPage })))
const RunsPage = lazy(() => import('../features/runs/RunsPage').then((m) => ({ default: m.RunsPage })))
const SettingsPage = lazy(() =>
  import('../features/settings/SettingsPage').then((m) => ({ default: m.SettingsPage })),
)
const TrendsPage = lazy(() =>
  import('../features/trends/TrendsPage').then((m) => ({ default: m.TrendsPage })),
)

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
    case 'policy':
      return <PolicyPage />
    case 'compliance':
      return <CompliancePage />
    case 'integrations':
      return <IntegrationsPage />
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
        <Suspense fallback={<RouteFallback />}>
          <LoginPage {...(route.name === 'login' && route.error ? { error: route.error } : {})} />
        </Suspense>
      </ConfigProvider>
    )
  return (
    <ConfigProvider value={config}>
      <Shell>
        <Suspense fallback={<RouteFallback />}>
          <Page route={route} mode={config.mode} />
        </Suspense>
      </Shell>
    </ConfigProvider>
  )
}
