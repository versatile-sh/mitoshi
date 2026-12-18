import type { Route } from '../app/route'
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
        description:
          'Detector rules and where findings are delivered: step summary, pull request comment, webhook.',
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
    ],
  },
]

export const settingsItem: NavItem = {
  id: 'settings',
  label: 'Settings',
  description: 'Thresholds, rules, outputs and dashboard panels, read only.',
  icon: 'sliders',
}

export const allNavItems: NavItem[] = navSections.flatMap((s) => s.items)

export const navItem = (id: NavId): NavItem | undefined => allNavItems.find((i) => i.id === id)

export const navIdOf = (r: Route): NavId => {
  switch (r.name) {
    case 'run':
      return 'runs'
    case 'pr':
      return 'prs'
    case 'rules':
    case 'sinks':
      return 'alerting'
    default:
      return r.name
  }
}

export const navRoute = (id: NavId, repo: string): Route => {
  switch (id) {
    case 'runs':
      return { name: 'runs', repo }
    case 'prs':
      return { name: 'prs', repo }
    case 'alerting':
      return { name: 'rules' }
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
