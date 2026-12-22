import type { ReactNode } from 'react'
import { Icon } from '../../ui'
import { YamlSnippet } from './YamlSnippet'

/** Content and configuration of an alert rule. */
export type ItemProps = {
  id: string
  title: string
  summary: ReactNode
  state: ReactNode
  facts?: ReactNode
  actions?: ReactNode
  yaml?: string | undefined
}

/** One alerting item as a row of id, text and actions: its title and current state, a short explanation, what can be done with it, and a copyable YAML snippet behind the toggle in the actions column. */
export const Item = ({ id, title, summary, state, facts, actions, yaml }: ItemProps) => (
  <li className="al-item">
    <span className="mono al-id">{id}</span>
    <div className="al-text">
      <div className="al-name-state">
        <span className="al-title" title={title}>
          {title}
        </span>
        <span className="al-state">{state}</span>
      </div>
      <p className="al-summary">{summary}</p>
      {facts ? <div className="al-facts">{facts}</div> : null}
      {actions ? <div className="al-actions">{actions}</div> : null}
    </div>
    {yaml ? <YamlSnippet code={yaml} label={`${id} YAML`} /> : null}
  </li>
)

/** A named group of alert rules. */
export const Section = ({
  id,
  title,
  count,
  blurb,
  actions,
  children,
}: {
  id?: string
  title: string
  count: number
  blurb?: string
  actions?: ReactNode
  children: ReactNode
}) => (
  <section id={id} className={id ? 'al-section section-anchor' : 'al-section'}>
    <h3 className="al-h">
      {title} <span className="muted mono">{count}</span>
      {actions ? <span className="al-h-actions">{actions}</span> : null}
    </h3>
    {blurb ? <p className="al-blurb muted">{blurb}</p> : null}
    <ul className="al-list">{children}</ul>
  </section>
)

/** Why a part of this page cannot be changed here. */
export const ReadOnly = ({ reason }: { reason: string | undefined }) =>
  reason ? (
    <p className="al-note">
      <Icon name="info" size={14} />
      <span>{reason}</span>
    </p>
  ) : null
