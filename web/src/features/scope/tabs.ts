import { repoTabs, type RepoTab } from '../../app/route'
import type { IconName, TabSection } from '../../ui'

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

export const repoTabIcon: Record<RepoTab, IconName> = {
  overview: 'home',
  runs: 'workflow',
  workflows: 'code',
  prs: 'pr',
  insights: 'spark',
  failures: 'x-circle',
  logs: 'logs',
  trends: 'trend',
}

export const tabsOf = (repo: string): RepoTab[] =>
  repoTabs.filter((t) => t !== 'prs' || !repo.startsWith('local/'))

const plain = (value: RepoTab): TabSection<RepoTab> => ({ value, label: repoTabLabel[value] })

/** The tabs of a repository; its workflows are a view of its runs. */
export const sectionsOf = (repo: string): TabSection<RepoTab>[] => [
  plain('overview'),
  {
    ...plain('runs'),
    views: [
      { value: 'runs', label: 'All' },
      { value: 'workflows', label: 'By workflow' },
    ],
  },
  ...(tabsOf(repo).includes('prs') ? [plain('prs')] : []),
  plain('failures'),
  plain('insights'),
  plain('trends'),
  plain('logs'),
]
