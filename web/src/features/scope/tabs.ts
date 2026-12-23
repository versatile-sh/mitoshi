import { repoTabs, type RepoTab } from '../../app/route'
import type { TabSection } from '../../ui'

/** The base of the ids that tie the tabs of a repository to their panel. */
export const SCOPE = 'scope'

export const repoTabLabel: Record<RepoTab, string> = {
  overview: 'Overview',
  runs: 'Runs',
  workflows: 'Workflows',
  prs: 'Pull requests',
  insights: 'Insights',
  failures: 'Failures',
  logs: 'Logs',
  trends: 'Trends',
}

export const tabsOf = (repo: string): RepoTab[] =>
  repoTabs.filter((t) => t !== 'prs' || !repo.startsWith('local/'))

/** The tabs of a repository in the order in which its strip shows them, each view of its runs in its place. */
export const inStrip = (repo: string): RepoTab[] =>
  sectionsOf(repo).flatMap((s) => s.views?.map((v) => v.value) ?? [s.value])

const plain = (value: RepoTab): TabSection<RepoTab> => ({ value, label: repoTabLabel[value] })

/** The tabs of a repository, with how many pull requests are open; its workflows are a view of its runs. */
export const sectionsOf = (repo: string, openPrs?: number): TabSection<RepoTab>[] => [
  plain('overview'),
  {
    ...plain('runs'),
    views: [
      { value: 'runs', label: 'All' },
      { value: 'workflows', label: 'By workflow' },
    ],
  },
  ...(tabsOf(repo).includes('prs') ? [{ ...plain('prs'), count: openPrs }] : []),
  plain('failures'),
  plain('insights'),
  plain('trends'),
  plain('logs'),
]
