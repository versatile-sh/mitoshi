import { Suspense } from 'react'
import type { AppConfig } from '../model/types'
import { loginRequired } from '../features/login/read'
import { OverviewPage } from '../features/overview/OverviewPage'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { useAppSelector } from './hooks'
import {
  AccessPage,
  AlertingPage,
  AuditPage,
  CompliancePage,
  IntegrationsPage,
  LocalPage,
  LoginPage,
  PolicyPage,
  PrPage,
  RepoScope,
  ReposPage,
  RunPage,
  SettingsPage,
} from './pages'
import { PageTitle } from './PageTitle'
import { parseRoute, useHash, type Route } from './route'
import { RouteFallback } from './RouteFallback'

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
