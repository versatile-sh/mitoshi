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
      return [workflow || route.repo, `Run #${route.id}`]
    case 'pr':
      return [route.repo, `Pull request #${route.number}`]
    case 'repo':
      return [route.repo, repoTabLabel[route.tab]]
    case 'runs':
    case 'prs':
      return [route.repo, pages[route.name]]
    case 'alerting':
      return [pages.alerting, ...(route.tab ? [capital(route.tab)] : [])]
    case 'settings':
      return [pages.settings, ...(route.tab ? [capital(route.tab)] : [])]
    default:
      return [pages[route.name]]
  }
}

/** The document title of a route: the product, then the repository or workflow, then the page. */
export const titleOf = (route: Route, workflow?: string): string =>
  [APP, ...parts(route, workflow).filter(Boolean)].join(' · ')
