import { useRunsQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { parseRoute, useHash } from '../../app/route'
import { useTimeRange } from '../../app/range'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Cell, ErrorState, Note, Skeleton, useFirstLoad } from '../../ui'
import { scopeRuns } from '../fleet/derive'
import { GuidedEmpty, NoRuns } from '../onboarding/empty'
import { useRepoWorkflowsQuery } from './api'
import { workflowRows } from './derive'
import { WorkflowDetail } from './WorkflowDetail'
import { WorkflowItem } from './WorkflowItem'
import './workflows.css'

const NO_VARIABLES = { repo: [], workflow: [], branch: [], event: [], actor: [], ref: [] }

const TRIGGER_READS = 12

/** Every workflow of the open repository with its last run, numbers over the range and triggers; the selected one shows its runs or its file. */
export const WorkflowsTab = ({ repo }: { repo: string }) => {
  const route = parseRoute(useHash())
  const picked = route.name === 'repo' && route.tab === 'workflows' ? route : null
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const runsQuery = useRunsQuery({ repo }, { skip: !repo })
  const listed = useRepoWorkflowsQuery({ repo }, { skip: !repo })
  const first = useFirstLoad(runsQuery.isLoading, runsQuery.data !== undefined)
  const all = runsQuery.data ?? []
  const inRange = scopeRuns(all, NO_VARIABLES, mode === 'demo' ? null : time, now)
  const rows = workflowRows(listed.data, all, inRange)
  const selected = rows.find((r) => r.key === picked?.workflow) ?? rows[0] ?? null

  return (
    <Cell
      id="workflows"
      size="fill"
      body="list"
      stale={runsQuery.isError && runsQuery.data !== undefined}
      title="Workflows"
      info="Every workflow of this repository: the last run, the success rate and median duration over the selected time range, what triggers it and whether it is disabled. Select one to read its runs or its file."
      meta={rows.length > 0 ? `${rows.length} workflows` : undefined}
      metaReserve="00 workflows"
    >
      {first ? (
        <Skeleton lines={8} />
      ) : runsQuery.isError && runsQuery.data === undefined ? (
        <ErrorState error={runsQuery.error} onRetry={() => void runsQuery.refetch()} />
      ) : rows.length === 0 ? (
        all.length === 0 ? (
          <NoRuns repo={repo} />
        ) : (
          <GuidedEmpty title="No workflow found" why="No run in this repository names a workflow yet." />
        )
      ) : (
        <div className="wf">
          <nav className="wf-list" aria-label="Workflows">
            {listed.isError ? (
              <Note icon="info">
                GitHub did not list the workflows, so disabled ones are not shown and the file path is unknown.
              </Note>
            ) : null}
            <ul>
              {rows.map((row, i) => (
                <WorkflowItem
                  key={row.key}
                  repo={repo}
                  row={row}
                  selected={row.key === selected?.key}
                  now={now}
                  readTriggers={i < TRIGGER_READS || row.key === selected?.key}
                />
              ))}
            </ul>
          </nav>
          <div className="wf-pane">
            {selected ? (
              <WorkflowDetail repo={repo} row={selected} view={picked?.view ?? 'runs'} now={now} />
            ) : null}
          </div>
        </div>
      )}
    </Cell>
  )
}
