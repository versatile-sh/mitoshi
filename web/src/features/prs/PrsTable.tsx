import { useState } from 'react'
import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Chip, ClipLink, Icon, RepoName, SortButton, Table, Td, Th, Tip } from '../../ui'
import { RepoMark } from '../fleet/RepoMark'
import { DEFAULT_PR_SORT, sortPrs, toggleSort, type PrSort, type PrSortKey } from './derive'
import { PrRollup, PrStateBadge } from './PrBits'
import type { PrSummary } from './types'
import '../run/parts.css'

export type PrsTableProps = { prs: PrSummary[]; showRepo?: boolean; truncated?: ReadonlySet<string> }

/** Notice for a repository whose open pull requests reached the server limit. */
export const TRUNCATED_NOTE = 'Showing the 100 most recent open pull requests'

const MAIN_KEYS: { key: PrSortKey; label: string }[] = [
  { key: 'title', label: 'Title' },
  { key: 'number', label: 'Number' },
  { key: 'author', label: 'Author' },
]

/** Pull requests with the state of their checks; `showRepo` adds the repository column for a list that spans repositories, and `truncated` names repositories whose list hit the server limit. */
export const PrsTable = ({ prs, showRepo = false, truncated }: PrsTableProps) => {
  const now = useNow(60_000)
  const [sort, setSort] = useState<PrSort>(DEFAULT_PR_SORT)
  const dirOf = (key: PrSortKey) => (sort.key === key ? sort.dir : null)
  const mainActive = MAIN_KEYS.some((k) => k.key === sort.key)
  const sorted = sortPrs(prs, sort)
  return (
    <Table className={showRepo ? 'prs-table has-repo' : 'prs-table'} density="default" sticky stack>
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
      <tbody>
        {sorted.map((p) => (
          <tr key={`${p.repo}#${p.number}`}>
            <Td className="col-pr col-main">
              <div className="row-text">
                <ClipLink
                  className="row-title row-link"
                  tip={p.title}
                  to={href({ name: 'pr', repo: p.repo, number: p.number })}
                >
                  {p.title}
                </ClipLink>
                <span className="row-meta">
                  <PrStateBadge pr={p} />
                  <span className="mono">#{p.number}</span>
                  <span>{p.author}</span>
                  <Tip tip={`${p.branch} → ${p.base}`}>
                    <Chip icon="branch">
                      {p.branch}
                      <Icon name="arrow-right" size={12} />
                      {p.base}
                    </Chip>
                  </Tip>
                </span>
              </div>
            </Td>
            {showRepo ? (
              <Td label="Repository" className="col-repo">
                <span className="dt-name pr-repo">
                  <RepoMark repo={p.repo} size="sm" />
                  <ClipLink to={href({ name: 'repo', repo: p.repo, tab: 'overview' })} tip={p.repo}>
                    <RepoName repo={p.repo} />
                  </ClipLink>
                </span>
                {truncated?.has(p.repo) ? <span className="row-meta muted">{TRUNCATED_NOTE}</span> : null}
              </Td>
            ) : null}
            <Td label="Updated" className="col-num mono muted">
              {relative(p.updated_at, now)}
            </Td>
            <Td label="Checks" className="col-checks">
              <PrRollup checks={p.checks} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
