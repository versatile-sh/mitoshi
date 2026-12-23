import { Badge } from '../../ui'
import { Reach } from './Reach'
import type { GrantRow } from './types'
import { roleName, roleTone, sourceText } from './words'

/** The roles of a person: how far each one reaches and which line gave it. */
export const Grants = ({ grants, className = 'st-lines' }: { grants: GrantRow[]; className?: string }) => (
  <ul className={className}>
    {grants.map((g) => (
      <li key={`${g.role} ${g.source}`}>
        <Badge tone={roleTone(g.role)}>{roleName(g.role)}</Badge> for <Reach repos={g.repos} />,{' '}
        <span className="st-whole">from {sourceText(g.source)}</span>
      </li>
    ))}
  </ul>
)
