import { createContext, useContext, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Icon } from './Icon'
import { Tip } from './Tip'

export type PageWidth = 'narrow' | 'wide' | 'full'

export type PageProps = {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  views?: ReactNode
  tools?: ReactNode
  width?: PageWidth
  className?: string
  children: ReactNode
}

const Nested = createContext(false)
const Tools = createContext<ReactNode>(null)
const Views = createContext<{ title: string; switcher: ReactNode } | null>(null)
const Hold = createContext<ReactNode>(null)
const Top = createContext<HTMLElement | null>(null)

/** Marks the pages mounted inside it as sections of a page that already has its own heading: each renders as a section with a second-level title. */
export const NestedPages = Nested.Provider

/** Controls the shell places beside the title of the top-level page, such as the dashboard variables. */
export const PageTools = Tools.Provider

/** The switch between the pages that share a menu entry, beside the title; the title is then the name of the entry, so it stays still. */
export const PageViews = Views.Provider

/** What the top-level page shows under its title in place of its own content, while there is nothing true to show yet. */
export const PageHold = Hold.Provider

/** The place in the top bar, right after the name of the page, that belongs to the page on screen. */
export const PageTop = Top.Provider

/** Puts its content in the place the top bar keeps for the page; without a top bar it stays where it is. */
export const InTopBar = ({ children }: { children: ReactNode }) => {
  const at = useContext(Top)
  return at ? createPortal(children, at) : children
}

/** A page with its head: the title, its `views`, the controls of the shell or its own `tools` in their place, and its `actions` at the end. */
export const Page = ({
  title,
  subtitle,
  actions,
  views: own,
  tools: ownTools,
  width = 'wide',
  className,
  children,
}: PageProps) => {
  const nested = useContext(Nested)
  const sharedTools = useContext(Tools)
  const tools = ownTools ?? sharedTools
  const shared = useContext(Views)
  const hold = useContext(Hold)
  const top = useContext(Top)
  const group = nested ? null : shared
  const shown = group?.title ?? title
  const views = own ?? group?.switcher
  const Root = nested ? 'section' : 'main'
  const Title = nested ? 'h2' : 'h1'
  const named = !nested && top !== null
  const heading = (
    <Title className={named ? 'visually-hidden' : 'page-title'} title={shown}>
      {shown}
    </Title>
  )
  const bar = Boolean(views || (tools && !nested) || actions)
  return (
    <Root
      className={['page', nested ? 'page-nested' : `page-${width}`, className ?? '']
        .filter(Boolean)
        .join(' ')}
    >
      {named && subtitle ? (
        <InTopBar>
          <Tip tip={subtitle} placement="below" align="start">
            <Icon name="info" size={14} label={`About ${shown}`} />
          </Tip>
        </InTopBar>
      ) : null}
      {named && !bar ? (
        heading
      ) : (
        <header className="page-head">
          <div className="page-titles">
            <div className="page-title-row">
              {heading}
              {views ? <div className="page-views">{views}</div> : null}
              {tools && !nested ? <div className="page-tools">{tools}</div> : null}
            </div>
            {subtitle && !named ? <p className="page-sub">{subtitle}</p> : null}
          </div>
          {actions ? <div className="page-actions">{actions}</div> : null}
        </header>
      )}
      {hold && !nested ? hold : children}
    </Root>
  )
}
