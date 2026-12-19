import type { ReactNode } from 'react'
import { useAnyFetching } from './refresh'

/** The bar above the content; it alone follows the fetch state, so a query starting or settling never re-renders the shell around it. */
export const ShellTop = ({ children }: { children: ReactNode }) => {
  const fetching = useAnyFetching()
  return (
    <div className="shell-top" {...(fetching ? { 'data-fetching': '' } : {})}>
      {children}
    </div>
  )
}
