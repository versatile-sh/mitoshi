import type { ReactNode } from 'react'

export type PageWidth = 'narrow' | 'wide' | 'full'

export type PageProps = {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  width?: PageWidth
  fit?: boolean
  className?: string
  children: ReactNode
}

export const Page = ({
  title,
  subtitle,
  actions,
  width = 'wide',
  fit = false,
  className,
  children,
}: PageProps) => (
  <main
    className={['page', `page-${width}`, fit ? 'page-fit' : '', className ?? ''].filter(Boolean).join(' ')}
  >
    <header className="page-head">
      <div className="page-titles">
        <h1 className="page-title">{title}</h1>
        {subtitle ? <p className="page-sub">{subtitle}</p> : null}
      </div>
      {actions ? <div className="page-actions">{actions}</div> : null}
    </header>
    {fit ? <div className="page-fill">{children}</div> : children}
  </main>
)
