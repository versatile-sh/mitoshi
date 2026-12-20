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
  yaml: string
}

/** One alerting item as a row of id, text and actions: its title and current state, a short explanation, and a copyable YAML snippet behind the toggle in the actions column. */
export const Item = ({ id, title, summary, state, facts, yaml }: ItemProps) => (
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
      {facts ? <p className="al-facts">{facts}</p> : null}
    </div>
    <YamlSnippet code={yaml} label={`${id} YAML`} />
  </li>
)

/** A named group of alert rules. */
export const Section = ({
  id,
  title,
  count,
  blurb,
  children,
}: {
  id?: string
  title: string
  count: number
  blurb?: string
  children: ReactNode
}) => (
  <section id={id} className={id ? 'al-section section-anchor' : 'al-section'}>
    <h3 className="al-h">
      {title} <span className="muted mono">{count}</span>
    </h3>
    {blurb ? <p className="al-blurb muted">{blurb}</p> : null}
    <ul className="al-list">{children}</ul>
  </section>
)

/** Configuration file and restart guidance for read-only alert rules. */
export const ConfigHint = ({ file }: { file: string }) => (
  <p className="al-note">
    <Icon name="info" size={14} />
    <span>
      Edit <code>{file || 'mitoshi.yaml'}</code> and restart <code>mitoshi serve</code> to apply changes.
      {file ? '' : ' Built-in defaults are in use.'}
    </span>
  </p>
)
