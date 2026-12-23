import { Suspense } from 'react'
import { repoParts } from '../../app/pages'
import type { RepoTab } from '../../app/route'
import { PageBars, PanelSkeleton, sectionOf, tabIds } from '../../ui'
import { OverviewTab } from './OverviewTab'
import { RepoHeader } from './RepoHeader'
import { RepoTabs } from './RepoTabs'
import { SCOPE, sectionsOf, tabsOf } from './tabs'
import './scope.css'

const {
  runs: RunsTab,
  workflows: WorkflowsTab,
  prs: PrsTab,
  insights: InsightsTab,
  failures: FailuresTab,
  logs: LogsTab,
  trends: TrendsTab,
} = repoParts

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

/** One repository opened as a scope: its head, its tabs and the open tab.
 * Only the body is keyed by repository and tab, so the head and the tabs stay mounted. */
export const RepoScope = ({ repo, tab }: { repo: string; tab: RepoTab }) => {
  const active = tabsOf(repo).includes(tab) ? tab : 'overview'
  const ids = tabIds(SCOPE, sectionOf(sectionsOf(repo), active))
  return (
    <main className="page page-wide scope" data-repo={repo}>
      <PageBars>
        <RepoHeader repo={repo} />
        <RepoTabs repo={repo} tab={active} />
      </PageBars>
      <div
        key={`${repo}/${active}`}
        className="page-body scope-body"
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
      >
        <Suspense fallback={<PanelSkeleton />}>
          <Body repo={repo} tab={active} />
        </Suspense>
      </div>
    </main>
  )
}
