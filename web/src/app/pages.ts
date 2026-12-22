import { createElement, lazy, useState, type ReactNode } from 'react'
import type { Route } from './route'

type PageFn<P extends object> = (props: P) => ReactNode
type Entry<P extends object> = { Page: PageFn<P>; warm: () => Promise<void> }

const entry = <M, P extends object>(load: () => Promise<M>, pick: (m: M) => PageFn<P>): Entry<P> => {
  const Lazy = lazy(() => load().then((m) => ({ default: pick(m) })))
  let ready: PageFn<P> | undefined
  const Page = (props: P) => {
    const [Body] = useState<PageFn<P>>(() => ready ?? Lazy)
    return createElement(Body, props)
  }
  const warm = async (): Promise<void> => {
    ready = pick(await load())
  }
  return { Page, warm }
}

const pages = {
  access: entry(
    () => import('../features/access/AccessPage'),
    (m) => m.AccessPage,
  ),
  policy: entry(
    () => import('../features/policy/PolicyPage'),
    (m) => m.PolicyPage,
  ),
  compliance: entry(
    () => import('../features/compliance/CompliancePage'),
    (m) => m.CompliancePage,
  ),
  cost: entry(
    () => import('../features/cost/CostPage'),
    (m) => m.CostPage,
  ),
  trends: entry(
    () => import('../features/trends/FleetTrendsPage'),
    (m) => m.FleetTrendsPage,
  ),
  delivery: entry(
    () => import('../features/delivery/DeliveryPage'),
    (m) => m.DeliveryPage,
  ),
  tuning: entry(
    () => import('../features/tuning/TuningPage'),
    (m) => m.TuningPage,
  ),
  alerting: entry(
    () => import('../features/alerting/AlertingPage'),
    (m) => m.AlertingPage,
  ),
  audit: entry(
    () => import('../features/audit/AuditPage'),
    (m) => m.AuditPage,
  ),
  login: entry(
    () => import('../features/login/LoginPage'),
    (m) => m.LoginPage,
  ),
  setup: entry(
    () => import('../features/setup/SetupPage'),
    (m) => m.SetupPage,
  ),
  integrations: entry(
    () => import('../features/integrations/IntegrationsPage'),
    (m) => m.IntegrationsPage,
  ),
  local: entry(
    () => import('../features/local/LocalPage'),
    (m) => m.LocalPage,
  ),
  pr: entry(
    () => import('../features/prs/PrPage'),
    (m) => m.PrPage,
  ),
  pick: entry(
    () => import('../features/repos/RepoPicker'),
    (m) => m.RepoPicker,
  ),
  insights: entry(
    () => import('../features/insights/FleetInsightsPage'),
    (m) => m.FleetInsightsPage,
  ),
  logs: entry(
    () => import('../features/logs/LogsPage'),
    (m) => m.LogsPage,
  ),
  failures: entry(
    () => import('../features/failures/FleetFailuresPage'),
    (m) => m.FleetFailuresPage,
  ),
  prs: entry(
    () => import('../features/prs/FleetPrsPage'),
    (m) => m.FleetPrsPage,
  ),
  flaky: entry(
    () => import('../features/flaky/FlakyPage'),
    (m) => m.FlakyPage,
  ),
  profile: entry(
    () => import('../features/livetests/ProfilePage'),
    (m) => m.ProfilePage,
  ),
  e2e: entry(
    () => import('../features/e2e/E2EPage'),
    (m) => m.E2EPage,
  ),
  interface: entry(
    () => import('../features/interface/InterfacePage'),
    (m) => m.InterfacePage,
  ),
  runs: entry(
    () => import('../features/runs/FleetRunsPage'),
    (m) => m.FleetRunsPage,
  ),
  repos: entry(
    () => import('../features/repos/ReposPage'),
    (m) => m.ReposPage,
  ),
  repo: entry(
    () => import('../features/scope/RepoScope'),
    (m) => m.RepoScope,
  ),
  run: entry(
    () => import('../features/run/RunPage'),
    (m) => m.RunPage,
  ),
  replay: entry(
    () => import('../features/replay/ReplayPage'),
    (m) => m.ReplayPage,
  ),
  queue: entry(
    () => import('../features/queue/FleetQueuePage'),
    (m) => m.FleetQueuePage,
  ),
  settings: entry(
    () => import('../features/settings/SettingsPage'),
    (m) => m.SettingsPage,
  ),
}

export const AccessPage = pages.access.Page
export const PolicyPage = pages.policy.Page
export const CompliancePage = pages.compliance.Page
export const CostPage = pages.cost.Page
export const FleetTrendsPage = pages.trends.Page
export const DeliveryPage = pages.delivery.Page
export const TuningPage = pages.tuning.Page
export const AlertingPage = pages.alerting.Page
export const AuditPage = pages.audit.Page
export const LoginPage = pages.login.Page
export const SetupPage = pages.setup.Page
export const IntegrationsPage = pages.integrations.Page
export const LocalPage = pages.local.Page
export const PrPage = pages.pr.Page
export const RepoPicker = pages.pick.Page
export const FleetInsightsPage = pages.insights.Page
export const LogsPage = pages.logs.Page
export const FleetFailuresPage = pages.failures.Page
export const FleetPrsPage = pages.prs.Page
export const FlakyPage = pages.flaky.Page
export const ProfilePage = pages.profile.Page
export const E2EPage = pages.e2e.Page
export const InterfacePage = pages.interface.Page
export const FleetRunsPage = pages.runs.Page
export const ReposPage = pages.repos.Page
export const FleetQueuePage = pages.queue.Page
export const RepoScope = pages.repo.Page
export const RunPage = pages.run.Page
export const ReplayPage = pages.replay.Page
export const SettingsPage = pages.settings.Page

const isPage = (name: string): name is keyof typeof pages => Object.hasOwn(pages, name)

/** Loads the code of the page a route opens and keeps it, so the swap mounts the page and not a placeholder. */
export const preload = async (route: Route): Promise<void> => {
  const name = route.name === 'run' && route.tests?.replay ? 'replay' : route.name
  if (!isPage(name)) return
  if (route.name === 'pick' && isPage(route.tab)) {
    await pages[route.tab].warm()
    return
  }
  const section = route.name === 'settings' && route.tab && isPage(route.tab) ? route.tab : null
  await Promise.all([pages[name].warm(), section ? pages[section].warm() : null])
}
