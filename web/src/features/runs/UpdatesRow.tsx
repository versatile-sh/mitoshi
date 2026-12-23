import { memo } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { DEPENDABOT } from '../../lib/workflow'
import { Icon, Moment, RepoName, RouteLink, Td } from '../../ui'
import { RepoMark } from '../fleet/RepoMark'

export type UpdatesRowProps = {
  repo: string
  showRepo: boolean
  count: number
  systems: string
  running: number
  failed: number
  at: string
  started: string
  open: boolean
  onToggle: (repo: string) => void
}

const Outcome = ({ running, failed }: { running: number; failed: number }) => {
  if (running > 0) return <span className="run-live">{running} running</span>
  if (failed > 0) return <span className="run-bad">{failed} failed</span>
  return <span className="muted">None failed</span>
}

/** The updates of Dependabot in one repository as one line that opens in place: how many there are, of which package systems and how they went. */
export const UpdatesRow = memo(
  ({ repo, showRepo, count, systems, running, failed, at, started, open, onToggle }: UpdatesRowProps) => (
    <tr className="run-updates">
      <Td className="col-run col-main">
        <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
        <div className="row-text">
          <button
            type="button"
            className="run-open row-link"
            aria-expanded={open}
            onClick={() => onToggle(repo)}
          >
            <b>{DEPENDABOT}</b> {plural(count, 'update')}
          </button>
          <span className="row-meta">{systems}</span>
        </div>
      </Td>
      {showRepo ? (
        <Td label="Repository" className="col-repo">
          <span className="dt-name">
            <RepoMark repo={repo} size="sm" />
            <RouteLink className="goes" to={href({ name: 'repo', repo, tab: 'runs' })}>
              <RepoName repo={repo} />
            </RouteLink>
          </span>
        </Td>
      ) : null}
      <Td label="Started" className="col-num mono muted">
        <Moment at={at}>{started}</Moment>
      </Td>
      <Td label="Outcome" className="col-num col-outcome">
        <Outcome running={running} failed={failed} />
      </Td>
    </tr>
  ),
)
UpdatesRow.displayName = 'UpdatesRow'
