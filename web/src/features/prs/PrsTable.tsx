import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Chip, Icon, RepoName, RouteLink, Table, Th } from '../../ui'
import { RepoMark } from '../fleet/RepoMark'
import { PrRollup, PrStateBadge } from './PrBits'
import type { PrSummary } from './types'
import '../run/parts.css'

export type PrsTableProps = { prs: PrSummary[]; showRepo?: boolean }

/** Pull requests with the state of their checks; `showRepo` adds the repository column for a list that spans repositories. */
export const PrsTable = ({ prs, showRepo = false }: PrsTableProps) => {
  const now = useNow(60_000)
  return (
    <Table className={showRepo ? 'prs-table has-repo' : 'prs-table'} density="roomy" stack>
      <thead>
        <tr>
          <Th tip="Title, author and the branch merging into its base" className="col-main">
            Pull request
          </Th>
          {showRepo ? (
            <Th tip="The repository the pull request belongs to" className="col-repo">
              Repository
            </Th>
          ) : null}
          <Th tip="When the pull request last changed" num>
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
        {prs.map((p) => (
          <tr key={`${p.repo}#${p.number}`}>
            <td className="col-pr col-main">
              <div className="row-text">
                <RouteLink
                  className="row-title row-link"
                  to={href({ name: 'pr', repo: p.repo, number: p.number })}
                  title={p.title}
                >
                  {p.title}
                </RouteLink>
                <span className="row-meta">
                  <PrStateBadge pr={p} />
                  <span className="mono">#{p.number}</span>
                  <span>{p.author}</span>
                  <Chip icon="branch">
                    {p.branch}
                    <Icon name="arrow-right" size={12} />
                    {p.base}
                  </Chip>
                </span>
              </div>
            </td>
            {showRepo ? (
              <td className="col-repo">
                <span className="dt-name pr-repo">
                  <RepoMark repo={p.repo} size="sm" />
                  <RouteLink to={href({ name: 'repo', repo: p.repo, tab: 'overview' })} title={p.repo}>
                    <RepoName repo={p.repo} />
                  </RouteLink>
                </span>
              </td>
            ) : null}
            <td className="col-num mono muted">{relative(p.updated_at, now)}</td>
            <td className="col-checks">
              <PrRollup checks={p.checks} />
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
