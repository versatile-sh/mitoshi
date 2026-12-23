import { useMemo, useState } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { SortButton, Table, Th } from '../../ui'
import { DEFAULT_PR_SORT, prKey, sortPrs, toggleSort, type PrSort, type PrSortKey } from './derive'
import { PrRow, rowOf } from './PrRow'
import type { PrSummary } from './types'
import '../run/parts.css'

export type PrsTableProps = { prs: readonly PrSummary[]; showRepo?: boolean }

const MAIN_KEYS: { key: PrSortKey; label: string }[] = [
  { key: 'title', label: 'Title' },
  { key: 'number', label: 'Number' },
  { key: 'author', label: 'Author' },
]

/** Pull requests with the state of their checks; `showRepo` adds the repository column for a list that spans repositories. Hand in the same array while nothing changed. */
export const PrsTable = ({ prs, showRepo = false }: PrsTableProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [sort, setSort] = useState<PrSort>(DEFAULT_PR_SORT)
  const dirOf = (key: PrSortKey) => (sort.key === key ? sort.dir : null)
  const mainActive = MAIN_KEYS.some((k) => k.key === sort.key)
  const sorted = useMemo(() => sortPrs(prs, sort), [prs, sort])
  const mixed = useMemo(() => prs.some((p) => p.state !== 'open'), [prs])
  const { rows, waiting } = useFirstRows(sorted, prKey)
  return (
    <Table className={showRepo ? 'prs-table has-repo' : 'prs-table'} sticky stack="lines">
      <thead>
        <tr>
          <Th
            tip="Title, number, author and the branch merging into its base"
            className="col-main"
            sorted={mainActive ? sort.dir : null}
          >
            <span className="pr-sort-label">Sort by</span>
            <span className="pr-sort-controls">
              {MAIN_KEYS.map((k) => (
                <SortButton key={k.key} dir={dirOf(k.key)} onClick={() => setSort(toggleSort(sort, k.key))}>
                  {k.label}
                </SortButton>
              ))}
            </span>
          </Th>
          {showRepo ? (
            <Th
              tip="The repository the pull request belongs to"
              className="col-repo"
              sorted={dirOf('repo')}
              onSort={() => setSort(toggleSort(sort, 'repo'))}
            >
              Repository
            </Th>
          ) : null}
          <Th
            tip="When the pull request last changed"
            num
            sorted={dirOf('updated')}
            onSort={() => setSort(toggleSort(sort, 'updated'))}
          >
            Updated
          </Th>
          <Th
            tip="Passed checks over all checks on the latest commit; the bar splits them by outcome, and failing required checks are named"
            className="col-checks"
          >
            Checks
          </Th>
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((p) => (
          <PrRow key={prKey(p)} {...rowOf(p, now)} showRepo={showRepo} showState={mixed} />
        ))}
      </tbody>
    </Table>
  )
}
