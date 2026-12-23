import { useId, type ReactNode } from 'react'
import { Collapse } from '../../ui'
import { Caret } from '../run/Caret'
import './fold.css'

export type FoldProps = {
  open: boolean
  onFold: () => void
  label: string
  mark: ReactNode
  name: ReactNode
  leads: boolean
  end?: ReactNode
  foot?: ReactNode
  children: ReactNode
}

/** An entry of a list that holds a list itself: the arrow, named `label` for a screen reader, opens it where it stands, and its name leads to the thing when it `leads` somewhere. */
export const Fold = ({ open, onFold, label, mark, name, leads, end, foot, children }: FoldProps) => {
  const body = useId()
  return (
    <li className="fold">
      <div className={leads ? 'fold-head is-link' : 'fold-head'}>
        <button
          type="button"
          className="fold-arrow"
          aria-expanded={open}
          aria-controls={body}
          aria-label={label}
          onClick={onFold}
        >
          <Caret open={open} />
        </button>
        {mark}
        {name}
        <span className="fold-end">{end}</span>
        <span className="fold-foot">{foot}</span>
      </div>
      <Collapse open={open} id={body}>
        {children}
      </Collapse>
    </li>
  )
}
