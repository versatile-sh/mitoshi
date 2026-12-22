import { lazy, Suspense } from 'react'
import { go } from '../../app/navigate'
import { href, type RepoTab } from '../../app/route'
import { SectionTabs, sectionOf, Skeleton, tabIds } from '../../ui'
import { OverviewTab } from './OverviewTab'
import { RepoHeader } from './RepoHeader'
import { sectionsOf, tabsOf } from './tabs'
import './fit.css'
import './scope.css'

const RunsTab = lazy(() => import('../runs/RunsTab').then((m) => ({ default: m.RunsTab })))
const WorkflowsTab = lazy(() =>
  import('../workflows/WorkflowsTab').then((m) => ({ default: m.WorkflowsTab })),
)
const PrsTab = lazy(() => import('../prs/PrsTab').then((m) => ({ default: m.PrsTab })))
const InsightsTab = lazy(() => import('../insights/InsightsTab').then((m) => ({ default: m.InsightsTab })))
const FailuresTab = lazy(() => import('../failures/FailuresTab').then((m) => ({ default: m.FailuresTab })))
const LogsTab = lazy(() => import('../logs/LogsTab').then((m) => ({ default: m.LogsTab })))
const TrendsTab = lazy(() => import('../trends/TrendsTab').then((m) => ({ default: m.TrendsTab })))

const Body = ({ repo, tab }: { repo: string; tab: RepoTab }) => {
  switch (tab) {
    case 'runs':
      return <RunsTab repo={repo} />
    case 'workflows':
      return <WorkflowsTab repo={repo} />
    case 'prs':
      return <PrsTab repo={repo} />
    case 'insights':
      return <InsightsTab />
    case 'failures':
      return <FailuresTab />
    case 'logs':
      return <LogsTab />
    case 'trends':
      return <TrendsTab repo={repo} />
    default:
      return <OverviewTab repo={repo} />
  }
}

const BASE = 'scope'

/** One repository opened as a scope: its header, its sub-tabs and the active tab.
 * Only the tab body is keyed by repository and tab, so the header and tabs stay mounted. */
export const RepoScope = ({ repo, tab }: { repo: string; tab: RepoTab }) => {
  const active = tabsOf(repo).includes(tab) ? tab : 'overview'
  const sections = sectionsOf(repo)
  const ids = tabIds(BASE, sectionOf(sections, active))
  return (
    <main className={`page page-wide scope${active === 'overview' ? ' fit' : ''}`} data-repo={repo}>
      <RepoHeader repo={repo} tab={active} />
      <div className="scope-tabs">
        <SectionTabs
          label={`${repo} sections`}
          base={BASE}
          value={active}
          sections={sections}
          onChange={(t) => {
            go(href({ name: 'repo', repo, tab: t }))
          }}
        />
      </div>
      <div
        key={`${repo}/${active}`}
        className="page-body fit-body scope-body"
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
      >
        <Suspense fallback={<Skeleton lines={8} />}>
          <Body repo={repo} tab={active} />
        </Suspense>
      </div>
    </main>
  )
}
