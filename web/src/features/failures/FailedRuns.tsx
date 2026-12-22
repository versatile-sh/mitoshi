import { href } from '../../app/route'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Badge, ClipLink, RelativeTime, RepoName } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { causeName, failKindLabel, failKindTone, reasonOf, type FailedRow } from './fleetCauses'

/** Failed runs as rows of the same shape as the causes: kind, repository, what was built and why it failed, workflow and age. */
export const FailedRuns = ({ rows }: { rows: FailedRow[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <ol className="ins-list is-fleet" aria-label="Failed runs">
      {rows.map((row) => {
        const r = row.run
        const why = reasonOf(row)
        return (
          <li key={`${r.repo}/${r.id}/${r.attempt}`} className="ins fail-run">
            <Badge tone={failKindTone[row.kind]}>{failKindLabel[row.kind]}</Badge>
            <span className="ins-repo clip">
              <RepoName repo={r.repo} />
            </span>
            <span className="fail-run-text">
              <ClipLink
                className="fail-run-title row-link"
                tip={r.title || r.workflow}
                to={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, tab: 'failures' })}
              >
                {r.title || r.workflow}
              </ClipLink>
              <ClipText className="fail-run-why muted">
                {why ? causeName(why) : row.read ? 'The logs named no cause' : 'Its logs were not read yet'}
              </ClipText>
            </span>
            <span className="cause-reach">
              <RelativeTime at={row.at} now={now} />
              <ClipText className="muted">{r.number ? `${r.workflow} #${r.number}` : r.workflow}</ClipText>
            </span>
          </li>
        )
      })}
    </ol>
  )
}
