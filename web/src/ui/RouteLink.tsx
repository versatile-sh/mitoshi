import type { AnchorHTMLAttributes, MouseEvent } from 'react'
import { go } from '../app/navigate'

export type RouteLinkProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'onClick' | 'href'> & {
  to: string
  current?: boolean
  onNavigate?: () => void
}

const plain = (e: MouseEvent): boolean =>
  e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey

/** In-app navigation as a real anchor: a plain click goes through the router, every other click or gesture is the browser's own (new tab, new window, copy address). */
export const RouteLink = ({ to, current, onNavigate, className, children, ...rest }: RouteLinkProps) => {
  const open = (e: MouseEvent<HTMLAnchorElement>) => {
    onNavigate?.()
    if (!plain(e)) return
    e.preventDefault()
    go(to)
  }
  const aux = (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.button === 1) onNavigate?.()
  }
  return (
    <a
      href={to}
      className={['route-link', className ?? ''].filter(Boolean).join(' ')}
      aria-current={current ? 'page' : undefined}
      {...rest}
      onClick={open}
      onAuxClick={aux}
    >
      {children}
    </a>
  )
}
