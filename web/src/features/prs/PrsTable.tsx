import { useContext, useMemo, type MouseEvent } from 'react'
import { useRowsAhead } from '../../api/ahead'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { OrgScope, Table, Th } from '../../ui'
import { columnsOf } from './columns'
import { prKey } from './derive'
import { toggleSort, type PrSort, type PrSortKey } from './list'
import { PrRow, rowOf } from './PrRow'
import { prFirst } from './tabsAhead'
import type { PrSummary } from './types'
import '../run/parts.css'

export type PrsTableProps = {
  prs: readonly PrSummary[]
  loaded: readonly PrSummary[]
  sort: PrSort
  onSort: (sort: PrSort) => void
  showRepo?: boolean
}

const rowAt = ({ target }: MouseEvent): number =>
  target instanceof Element && !target.closest('a:not(.row-link)')
    ? (target.closest('tr')?.sectionRowIndex ?? -1)
    : -1

/** Pull requests in the order they are handed in, with how each one stands; `showRepo` adds the repository column for a list that spans repositories. Hand in the same array while nothing changed.
 * `loaded` are all that the search and the filters chose from: they say how wide the columns are. */
export const PrsTable = ({ prs, loaded, sort, onSort, showRepo = false }: PrsTableProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const org = useContext(OrgScope)
  const columns = useMemo(() => columnsOf(loaded, org), [loaded, org])
  const { rows, waiting } = useFirstRows(prs, prKey)
  const aim = useRowsAhead(prKey, prFirst)
  const head = (key: PrSortKey) => ({
    sorted: sort.key === key ? sort.dir : null,
    onSort: () => onSort(toggleSort(sort, key)),
  })
  return (
    <Table
      className={showRepo ? 'prs-table has-repo' : 'prs-table'}
      label="Pull requests"
      sticky
      stack="lines"
      style={columns}
    >
      <thead>
        <tr>
          <Th className="col-main">Pull request</Th>
          {showRepo ? (
            <Th className="col-repo" {...head('repo')}>
              Repository
            </Th>
          ) : null}
          <Th
            tip="What it needs next and why. Sorted, the ones with a failed check, a conflict or a change request come first."
            {...head('needs')}
          >
            State
          </Th>
          <Th tip="The checks that passed on its latest commit, out of those that were not skipped">
            Checks
          </Th>
          <Th num className="col-opened" {...head('opened')}>
            Opened
          </Th>
          <Th num tip="When it last changed: a commit, a comment, a label or a review" {...head('updated')}>
            Updated
          </Th>
        </tr>
      </thead>
      <tbody
        style={roomFor(waiting)}
        onPointerMove={(e) => aim(e.pointerType === 'touch' ? null : (rows[rowAt(e)] ?? null))}
        onPointerLeave={() => aim(null)}
        onClick={(e) => aim(rows[rowAt(e)] ?? null, true)}
      >
        {rows.map((p) => (
          <PrRow key={prKey(p)} {...rowOf(p, now)} showRepo={showRepo} />
        ))}
      </tbody>
    </Table>
  )
}
