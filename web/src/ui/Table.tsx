import type { ReactNode } from 'react'
import { Tip } from './Tip'

export type TableProps = {
  label?: string
  className?: string
  bleed?: boolean
  density?: 'default' | 'roomy' | 'tight'
  sticky?: boolean
  children: ReactNode
}

/** The one data table: scrolls sideways inside its own wrapper, so a wide table never widens the page; a `sticky` table leaves scrolling to its cell so the header sticks. */
export const Table = ({
  label,
  className,
  bleed = true,
  density = 'default',
  sticky = false,
  children,
}: TableProps) => {
  const cls = ['dt', density === 'default' ? '' : `is-${density}`, sticky ? 'is-sticky' : '', className ?? '']
    .filter(Boolean)
    .join(' ')
  return (
    <div
      className={['dt-wrap', bleed ? '' : 'is-flush', sticky ? 'is-sticky' : ''].filter(Boolean).join(' ')}
    >
      <table className={cls} {...(label ? { 'aria-label': label } : {})}>
        {children}
      </table>
    </div>
  )
}

export type ThProps = { tip?: ReactNode; num?: boolean; className?: string; children: ReactNode }

/** A column header: `num` right-aligns a numeric column, `tip` explains the column in a tooltip. */
export const Th = ({ tip, num = false, className, children }: ThProps) => {
  const cls = [num ? 'col-num' : '', className ?? ''].filter(Boolean).join(' ')
  return (
    <th scope="col" {...(cls ? { className: cls } : {})}>
      {tip ? <Tip tip={tip}>{children}</Tip> : children}
    </th>
  )
}
