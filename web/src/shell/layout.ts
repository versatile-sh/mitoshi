import type { Viewport } from './useViewport'

export type NavMode = 'drawer' | 'expanded' | 'rail'

/** The one rule for how the navigation shows: a drawer on a phone, the full sidebar on a wide screen unless folded, a rail otherwise. */
export const navModeOf = (viewport: Viewport, collapsed: boolean): NavMode =>
  viewport === 'narrow' ? 'drawer' : viewport === 'wide' && !collapsed ? 'expanded' : 'rail'
