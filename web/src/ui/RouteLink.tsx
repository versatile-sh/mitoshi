import type { HTMLAttributes, MouseEvent } from 'react'
import { go, openInTab } from '../app/navigate'

export type RouteLinkProps = Omit<HTMLAttributes<HTMLButtonElement>, 'onClick'> & {
  to: string
  current?: boolean
  onNavigate?: () => void
}

/** In-app navigation as a button: no address bubble on hover, Ctrl or middle click still opens a new tab; `onNavigate` runs on every way of following it. */
export const RouteLink = ({ to, current, onNavigate, className, children, ...rest }: RouteLinkProps) => {
  const open = (e: MouseEvent) => {
    onNavigate?.()
    if (e.metaKey || e.ctrlKey) openInTab(to)
    else go(to)
  }
  const aux = (e: MouseEvent) => {
    if (e.button !== 1) return
    e.preventDefault()
    onNavigate?.()
    openInTab(to)
  }
  return (
    <button
      type="button"
      role="link"
      className={['route-link', className ?? ''].filter(Boolean).join(' ')}
      aria-current={current ? 'page' : undefined}
      {...rest}
      onClick={open}
      onAuxClick={aux}
    >
      {children}
    </button>
  )
}
