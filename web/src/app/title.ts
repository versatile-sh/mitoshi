import { repoTabLabel } from '../features/scope/tabs'
import type { Route } from './route'

const APP = 'Mitoshi'

const pages = {
  overview: 'Home',
  repos: 'Repositories',
  local: 'Local runs',
  alerting: 'Alerting',
  access: 'Access',
  audit: 'Audit log',
  policy: 'Policy',
  compliance: 'Compliance',
  integrations: 'Integrations',
  settings: 'Settings',
  login: 'Sign in',
  runs: 'Pipelines',
  prs: 'Pull requests',
  rules: 'Alerting',
  sinks: 'Alerting',
} as const

const capital = (word: string): string => word.charAt(0).toUpperCase() + word.slice(1)

const parts = (route: Route, workflow: string | undefined): string[] => {
  switch (route.name) {
    case 'run':
      return [`Run #${route.id}`, workflow || route.repo]
    case 'pr':
      return [`Pull request #${route.number}`, route.repo]
    case 'repo':
      return [repoTabLabel[route.tab], route.repo]
    case 'runs':
    case 'prs':
      return [pages[route.name], route.repo]
    case 'alerting':
      return [pages.alerting, ...(route.tab ? [capital(route.tab)] : [])]
    case 'settings':
      return [pages.settings, ...(route.tab ? [capital(route.tab)] : [])]
    default:
      return [pages[route.name]]
  }
}

/** The document title of a route: the page, then its repository or workflow, then the product. */
export const titleOf = (route: Route, workflow?: string): string =>
  [...parts(route, workflow).filter(Boolean), APP].join(' · ')
