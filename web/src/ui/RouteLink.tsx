import type { AnchorHTMLAttributes, MouseEvent, SyntheticEvent } from 'react'
import { addressOf, placeOf } from '../app/address'
import { go } from '../app/navigate'

export type RouteLinkProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'onClick' | 'href'> & {
  to: string
  current?: boolean
  onNavigate?: () => void
}

const plain = (e: MouseEvent): boolean =>
  e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey

/** In-app navigation as a real anchor: a plain click goes through the router, every other click or gesture is the browser's own (new tab, new window, copy address).
 * Its address takes along what every page has in common, such as the time range, at the moment someone reaches for it, so that no link is drawn again when that changes.
 * One that says a filter itself keeps its own words for its menu. */
export const RouteLink = ({ to, current, onNavigate, className, children, ...rest }: RouteLinkProps) => {
  const open = (e: MouseEvent<HTMLAnchorElement>) => {
    onNavigate?.()
    if (!plain(e)) return
    e.preventDefault()
    go(to)
  }
  const complete = (e: SyntheticEvent<HTMLAnchorElement>) => {
    e.currentTarget.setAttribute('href', addressOf(to))
  }
  const aux = (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.button === 1) onNavigate?.()
  }
  return (
    <a
      href={to}
      className={['route-link', className ?? ''].filter(Boolean).join(' ')}
      aria-current={current ? 'page' : undefined}
      data-context={placeOf(to) === to ? undefined : to}
      {...rest}
      onPointerDownCapture={complete}
      onKeyDownCapture={complete}
      onContextMenuCapture={complete}
      onClick={open}
      onAuxClick={aux}
    >
      {children}
    </a>
  )
}
