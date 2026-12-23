import type { ReactNode } from 'react'
import { Tooltip } from './Tooltip'

export type KeyValueItem = {
  key: string
  value: ReactNode
  hint?: ReactNode
  code?: boolean
}

/** Label and value rows on one aligned grid, the note beside the value; `code` sets an identifier in mono. Stacks when its own width is narrow. */
export const KeyValueList = ({ items }: { items: KeyValueItem[] }) => (
  <dl className="kv">
    {items.map((i) => (
      <div key={i.key} className="kv-row">
        <dt className={i.code ? 'kv-key kv-code mono' : 'kv-key'}>
          <Tooltip title={i.key}>
            {(bind) => (
              <span {...bind} className="clip">
                {i.key}
              </span>
            )}
          </Tooltip>
        </dt>
        <dd className="kv-value">
          <span className="kv-val mono">{i.value}</span>
          {i.hint ? <span className="kv-hint">{i.hint}</span> : null}
        </dd>
      </div>
    ))}
  </dl>
)
