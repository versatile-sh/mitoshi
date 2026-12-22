import type { ReactNode } from 'react'
import './openRow.css'

/** One line of the facts beside an opened row: a name and its value. */
export const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="open-fact">
    <dt>{name}</dt>
    <dd>{children}</dd>
  </div>
)
