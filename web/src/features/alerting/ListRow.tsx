import type { ReactNode } from 'react'
import { Icon, RouteLink } from '../../ui'

export type ListRowProps = {
  /** The address that opens it beside the list. */
  to: string
  open: boolean
  /** True for a thing that is switched off, whose name is then muted. */
  off?: boolean
  mark?: ReactNode
  name: string
  /** An identifier after the name, in the code face. */
  code?: string
  sub?: ReactNode
  /** What stands at the end of the row: a state or a figure. */
  end?: ReactNode
  /** A control that works without opening the row, such as its switch. */
  control?: ReactNode
}

/** One row of a list of Alerting: a click anywhere but on its own control opens the thing beside the list, and the list stays as it is. */
export const ListRow = ({ to, open, off = false, mark, name, code, sub, end, control }: ListRowProps) => (
  <li className={['al-row', open ? 'is-open' : '', off ? 'is-off' : ''].filter(Boolean).join(' ')}>
    {mark ? <span className="al-mark">{mark}</span> : null}
    <div className="al-row-text">
      <span className="al-row-top">
        <RouteLink className="al-name row-link" to={to} current={open}>
          {name}
        </RouteLink>
        {code ? <span className="mono al-code">{code}</span> : null}
        {end ? <span className="al-end">{end}</span> : null}
      </span>
      {sub ? <span className="al-sub">{sub}</span> : null}
    </div>
    {control ? <div className="al-control">{control}</div> : null}
    <Icon name="chevron-right" size={14} className="al-go" />
  </li>
)
