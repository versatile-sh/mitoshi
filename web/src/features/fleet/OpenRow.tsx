import { useId, useState, type ReactNode } from 'react'
import { Collapse, Icon } from '../../ui'
import './openRow.css'

export type OpenRowProps = {
  head: ReactNode
  figures?: ReactNode
  className?: string
  context?: string
  defaultOpen?: boolean
  children: ReactNode
}

/** A line of a list that opens in place: a chevron, what it is and its figures; its content is drawn once it was opened.
 * `context` is the address of the thing it is about, for the menu of a right click. */
export const OpenRow = ({
  head,
  figures,
  className = '',
  context,
  defaultOpen = false,
  children,
}: OpenRowProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const [opened, setOpened] = useState(defaultOpen)
  const id = useId()
  const toggle = (): void => {
    setOpened(true)
    setOpen((o) => !o)
  }
  return (
    <li className={`open-item ${className}`.trim()}>
      <h3 className="open-title" data-context={context}>
        <button
          type="button"
          className="open-toggle"
          aria-expanded={open}
          aria-controls={id}
          onClick={toggle}
        >
          <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
          {head}
        </button>
        {figures ? (
          <span className="open-figures" onClick={toggle}>
            {figures}
          </span>
        ) : null}
      </h3>
      <Collapse open={open} id={id}>
        {opened ? children : null}
      </Collapse>
    </li>
  )
}
