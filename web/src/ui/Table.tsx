import { useRef, type CSSProperties, type ReactNode } from 'react'
import { Icon } from './Icon'
import { useRows } from './rows'
import { Tip } from './Tip'

export type TableProps = {
  label?: string
  className?: string
  bleed?: boolean
  density?: 'default' | 'roomy' | 'tight'
  sticky?: boolean | 'wide'
  stack?: boolean | 'lines'
  style?: CSSProperties
  children: ReactNode
}

/**
 * The one data table: its rows glide to their new place when it is sorted, filtered or refreshed. It scrolls sideways inside its own wrapper; `stack` lays rows on `--dt-cols` and folds each into a labelled card when narrow.
 * With `stack="lines"` a narrow row is lines of plain facts instead, each with its `unit` behind it; the cells `col-lead` stand first. `--row` is the height of a row that is not drawn yet.
 * `sticky` pins the head and lets the table overflow, so it must fit; `sticky="wide"` pins it above a 56rem page and scrolls sideways below.
 */
export const Table = ({
  label,
  className,
  bleed = true,
  density = 'default',
  sticky = false,
  stack = false,
  style,
  children,
}: TableProps) => {
  const table = useRef<HTMLTableElement>(null)
  useRows(() => table.current, children)
  const cls = [
    'dt',
    density === 'default' ? '' : `is-${density}`,
    sticky ? 'is-sticky' : '',
    stack ? 'is-stack' : '',
    stack === 'lines' ? 'is-lines' : '',
    className ?? '',
  ]
    .filter(Boolean)
    .join(' ')
  return (
    <div
      className={[
        'dt-wrap',
        bleed ? '' : 'is-flush',
        sticky ? 'is-sticky' : '',
        sticky === 'wide' ? 'is-sticky-wide' : '',
        stack ? 'is-stack' : '',
      ]
        .filter(Boolean)
        .join(' ')}
    >
      <table ref={table} className={cls} style={style} {...(label ? { 'aria-label': label } : {})}>
        {children}
      </table>
    </div>
  )
}

export type SortDir = 'asc' | 'desc'

export type SortButtonProps = { dir: SortDir | null; onClick: () => void; children: ReactNode }

/** A header label that sorts its column when pressed; the arrow box is always reserved so the header never shifts. */
export const SortButton = ({ dir, onClick, children }: SortButtonProps) => (
  <button type="button" className={dir ? 'dt-sort is-active' : 'dt-sort'} onClick={onClick}>
    {children}
    <span className="dt-sort-icon" aria-hidden="true">
      {dir ? <Icon name={dir === 'asc' ? 'arrow-up' : 'arrow-down'} size={12} /> : null}
    </span>
  </button>
)

export type ThProps = {
  tip?: ReactNode
  num?: boolean
  className?: string
  sorted?: SortDir | null
  onSort?: () => void
  children: ReactNode
}

type AriaSort = 'none' | 'ascending' | 'descending'

const ariaSort = (sorted: SortDir | null | undefined): { 'aria-sort'?: AriaSort } => {
  if (sorted === undefined) return {}
  return { 'aria-sort': sorted === null ? 'none' : sorted === 'asc' ? 'ascending' : 'descending' }
}

/** A column header: `num` right-aligns a numeric column, `tip` explains it in a tooltip, `onSort` makes the label a sort button and `sorted` sets aria-sort. */
export const Th = ({ tip, num = false, className, sorted, onSort, children }: ThProps) => {
  const cls = [num ? 'col-num' : '', className ?? ''].filter(Boolean).join(' ')
  const label = onSort ? (
    <SortButton dir={sorted ?? null} onClick={onSort}>
      {children}
    </SortButton>
  ) : (
    children
  )
  return (
    <th scope="col" {...(cls ? { className: cls } : {})} {...ariaSort(sorted)}>
      {tip ? <Tip tip={tip}>{label}</Tip> : label}
    </th>
  )
}

export type TdProps = {
  label?: string
  unit?: string | undefined
  className?: string
  children?: ReactNode
}

/** A body cell; `label` names its column and shows above the value when the stacked table folds a row into a card, and `unit` stands behind the value when it folds into lines. */
export const Td = ({ label, unit, className, children }: TdProps) => (
  <td
    {...(className ? { className } : {})}
    {...(label ? { 'data-label': label } : {})}
    {...(unit ? { 'data-unit': unit } : {})}
  >
    {children}
  </td>
)
