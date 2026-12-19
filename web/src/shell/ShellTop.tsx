import type { ReactNode } from 'react'
import { useRefreshBusy } from '../app/refresh'

/** The bar above the content; its progress line shows only while a click refresh settles, never for background polling. */
export const ShellTop = ({ children }: { children: ReactNode }) => {
  const fetching = useRefreshBusy()
  return (
    <div className="shell-top" {...(fetching ? { 'data-fetching': '' } : {})}>
      {children}
    </div>
  )
}
