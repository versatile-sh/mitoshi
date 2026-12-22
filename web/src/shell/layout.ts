import type { Route } from '../app/route'
import type { Viewport } from './useViewport'

export type NavMode = 'drawer' | 'expanded' | 'rail'

/** The one rule for how the navigation shows: a drawer on a phone, the full sidebar on a wide screen unless folded, a rail otherwise. */
export const navModeOf = (viewport: Viewport, collapsed: boolean): NavMode =>
  viewport === 'narrow' ? 'drawer' : viewport === 'wide' && !collapsed ? 'expanded' : 'rail'

const UNTIMED: ReadonlySet<Route['name']> = new Set([
  'run',
  'pr',
  'prs',
  'local',
  'profile',
  'settings',
  'alerting',
  'rules',
  'sinks',
  'login',
  'setup',
  'notfound',
])

/** Whether what a route shows depends on the time range, so that the top bar offers it. */
export const readsTimeRange = (route: Route): boolean =>
  !UNTIMED.has(route.name) &&
  !(route.name === 'repo' && route.tab === 'prs') &&
  !(route.name === 'e2e' && route.test !== undefined)

export type Frame = 'fit' | 'flow'

/** The one rule for which route is pinned to the viewport: the fleet home. Every other page says with its own panels what fills the screen. */
export const frameOf = (route: Route): Frame => (route.name === 'overview' ? 'fit' : 'flow')
