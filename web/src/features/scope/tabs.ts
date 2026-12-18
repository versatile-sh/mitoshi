import { repoTabs, type RepoTab } from '../../app/route'
import type { IconName } from '../../ui'

export const repoTabLabel: Record<RepoTab, string> = {
  overview: 'Overview',
  pipelines: 'Pipelines',
  prs: 'Pull requests',
  insights: 'Insights',
  failures: 'Failures',
  logs: 'Logs',
  trends: 'Trends',
}

export const repoTabIcon: Record<RepoTab, IconName> = {
  overview: 'home',
  pipelines: 'workflow',
  prs: 'pr',
  insights: 'chart',
  failures: 'alert',
  logs: 'logs',
  trends: 'trend',
}

export const tabsOf = (repo: string): RepoTab[] =>
  repoTabs.filter((t) => t !== 'prs' || !repo.startsWith('local/'))
