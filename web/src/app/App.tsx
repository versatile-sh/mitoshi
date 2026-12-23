import { memo, Suspense, useContext, useLayoutEffect } from 'react'
import { Boundary } from '../ui/Boundary'
import { CrashState } from '../ui/CrashState'
import { GitHubPictures } from '../ui/GitHubPictures'
import { OrgScope } from '../ui/OrgScope'
import { TooltipLayer } from '../ui/TooltipLayer'
import type { AppConfig } from '../model/types'
import { loginRequired } from '../features/login/read'
import { OverviewPage } from '../features/overview/OverviewPage'
import { NotFoundPage } from '../features/onboarding/NotFoundPage'
import { PageControls } from '../shell/PageControls'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { ExtensionPartsProvider } from '../features/extensions/parts'
import { usePageAddress } from './navigate'
import { orgKey } from './pageFilters'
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
import {
  pageKey,
  ShownPlaceProvider,
  useAddressShown,
  usePlace,
  useRoute,
  useRouteFact,
  type Route,
} from './route'
import { RouteFallback } from './RouteFallback'
import { pageShown } from './scroll'
import { useNarrowed } from './variables'

/** The page a route opens; only an entity page carries a key, so a switch of repository keeps the scope mounted. */
export const RoutePage = ({ route, mode }: { route: Route; mode: AppConfig['mode'] }) => {
  switch (route.name) {
    case 'overview':
      return <OverviewPage tab={route.tab ?? 'overview'} />
    case 'repos':
      return <ReposPage />
    case 'repo':
      return <RepoScope repo={route.repo} tab={route.tab} />
    case 'runs':
      return route.repo ? <RepoScope repo={route.repo} tab="runs" /> : <FleetRunsPage />
    case 'prs':
      return route.repo ? <RepoScope repo={route.repo} tab="prs" /> : <FleetPrsPage />
    case 'flaky':
      return <FlakyPage route={route} />
    case 'profile':
      return <ProfilePage route={route} />
    case 'e2e':
      return <E2EPage route={route} />
    case 'interface':
      return <InterfacePage route={route} />
    case 'queue':
      return <FleetQueuePage route={route} />
    case 'failures':
      return <FleetFailuresPage />
    case 'pick':
      return route.tab === 'insights' ? <FleetInsightsPage /> : <LogsPage />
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
      return <CostPage route={route} />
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

/** The same page, not drawn again while the next one is on its way. */
const Page = memo(RoutePage)

const crash = ({ error, reset }: { error: unknown; reset: () => void }) => (
  <CrashState error={error} onRetry={reset} />
)

const ShownSignal = () => {
  const at = usePlace()
  const current = useAddressShown()
  useLayoutEffect(
    function landScroll() {
      if (current) pageShown()
    },
    [current, at],
  )
  return null
}

/** The page of the address on screen. It alone follows the address, so the frame around it stays as it is. */
const ShownPage = ({ mode }: { mode: AppConfig['mode'] }) => {
  const at = usePageAddress()
  const route = useNarrowed(at)
  const org = useContext(OrgScope)
  return (
    <ShownPlaceProvider value={at}>
      <ShownSignal />
      <PageControls>
        <Boundary fallback={crash} resetKey={route}>
          <Suspense fallback={<RouteFallback route={route} />}>
            <Page key={orgKey(route, org)} route={route} mode={mode} />
          </Suspense>
        </Boundary>
      </PageControls>
    </ShownPlaceProvider>
  )
}

type Front = 'setup' | 'login' | null

/** The page that stands alone in front of the portal, without its frame. */
const frontOf = (route: Route): Front =>
  route.name === 'setup' || route.name === 'login' ? route.name : null

const FrontPage = ({ config }: { config: AppConfig }) => {
  const route = useRoute()
  const at = usePlace()
  return (
    <ConfigProvider value={config}>
      <Boundary fallback={crash} resetKey={at}>
        <Suspense fallback={null}>
          {route.name === 'setup' ? (
            <SetupPage
              {...(route.token ? { token: route.token } : {})}
              {...(route.error ? { error: route.error } : {})}
            />
          ) : (
            <LoginPage said={route.name === 'login' ? route : {}} />
          )}
        </Suspense>
      </Boundary>
      <TooltipLayer />
    </ConfigProvider>
  )
}

export const App = ({ config }: { config: AppConfig }) => {
  const front = useRouteFact(frontOf)
  if (front !== null || loginRequired(config)) return <FrontPage config={config} />
  return (
    <ConfigProvider value={config}>
      <GitHubPictures value={!config.github_web}>
        <ExtensionPartsProvider>
          <Shell>
            <ShownPage mode={config.mode} />
          </Shell>
        </ExtensionPartsProvider>
        <TooltipLayer />
      </GitHubPictures>
    </ConfigProvider>
  )
}
