import { lazy, Suspense } from 'react'
import type { AppConfig } from '../model/types'
import { loginRequired } from '../features/login/read'
import { OverviewPage } from '../features/overview/OverviewPage'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { useAppSelector } from './hooks'
import { PageTitle } from './PageTitle'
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
const AlertingPage = lazy(() =>
  import('../features/alerting/AlertingPage').then((m) => ({ default: m.AlertingPage })),
)
const AuditPage = lazy(() => import('../features/audit/AuditPage').then((m) => ({ default: m.AuditPage })))
const LoginPage = lazy(() => import('../features/login/LoginPage').then((m) => ({ default: m.LoginPage })))
const IntegrationsPage = lazy(() =>
  import('../features/integrations/IntegrationsPage').then((m) => ({ default: m.IntegrationsPage })),
)
const LocalPage = lazy(() => import('../features/local/LocalPage').then((m) => ({ default: m.LocalPage })))
const PrPage = lazy(() => import('../features/prs/PrPage').then((m) => ({ default: m.PrPage })))
const ReposPage = lazy(() => import('../features/repos/ReposPage').then((m) => ({ default: m.ReposPage })))
const RepoScope = lazy(() => import('../features/scope/RepoScope').then((m) => ({ default: m.RepoScope })))
const RunPage = lazy(() => import('../features/run/RunPage').then((m) => ({ default: m.RunPage })))
const SettingsPage = lazy(() =>
  import('../features/settings/SettingsPage').then((m) => ({ default: m.SettingsPage })),
)

const Page = ({ route, mode }: { route: Route; mode: AppConfig['mode'] }) => {
  switch (route.name) {
    case 'overview':
      return <OverviewPage />
    case 'repos':
      return <ReposPage />
    case 'repo':
      return <RepoScope key={route.repo} repo={route.repo} tab={route.tab} />
    case 'run':
      return <RunPage key={`${route.repo}/${route.id}/${route.attempt}`} route={route} mode={mode} />
    case 'pr':
      return <PrPage key={`${route.repo}/${route.number}`} route={route} />
    case 'local':
      return <LocalPage />
    case 'alerting':
      return <AlertingPage tab={route.tab ?? 'rules'} />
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
      return <SettingsPage tab={route.tab ?? 'general'} />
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
        <PageTitle route={route} />
        <Suspense fallback={<RouteFallback />}>
          <LoginPage {...(route.name === 'login' && route.error ? { error: route.error } : {})} />
        </Suspense>
      </ConfigProvider>
    )
  return (
    <ConfigProvider value={config}>
      <PageTitle route={route} />
      <Shell>
        <Suspense fallback={<RouteFallback />}>
          <Page route={route} mode={config.mode} />
        </Suspense>
      </Shell>
    </ConfigProvider>
  )
}
