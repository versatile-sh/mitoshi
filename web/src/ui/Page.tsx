import { createContext, useContext, type ReactNode } from 'react'

export type PageWidth = 'narrow' | 'wide' | 'full'

export type PageProps = {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  width?: PageWidth
  className?: string
  children: ReactNode
}

const Nested = createContext(false)
const Tools = createContext<ReactNode>(null)

/** Marks the pages mounted inside it as sections of a page that already has its own heading: each renders as a section with a second-level title. */
export const NestedPages = Nested.Provider

/** Controls the shell places beside the title of the top-level page, such as the dashboard variables. */
export const PageTools = Tools.Provider

export const Page = ({ title, subtitle, actions, width = 'wide', className, children }: PageProps) => {
  const nested = useContext(Nested)
  const tools = useContext(Tools)
  const Root = nested ? 'section' : 'main'
  const Title = nested ? 'h2' : 'h1'
  return (
    <Root
      className={['page', nested ? 'page-nested' : `page-${width}`, className ?? '']
        .filter(Boolean)
        .join(' ')}
    >
      <header className="page-head">
        <div className="page-titles">
          <div className="page-title-row">
            <Title className="page-title" title={title}>
              {title}
            </Title>
            {tools && !nested ? <div className="page-tools">{tools}</div> : null}
          </div>
          {subtitle ? <p className="page-sub">{subtitle}</p> : null}
        </div>
        {actions ? <div className="page-actions">{actions}</div> : null}
      </header>
      {children}
    </Root>
  )
}
