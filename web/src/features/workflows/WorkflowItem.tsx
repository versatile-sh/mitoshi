import { href } from '../../app/route'
import { duration, pct, plural, relativeShort } from '../../lib/format'
import { Badge, ClipLink, Icon, StatusIcon } from '../../ui'
import type { WorkflowRow } from './derive'

const PASSING = 80

const Figures = ({ row: { passRate, medianS, total } }: { row: WorkflowRow }) => {
  if (total === 0) return 'No run in this range'
  if (passRate === null && medianS === null) return 'No run has finished yet'
  return (
    <>
      {passRate === null ? null : (
        <span className={passRate < PASSING ? 'wf-low' : undefined}>{pct(passRate)} passed</span>
      )}
      {medianS === null ? null : <span>median {duration(medianS)}</span>}
    </>
  )
}

export type WorkflowItemProps = { repo: string; row: WorkflowRow; selected: boolean; now: number }

/** One workflow in the list: how its last run ended, how often it passes and how long it takes. The row opens the workflow beside the list. */
export const WorkflowItem = ({ repo, row, selected, now }: WorkflowItemProps) => {
  const { last } = row
  return (
    <li className={selected ? 'is-selected' : undefined}>
      {last ? (
        <StatusIcon status={last.status} conclusion={last.conclusion} />
      ) : (
        <Icon name="workflow" size={16} className="muted" />
      )}
      <span className="wf-what">
        <ClipLink
          className="wf-name row-link"
          tip={row.path ?? row.name}
          to={href({ name: 'repo', repo, tab: 'workflows', workflow: row.key })}
          current={selected}
        >
          {row.name}
        </ClipLink>
        <span className="wf-figures">
          <Figures row={row} />
        </span>
      </span>
      <span className="wf-side">
        {row.disabled ? (
          <Badge tone="warn" title={`GitHub reports this workflow as ${row.state.replaceAll('_', ' ')}`}>
            Disabled
          </Badge>
        ) : (
          <span>{plural(row.total, 'run')}</span>
        )}
        {last ? (
          <time dateTime={last.created_at}>{relativeShort(last.created_at, now)}</time>
        ) : (
          <span>never ran</span>
        )}
      </span>
    </li>
  )
}
