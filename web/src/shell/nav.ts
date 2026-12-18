import type { RepoTab, Route } from '../app/route'
import type { IconName } from '../ui'

export type NavId =
  | 'overview'
  | 'runs'
  | 'prs'
  | 'repos'
  | 'local'
  | 'insights'
  | 'failures'
  | 'logs'
  | 'trends'
  | 'alerting'
  | 'access'
  | 'audit'
  | 'policy'
  | 'compliance'
  | 'integrations'
  | 'settings'

export type NavItem = {
  id: NavId
  label: string
  description: string
  icon: IconName
  admin?: boolean
}

export type NavSection = { id: string; title: string | null; icon: IconName; items: NavItem[] }

export const navSections: NavSection[] = [
  {
    id: 'home',
    title: null,
    icon: 'home',
    items: [
      {
        id: 'overview',
        label: 'Home',
        description: 'Runs, failures, duration and cost of every followed repository at a glance.',
        icon: 'home',
      },
    ],
  },
  {
    id: 'observe',
    title: 'Observe',
    icon: 'grid',
    items: [
      {
        id: 'runs',
        label: 'Pipelines',
        description: 'Workflow runs of one repository, live, with jobs and steps.',
        icon: 'workflow',
      },
      {
        id: 'prs',
        label: 'Pull requests',
        description: 'Pull requests with the state of their checks, wall time and resources.',
        icon: 'pr',
      },
      {
        id: 'repos',
        label: 'Repositories',
        description: 'Followed repositories with health, success rate and median duration.',
        icon: 'repo',
      },
      {
        id: 'local',
        label: 'Local runs',
        description: 'Commands you ran on this machine, measured like any other pipeline.',
        icon: 'terminal',
      },
    ],
  },
  {
    id: 'analyze',
    title: 'Analyze',
    icon: 'chart',
    items: [
      {
        id: 'insights',
        label: 'Insights',
        description: 'Findings of every detector, grouped, with the time they could save.',
        icon: 'chart',
      },
      {
        id: 'failures',
        label: 'Failures',
        description: 'Failed runs and what went wrong, ready to diagnose.',
        icon: 'alert',
      },
      {
        id: 'logs',
        label: 'Logs explorer',
        description: 'Search log lines across runs with filters, facets and a histogram.',
        icon: 'logs',
      },
      {
        id: 'trends',
        label: 'Trends',
        description: 'How duration and failure rate move over time, per repository and workflow.',
        icon: 'trend',
      },
      {
        id: 'alerting',
        label: 'Alerting',
        description: 'Detector rules, notification sinks and the thresholds that raise findings.',
        icon: 'bell',
      },
    ],
  },
  {
    id: 'admin',
    title: 'Administration',
    icon: 'sliders',
    items: [
      {
        id: 'access',
        label: 'Access',
        description: 'Roles and policy: who may read which repository.',
        icon: 'key',
        admin: true,
      },
      {
        id: 'audit',
        label: 'Audit log',
        description: 'Who read what and who signed in, in team mode.',
        icon: 'shield',
        admin: true,
      },
      {
        id: 'policy',
        label: 'Policy',
        description: 'The access rules as code, with a dry run for any subject, action and repository.',
        icon: 'code',
        admin: true,
      },
      {
        id: 'compliance',
        label: 'Compliance',
        description: 'Build version, provenance, SBOM and dependency policy of this server.',
        icon: 'book',
        admin: true,
      },
      {
        id: 'integrations',
        label: 'Integrations',
        description: 'MCP server and its connected clients, GitHub App and webhook, notification sinks.',
        icon: 'code',
      },
    ],
  },
]

export const settingsItem: NavItem = {
  id: 'settings',
  label: 'Settings',
  description: 'Followed repositories, polling, detectors, display, data and tokens.',
  icon: 'sliders',
}

export const allNavItems: NavItem[] = [...navSections.flatMap((s) => s.items), settingsItem]

export const navItem = (id: NavId): NavItem | undefined => allNavItems.find((i) => i.id === id)

const tabNav: Record<RepoTab, NavId> = {
  overview: 'repos',
  pipelines: 'runs',
  prs: 'prs',
  insights: 'insights',
  failures: 'failures',
  logs: 'logs',
  trends: 'trends',
}

export const navIdOf = (r: Route): NavId => {
  switch (r.name) {
    case 'run':
      return 'runs'
    case 'pr':
      return 'prs'
    case 'alerting':
    case 'rules':
    case 'sinks':
      return 'alerting'
    case 'login':
      return 'overview'
    case 'repo':
      return tabNav[r.tab]
    default:
      return r.name
  }
}

export const navRoute = (id: NavId, repo: string): Route => {
  switch (id) {
    case 'runs':
      return { name: 'repo', repo, tab: 'pipelines' }
    case 'prs':
      return { name: 'repo', repo, tab: 'prs' }
    case 'insights':
    case 'failures':
    case 'logs':
    case 'trends':
      return { name: 'repo', repo, tab: id }
    default:
      return { name: id }
  }
}

export const visibleSections = (isAdmin: boolean): NavSection[] =>
  navSections.flatMap((s) => {
    const items = s.items.filter((i) => !i.admin || isAdmin)
    return items.length > 0 ? [{ ...s, items }] : []
  })

export const sectionOf = (id: NavId): string | undefined =>
  navSections.find((s) => s.items.some((i) => i.id === id))?.id
