import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Icon, Tip } from '../../ui'
import { PrRollup, PrStateBadge } from './PrBits'
import type { PrSummary } from './types'

const head = (label: string, tip: string, className?: string) => (
  <th scope="col" className={className}>
    <Tip tip={tip}>{label}</Tip>
  </th>
)

export const PrsTable = ({ prs }: { prs: PrSummary[] }) => {
  const now = useNow()
  return (
    <div className="prs-wrap">
      <table className="prs-table">
        <thead>
          <tr>
            {head('Pull request', 'Title, author and the branch merging into its base')}
            {head('Updated', 'When the pull request last changed', 'col-num')}
            {head(
              'Checks',
              'Passed checks over all checks on the latest commit; the bar splits them by outcome, and failing required checks are named',
              'col-checks',
            )}
          </tr>
        </thead>
        <tbody>
          {prs.map((p) => (
            <tr key={p.number}>
              <td className="col-pr">
                <div className="pr-text">
                  <a className="pr-title" href={href({ name: 'pr', repo: p.repo, number: p.number })}>
                    {p.title}
                  </a>
                  <span className="pr-meta">
                    <PrStateBadge pr={p} />
                    <span className="mono">#{p.number}</span>
                    <span>{p.author}</span>
                    <span className="chip">
                      <Icon name="branch" size={12} />
                      {p.branch}
                      <Icon name="arrow-right" size={12} />
                      {p.base}
                    </span>
                  </span>
                </div>
              </td>
              <td className="col-num mono muted">{relative(p.updated_at, now)}</td>
              <td className="col-checks">
                <PrRollup checks={p.checks} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
