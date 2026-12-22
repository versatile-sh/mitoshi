import { createContext, useContext, type ReactNode } from 'react'

export type PageWidth = 'narrow' | 'wide' | 'full'

export type PageProps = {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  views?: ReactNode
  width?: PageWidth
  className?: string
  children: ReactNode
}

const Nested = createContext(false)
const Tools = createContext<ReactNode>(null)
const Views = createContext<{ title: string; switcher: ReactNode } | null>(null)
const Hold = createContext<ReactNode>(null)

/** Marks the pages mounted inside it as sections of a page that already has its own heading: each renders as a section with a second-level title. */
export const NestedPages = Nested.Provider

/** Controls the shell places beside the title of the top-level page, such as the dashboard variables. */
export const PageTools = Tools.Provider

/** The switch between the pages that share a menu entry, beside the title; the title is then the name of the entry, so it stays still. */
export const PageViews = Views.Provider

/** What the top-level page shows under its title in place of its own content, while there is nothing true to show yet. */
export const PageHold = Hold.Provider

export const Page = ({
  title,
  subtitle,
  actions,
  views: own,
  width = 'wide',
  className,
  children,
}: PageProps) => {
  const nested = useContext(Nested)
  const tools = useContext(Tools)
  const shared = useContext(Views)
  const hold = useContext(Hold)
  const group = nested ? null : shared
  const shown = group?.title ?? title
  const views = own ?? group?.switcher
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
            <Title className="page-title" title={shown}>
              {shown}
            </Title>
            {views ? <div className="page-views">{views}</div> : null}
            {tools && !nested ? <div className="page-tools">{tools}</div> : null}
          </div>
          {subtitle ? <p className="page-sub">{subtitle}</p> : null}
        </div>
        {actions ? <div className="page-actions">{actions}</div> : null}
      </header>
      {hold && !nested ? hold : children}
    </Root>
  )
}
