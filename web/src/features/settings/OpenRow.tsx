import { useId, type ReactNode } from 'react'
import { Collapse, Icon } from '../../ui'
import { settingId, useShownSetting } from './settingAnchor'

export type OpenRowProps = {
  id: string
  label: ReactNode
  /** An identifier after the name, in the code face. */
  code?: string
  help?: ReactNode
  open: boolean
  onToggle: () => void
  /** A control that works without opening the row, such as its switch. */
  control?: ReactNode
  aside?: ReactNode
  children: ReactNode
}

/** A row that opens under itself: a click anywhere on it but its own control shows what it holds, and nothing else on the page is replaced. */
export const OpenRow = ({
  id,
  label,
  code,
  help,
  open,
  onToggle,
  control,
  aside,
  children,
}: OpenRowProps) => {
  const row = useShownSetting(id)
  const body = useId()
  return (
    <div className="st-open" data-open={open}>
      <div ref={row} id={settingId(id)} className="st-row is-open">
        <div className="st-text">
          <button
            type="button"
            className="st-opener"
            aria-expanded={open}
            aria-controls={body}
            onClick={onToggle}
          >
            <Icon name="chevron" size={14} />
            <span className="st-name">{label}</span>
            {code ? <span className="mono st-code">{code}</span> : null}
          </button>
          {help ? <span className="st-help">{help}</span> : null}
        </div>
        <div className="st-control">{control}</div>
        <div className="st-aside">{aside}</div>
      </div>
      <Collapse open={open} id={body}>
        <div className="st-inside">{open ? children : null}</div>
      </Collapse>
    </div>
  )
}
