import type { ReactNode } from 'react'

export type PageWidth = 'narrow' | 'wide' | 'full'

export type PageProps = {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  width?: PageWidth
  className?: string
  children: ReactNode
}

export const Page = ({ title, subtitle, actions, width = 'wide', className, children }: PageProps) => (
  <main className={['page', `page-${width}`, className ?? ''].filter(Boolean).join(' ')}>
    <header className="page-head">
      <div className="page-titles">
        <h1 className="page-title">{title}</h1>
        {subtitle ? <p className="page-sub">{subtitle}</p> : null}
      </div>
      {actions ? <div className="page-actions">{actions}</div> : null}
    </header>
    {children}
  </main>
)
