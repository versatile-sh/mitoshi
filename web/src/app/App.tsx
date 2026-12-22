import { Suspense, useLayoutEffect, useMemo, type ReactNode } from 'react'
import { Boundary } from '../ui/Boundary'
import { CrashState } from '../ui/CrashState'
import { PageMotion } from '../ui/PageMotion'
import type { AppConfig } from '../model/types'
import { loginRequired } from '../features/login/read'
import { OverviewPage } from '../features/overview/OverviewPage'
import { NotFoundPage } from '../features/onboarding/NotFoundPage'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { ExtensionPartsProvider } from '../features/extensions/parts'
import { usePageAddress } from './navigate'
import {
  AlertingPage,
  CostPage,
  DeliveryPage,
  E2EPage,
  InterfacePage,
  FlakyPage,
  ProfilePage,
  FleetPrsPage,
  FleetRunsPage,
  LocalPage,
  LoginPage,
  PrPage,
  RepoPicker,
  RepoScope,
  ReposPage,
  RunPage,
  ReplayPage,
  SettingsPage,
  SetupPage,
  FleetQueuePage,
  FleetFailuresPage,
  FleetInsightsPage,
  LogsPage,
  FleetTrendsPage,
  TuningPage,
} from './pages'
import { pageKey, parseRoute, ShownHashProvider, useAddressShown, useHash, type Route } from './route'
import { RouteFallback } from './RouteFallback'
import { pageShown } from './scroll'

/** The page a route opens; only an entity page carries a key, so a switch of repository keeps the scope mounted. */
export const Page = ({ route, mode }: { route: Route; mode: AppConfig['mode'] }) => {
  switch (route.name) {
    case 'overview':
      return <OverviewPage />
    case 'repos':
      return <ReposPage />
    case 'repo':
      return <RepoScope repo={route.repo} tab={route.tab} />
    case 'runs':
      return route.repo ? <RepoScope repo={route.repo} tab="runs" /> : <FleetRunsPage />
    case 'prs':
      return route.repo ? <RepoScope repo={route.repo} tab="prs" /> : <FleetPrsPage />
    case 'flaky':
      return <FlakyPage {...(route.repo ? { repo: route.repo } : {})} />
    case 'profile':
      return <ProfilePage {...(route.repo ? { repo: route.repo } : {})} />
    case 'e2e':
      return <E2EPage route={route} />
    case 'interface':
      return <InterfacePage {...(route.repo ? { repo: route.repo } : {})} />
    case 'queue':
      return <FleetQueuePage route={route} />
    case 'failures':
      return <FleetFailuresPage />
    case 'pick':
      if (route.tab === 'insights') return <FleetInsightsPage />
      return route.tab === 'logs' ? <LogsPage /> : <RepoPicker tab={route.tab} />
    case 'run':
      return route.tests?.replay ? (
        <ReplayPage key={pageKey(route)} route={route} />
      ) : (
        <RunPage key={pageKey(route)} route={route} mode={mode} />
      )
    case 'pr':
      return <PrPage key={pageKey(route)} route={route} />
    case 'notfound':
      return <NotFoundPage path={route.path} />
    case 'local':
      return <LocalPage />
    case 'cost':
      return <CostPage by={route.by ?? 'repositories'} />
    case 'trends':
      return <FleetTrendsPage route={route} />
    case 'delivery':
      return <DeliveryPage route={route} />
    case 'tuning':
      return <TuningPage route={route} />
    case 'alerting':
      return <AlertingPage tab={route.tab ?? 'rules'} />
    case 'settings':
      return <SettingsPage tab={route.tab ?? 'general'} />
    default:
      return null
  }
}

const crash = ({ error, reset }: { error: unknown; reset: () => void }) => (
  <CrashState error={error} onRetry={reset} />
)

const ShownSignal = () => {
  const hash = useHash()
  const current = useAddressShown()
  useLayoutEffect(
    function landScroll() {
      if (current) pageShown()
    },
    [current, hash],
  )
  return null
}

const Standalone = ({ config, hash, children }: { config: AppConfig; hash: string; children: ReactNode }) => (
  <ConfigProvider value={config}>
    <Boundary fallback={crash} resetKey={hash}>
      <Suspense fallback={null}>{children}</Suspense>
    </Boundary>
  </ConfigProvider>
)

export const App = ({ config }: { config: AppConfig }) => {
  const hash = usePageAddress()
  const route = useMemo(() => parseRoute(hash), [hash])
  if (route.name === 'setup')
    return (
      <Standalone config={config} hash={hash}>
        <SetupPage
          {...(route.token ? { token: route.token } : {})}
          {...(route.error ? { error: route.error } : {})}
        />
      </Standalone>
    )
  if (route.name === 'login' || loginRequired(config))
    return (
      <Standalone config={config} hash={hash}>
        <LoginPage said={route.name === 'login' ? route : {}} />
      </Standalone>
    )
  return (
    <ConfigProvider value={config}>
      <ExtensionPartsProvider>
        <Shell>
          <ShownHashProvider value={hash}>
            <ShownSignal />
            <Boundary fallback={crash} resetKey={hash}>
              <Suspense fallback={<RouteFallback route={route} />}>
                <Page route={route} mode={config.mode} />
              </Suspense>
            </Boundary>
            <PageMotion address={hash} />
          </ShownHashProvider>
        </Shell>
      </ExtensionPartsProvider>
    </ConfigProvider>
  )
}
