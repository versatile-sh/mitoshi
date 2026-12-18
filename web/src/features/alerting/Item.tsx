import type { ReactNode } from 'react'
import { Icon } from '../../ui'
import { CodeBlock } from '../local/CodeBlock'

export type ItemProps = {
  id: string
  title: string
  summary: ReactNode
  state: ReactNode
  facts?: ReactNode
  yaml: string
}

/** One alerting item: its id and title, a one-line explanation, its current state and a copyable YAML snippet. */
export const Item = ({ id, title, summary, state, facts, yaml }: ItemProps) => (
  <li className="al-item">
    <div className="al-item-head">
      <span className="mono al-id">{id}</span>
      <span className="al-title" title={title}>
        {title}
      </span>
      <span className="al-state">{state}</span>
    </div>
    <p className="al-summary">{summary}</p>
    {facts ? <p className="al-facts">{facts}</p> : null}
    <details className="al-yaml">
      <summary>
        <Icon name="chevron-right" size={12} />
        YAML snippet
      </summary>
      <CodeBlock code={yaml} label={`${id} YAML`} />
    </details>
  </li>
)

export const Section = ({
  title,
  count,
  blurb,
  children,
}: {
  title: string
  count: number
  blurb?: string
  children: ReactNode
}) => (
  <section className="al-section">
    <h3 className="al-h">
      {title} <span className="muted mono">{count}</span>
    </h3>
    {blurb ? <p className="al-blurb muted">{blurb}</p> : null}
    <ul className="al-list">{children}</ul>
  </section>
)

export const ConfigHint = ({ file }: { file: string }) => (
  <p className="al-note">
    <Icon name="info" size={14} />
    <span>
      Read only. These are set in <code>{file || 'mitoshi.yaml'}</code>
      {file ? '' : ' (no file is loaded, so the built-in defaults apply)'}; edit it and restart{' '}
      <code>mitoshi serve</code>. Each item has the snippet to copy.
    </span>
  </p>
)
