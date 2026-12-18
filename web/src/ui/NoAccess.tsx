import { Cell } from './Cell'
import { Empty } from './Skeleton'

export type NoAccessProps = { cell: string; what: string; need: string; roles: string }

/** The cell shown when the server answers that the signed-in person may not read or manage something. */
export const NoAccess = ({ cell, what, need, roles }: NoAccessProps) => (
  <Cell title={cell}>
    <Empty title={`You do not have access to ${what}`}>
      {need} needs the {roles} role on this server. Ask an administrator for access.
    </Empty>
  </Cell>
)
