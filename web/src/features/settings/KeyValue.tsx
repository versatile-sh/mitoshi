import type { ReactNode } from 'react'

export type KeyValueItem = { key: string; value: ReactNode; hint?: string }

/** Key, value and optional one-line hint rows; stacks on a narrow page. */
export const KeyValueList = ({ items }: { items: KeyValueItem[] }) => (
  <dl className="kv">
    {items.map((i) => (
      <div key={i.key} className="kv-row">
        <dt className="kv-key mono" title={i.key}>
          {i.key}
        </dt>
        <dd className="kv-value">
          <span className="kv-val mono">{i.value}</span>
          {i.hint ? <span className="kv-hint muted">{i.hint}</span> : null}
        </dd>
      </div>
    ))}
  </dl>
)
