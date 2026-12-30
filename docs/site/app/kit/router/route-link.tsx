import { useState, type ComponentProps } from 'react'
import { Link, PrefetchPageLinks } from 'react-router'

type RouteLinkProps = Omit<ComponentProps<typeof Link>, 'to' | 'prefetch'> & { to: string }

/** The link of the router. It loads its page when a reader reaches for it and stays the same element while it does: the `prefetch` of the router makes a new element, and every picture inside starts again. */
export function RouteLink({ to, onPointerEnter, onFocus, onTouchStart, ...rest }: RouteLinkProps) {
  const [reached, setReached] = useState(false)
  const reach = () => setReached(true)
  return (
    <>
      <Link
        {...rest}
        to={to}
        onPointerEnter={(event) => (reach(), onPointerEnter?.(event))}
        onFocus={(event) => (reach(), onFocus?.(event))}
        onTouchStart={(event) => (reach(), onTouchStart?.(event))}
      />
      {reached && to.startsWith('/') && <PrefetchPageLinks page={to} />}
    </>
  )
}
