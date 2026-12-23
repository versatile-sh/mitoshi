import { part, type Loaded } from '../lib/part'
import { Dialog, Drawer, Filters, MultiSelect, Picker, Popover } from '../ui'
import { PanelMenu } from '../ui/PanelMenu'
import { PopoverAt } from '../ui/PopoverAt'
import type { Route } from './route'

const pages = {
  access: part(
    () => import('../features/access/AccessPage'),
    (m) => m.AccessPage,
  ),
  policy: part(
    () => import('../features/policy/PolicyPage'),
    (m) => m.PolicyPage,
  ),
  compliance: part(
    () => import('../features/compliance/CompliancePage'),
    (m) => m.CompliancePage,
  ),
  cost: part(
    () => import('../features/cost/CostPage'),
    (m) => m.CostPage,
  ),
  trends: part(
    () => import('../features/trends/FleetTrendsPage'),
    (m) => m.FleetTrendsPage,
  ),
  delivery: part(
    () => import('../features/delivery/DeliveryPage'),
    (m) => m.DeliveryPage,
  ),
  tuning: part(
    () => import('../features/tuning/TuningPage'),
    (m) => m.TuningPage,
  ),
  alerting: part(
    () => import('../features/alerting/AlertingPage'),
    (m) => m.AlertingPage,
  ),
  audit: part(
    () => import('../features/audit/AuditPage'),
    (m) => m.AuditPage,
  ),
  login: part(
    () => import('../features/login/LoginPage'),
    (m) => m.LoginPage,
  ),
  setup: part(
    () => import('../features/setup/SetupPage'),
    (m) => m.SetupPage,
  ),
  integrations: part(
    () => import('../features/integrations/IntegrationsPage'),
    (m) => m.IntegrationsPage,
  ),
  local: part(
    () => import('../features/local/LocalPage'),
    (m) => m.LocalPage,
  ),
  pr: part(
    () => import('../features/prs/PrPage'),
    (m) => m.PrPage,
  ),
  insights: part(
    () => import('../features/insights/FleetInsightsPage'),
    (m) => m.FleetInsightsPage,
  ),
  logs: part(
    () => import('../features/logs/LogsPage'),
    (m) => m.LogsPage,
  ),
  failures: part(
    () => import('../features/failures/FleetFailuresPage'),
    (m) => m.FleetFailuresPage,
  ),
  prs: part(
    () => import('../features/prs/FleetPrsPage'),
    (m) => m.FleetPrsPage,
  ),
  flaky: part(
    () => import('../features/flaky/FlakyPage'),
    (m) => m.FlakyPage,
  ),
  profile: part(
    () => import('../features/livetests/ProfilePage'),
    (m) => m.ProfilePage,
  ),
  e2e: part(
    () => import('../features/e2e/E2EPage'),
    (m) => m.E2EPage,
  ),
  interface: part(
    () => import('../features/interface/InterfacePage'),
    (m) => m.InterfacePage,
  ),
  runs: part(
    () => import('../features/runs/FleetRunsPage'),
    (m) => m.FleetRunsPage,
  ),
  repos: part(
    () => import('../features/repos/ReposPage'),
    (m) => m.ReposPage,
  ),
  repo: part(
    () => import('../features/scope/RepoScope'),
    (m) => m.RepoScope,
  ),
  run: part(
    () => import('../features/run/RunPage'),
    (m) => m.RunPage,
  ),
  replay: part(
    () => import('../features/replay/ReplayPage'),
    (m) => m.ReplayPage,
  ),
  queue: part(
    () => import('../features/queue/FleetQueuePage'),
    (m) => m.FleetQueuePage,
  ),
  settings: part(
    () => import('../features/settings/SettingsPage'),
    (m) => m.SettingsPage,
  ),
}

export const AccessPage = pages.access
export const PolicyPage = pages.policy
export const CompliancePage = pages.compliance
export const CostPage = pages.cost
export const FleetTrendsPage = pages.trends
export const DeliveryPage = pages.delivery
export const TuningPage = pages.tuning
export const AlertingPage = pages.alerting
export const AuditPage = pages.audit
export const LoginPage = pages.login
export const SetupPage = pages.setup
export const IntegrationsPage = pages.integrations
export const LocalPage = pages.local
export const PrPage = pages.pr
export const FleetInsightsPage = pages.insights
export const LogsPage = pages.logs
export const FleetFailuresPage = pages.failures
export const FleetPrsPage = pages.prs
export const FlakyPage = pages.flaky
export const ProfilePage = pages.profile
export const E2EPage = pages.e2e
export const InterfacePage = pages.interface
export const FleetRunsPage = pages.runs
export const ReposPage = pages.repos
export const FleetQueuePage = pages.queue
export const RepoScope = pages.repo
export const RunPage = pages.run
export const ReplayPage = pages.replay
export const SettingsPage = pages.settings

/** The tabs of a repository whose code loads apart from the page. */
export const repoParts = {
  runs: part(
    () => import('../features/runs/RunsTab'),
    (m) => m.RunsTab,
  ),
  workflows: part(
    () => import('../features/workflows/WorkflowsTab'),
    (m) => m.WorkflowsTab,
  ),
  prs: part(
    () => import('../features/prs/PrsTab'),
    (m) => m.PrsTab,
  ),
  insights: part(
    () => import('../features/insights/InsightsTab'),
    (m) => m.InsightsTab,
  ),
  failures: part(
    () => import('../features/failures/FailuresTab'),
    (m) => m.FailuresTab,
  ),
  logs: part(
    () => import('../features/logs/LogsTab'),
    (m) => m.LogsTab,
  ),
  trends: part(
    () => import('../features/trends/TrendsTab'),
    (m) => m.TrendsTab,
  ),
}

/** The sections of Settings whose code loads apart from the page. */
export const settingsParts = {
  ai: part(
    () => import('../features/settings/AiTab'),
    (m) => m.AiTab,
  ),
  orgs: part(
    () => import('../features/settings/OrgsTab'),
    (m) => m.OrgsTab,
  ),
  cost: part(
    () => import('../features/settings/CostTab'),
    (m) => m.CostTab,
  ),
  extensions: part(
    () => import('../features/extensions/ExtensionsTab'),
    (m) => m.ExtensionsTab,
  ),
  access: pages.access,
  policy: pages.policy,
  compliance: pages.compliance,
  audit: pages.audit,
  integrations: pages.integrations,
}

export const Dashboard = part(
  () => import('../features/overview/Dashboard'),
  (m) => m.Dashboard,
)
export const BoardActions = part(
  () => import('../features/board/BoardActions'),
  (m) => m.BoardActions,
)
export const EditTools = part(
  () => import('../features/board/EditTools'),
  (m) => m.EditTools,
)

export const BoardList = part(
  () => import('../features/board/BoardList'),
  (m) => m.BoardList,
)

/** The panels a board can hold, by the page they come from: their code loads when one of them is on the board. */
export const boardParts = {
  home: part(
    () => import('../features/board/panels/Home'),
    (m) => m.HomePanel,
  ),
  trends: part(
    () => import('../features/board/panels/Trends'),
    (m) => m.TrendsPanel,
  ),
  failures: part(
    () => import('../features/board/panels/Failures'),
    (m) => m.FailuresPanel,
  ),
  queue: part(
    () => import('../features/board/panels/Queue'),
    (m) => m.QueuePanel,
  ),
  cost: part(
    () => import('../features/board/panels/Cost'),
    (m) => m.CostPanel,
  ),
  delivery: part(
    () => import('../features/board/panels/Delivery'),
    (m) => m.DeliveryPanel,
  ),
  tests: part(
    () => import('../features/board/panels/Tests'),
    (m) => m.TestsPanel,
  ),
  results: part(
    () => import('../features/board/panels/Results'),
    (m) => m.ResultsPanel,
  ),
  interface: part(
    () => import('../features/board/panels/Interface'),
    (m) => m.InterfacePanel,
  ),
  insights: part(
    () => import('../features/board/panels/Insights'),
    (m) => m.InsightsPanel,
  ),
  tuning: part(
    () => import('../features/board/panels/Tuning'),
    (m) => m.TuningPanel,
  ),
  extensions: part(
    () => import('../features/board/panels/Extensions'),
    (m) => m.ExtensionPanel,
  ),
}
export const WorkflowFileView = part(
  () => import('../features/workflows/WorkflowFileView'),
  (m) => m.WorkflowFileView,
)
export const PrPipeline = part(
  () => import('../features/prs/PrPipeline'),
  (m) => m.PrPipeline,
)
export const RunTests = part(
  () => import('../features/e2e/RunTests'),
  (m) => m.RunTests,
)
export const RunSurface = part(
  () => import('../features/interface/RunSurface'),
  (m) => m.RunSurface,
)
export const BrowserFailures = part(
  () => import('../features/e2e/BrowserFailures'),
  (m) => m.BrowserFailures,
)

const oneOf = (parts: Readonly<Record<string, Loaded>>, name: string | undefined): Loaded[] => {
  const found = name !== undefined && Object.hasOwn(parts, name) ? parts[name] : undefined
  return found ? [found] : []
}

const pageCode = (route: Route): Loaded[] => {
  switch (route.name) {
    case 'pick':
      return [pages[route.tab]]
    case 'runs':
    case 'prs':
      return [route.repo ? pages.repo : pages[route.name]]
    case 'run':
      return [route.tests?.replay ? pages.replay : pages.run]
    default:
      return oneOf(pages, route.name)
  }
}

const tabCode = (route: Route): Loaded[] => {
  switch (route.name) {
    case 'overview':
      return route.tab === 'dashboard' ? [Dashboard, BoardActions, boardParts.home] : []
    case 'repo':
      return [...oneOf(repoParts, route.tab), ...(route.view === 'file' ? [WorkflowFileView] : [])]
    case 'runs':
    case 'prs':
      return route.repo ? [repoParts[route.name]] : []
    case 'run':
      return route.tab === 'tests' && !route.tests?.replay ? [RunTests] : []
    case 'pr':
      return route.tab === 'pipeline' || route.tab === 'timeline' ? [PrPipeline] : []
    case 'settings':
      return oneOf(settingsParts, route.tab)
    default:
      return []
  }
}

const besideOf = (route: Route): Loaded[] => {
  switch (route.name) {
    case 'overview':
      return [Dashboard, BoardActions, BoardList, EditTools, ...Object.values(boardParts)]
    case 'repo':
    case 'runs':
    case 'prs':
      return [...Object.values(repoParts), WorkflowFileView]
    case 'run':
      return [RunTests, RunSurface, BrowserFailures]
    case 'pr':
      return [PrPipeline]
    case 'settings':
      return Object.values(settingsParts)
    default:
      return []
  }
}

/** The filters, lists, menus and sheets of the kit: every page has some of them, and the first click on a page is often on one. */
export const controls: Loaded[] = [
  Popover,
  Picker,
  MultiSelect,
  Filters,
  PanelMenu,
  PopoverAt,
  Dialog,
  Drawer,
]

/** The code that the page and the tab of a route are drawn with. */
export const codeOf = (route: Route): Loaded[] => [...pageCode(route), ...tabCode(route)]

const { login: _login, setup: _setup, ...inTheFrame } = pages

/** All the code of the portal in the order in which a reader may need it: the page on screen, the controls on it, its other tabs, then the pages one click away. */
export const codeAhead = (route: Route): Loaded[] => [
  ...codeOf(route),
  ...controls,
  ...besideOf(route),
  pages.run,
  RunTests,
  pages.repo,
  ...Object.values(repoParts),
  pages.pr,
  PrPipeline,
  ...Object.values(inTheFrame),
  RunSurface,
  BrowserFailures,
  ...Object.values(settingsParts),
]
