import { useRef } from 'react'
import { useRunsQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { parseRoute, usePlace } from '../../app/route'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Cell, ErrorState, Note, Skeleton, useFirstLoad, useOpenRow } from '../../ui'
import { scopeRuns } from '../fleet/derive'
import { GuidedEmpty, NoRuns } from '../onboarding/empty'
import { useRepoWorkflowsQuery } from './api'
import { workflowRows } from './derive'
import { WorkflowDetail } from './WorkflowDetail'
import { WorkflowItem } from './WorkflowItem'
import './workflows.css'

const NO_VARIABLES = { repo: [], workflow: [], branch: [], event: [], actor: [], ref: [] }

/** Every workflow of the open repository and, beside the list, the runs or the file of the selected one; a narrow window shows one of the two. */
export const WorkflowsTab = ({ repo }: { repo: string }) => {
  const route = parseRoute(usePlace())
  const picked = route.name === 'repo' && route.tab === 'workflows' ? route : null
  const both = useMedia('(min-width: 60rem)')
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const runsQuery = useRunsQuery({ repo }, { skip: !repo })
  const listed = useRepoWorkflowsQuery({ repo }, { skip: !repo })
  const first = useFirstLoad(runsQuery.isLoading, runsQuery.data !== undefined)
  const all = runsQuery.data ?? []
  const inRange = scopeRuns(all, NO_VARIABLES, mode === 'demo' ? null : time, now)
  const rows = workflowRows(listed.data, all, inRange)
  const wanted = picked?.workflow
  const asked = rows.find((r) => r.key === wanted) ?? rows.find((r) => r.name === wanted)
  const broken = runsQuery.isError && runsQuery.data === undefined
  const open = first || broken ? undefined : (asked ?? (both ? rows[0] : undefined))
  const list = useRef<HTMLUListElement>(null)
  useOpenRow(list, open && asked?.key)

  return (
    <div className="fill-host">
      <div className="panel-frame wf-frame">
        {both || !open ? (
          <Cell
            id="workflows"
            size="fill"
            body="list"
            stale={runsQuery.isError && runsQuery.data !== undefined}
            title="Workflows"
            info="The workflows of this repository, the one that ran last first, with the state of that run. How often a workflow passed and how long it usually takes are over the selected time range."
            meta={rows.length > 0 && !broken ? `${rows.length}` : undefined}
            data={rows.map(({ runs, last, ...row }) => ({ ...row, runs: runs.length, last_run: last?.id }))}
          >
            {first ? (
              <Skeleton lines={8} />
            ) : broken ? (
              <ErrorState error={runsQuery.error} onRetry={() => void runsQuery.refetch()} />
            ) : rows.length === 0 ? (
              all.length === 0 ? (
                <NoRuns repo={repo} />
              ) : (
                <GuidedEmpty
                  title="No workflow found"
                  why="No run in this repository names a workflow yet."
                />
              )
            ) : (
              <>
                {listed.isError ? (
                  <Note icon="info">GitHub did not list the workflows: disabled ones are missing.</Note>
                ) : null}
                <ul ref={list} className="wf-list">
                  {rows.map((row) => (
                    <WorkflowItem
                      key={row.key}
                      repo={repo}
                      row={row}
                      selected={both && row.key === open?.key}
                      now={now}
                    />
                  ))}
                </ul>
              </>
            )}
          </Cell>
        ) : null}
        {open ? (
          <WorkflowDetail
            key={open.key}
            repo={repo}
            row={open}
            view={picked?.view ?? 'runs'}
            now={now}
            alone={!both}
          />
        ) : both && first ? (
          <Cell id="workflow" size="fill" body="list" title="Runs">
            <Skeleton lines={8} />
          </Cell>
        ) : null}
      </div>
    </div>
  )
}
