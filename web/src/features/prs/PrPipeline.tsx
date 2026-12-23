import { useState } from 'react'
import { useLiveRun } from '../../api/live'
import { useRunQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import { useOpenRun } from '../../app/refresh'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { useMedia } from '../../lib/media'
import { Cell, ErrorState, RouteLink, Segmented, Skeleton } from '../../ui'
import type { RunSummary } from '../../model/types'
import { GuidedEmpty } from '../onboarding/empty'
import { STACKED } from '../run/Detail'
import type { Groups } from '../run/groups'
import { Pipeline } from '../run/Pipeline'
import { usePrRunsQuery } from './api'
import {
  branchRunsUrl,
  commitRuns,
  latestAttempt,
  noRunReason,
  pickRun,
  pipelineViews,
  prRouteOf,
  rememberPipelineTab,
  runRouteOf,
  type PrRoute,
} from './pipeline'
import { PrCommits } from './PrCommits'
import type { PrContext, PrSummary } from './types'
import '../run/run.css'
import './pipeline.css'

const NO_GROUPS: Groups = { open: [], shut: [] }

const nameOf = (run: Pick<RunSummary, 'workflow' | 'number'>): string =>
  run.number ? `${run.workflow} #${run.number}` : run.workflow

type OpenRunProps = {
  route: PrRoute
  id: number
  listed: RunSummary | undefined
  narrow: boolean
  withQueue: boolean
  onQueue: (on: boolean) => void
}

const OpenRun = ({ route, id, listed, narrow, withQueue, onQueue }: OpenRunProps) => {
  const { repo } = route
  const { mode } = useConfig()
  const key = latestAttempt(repo, id)
  const { currentData: view, isError, error, refetch } = useRunQuery(key, { refetchOnMountOrArgChange: true })
  useLiveRun(key)
  useOpenRun(key, view !== undefined && view.run.status !== 'completed')
  const [groups, setGroups] = useState(NO_GROUPS)
  const run = listed ?? view?.run
  const name = run ? nameOf(run) : 'Pipeline'
  const shown = view ? (
    <Pipeline
      {...(narrow
        ? {}
        : {
            title: name,
            actions: <RouteLink to={runLink({ ...view.run, repo })}>Open run</RouteLink>,
          })}
      view={view}
      mode={mode}
      route={runRouteOf(route, view.run)}
      onRoute={(next, instead) => {
        const to = href(prRouteOf(route, next))
        if (instead) replacePlace(to)
        else go(to)
      }}
      withQueue={withQueue}
      onQueue={onQueue}
      groups={groups}
      onGroups={setGroups}
    />
  ) : (
    <div className="panel-frame">
      <Cell id="run-canvas" size="fill" title={narrow ? 'Pipeline' : name}>
        {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : <Skeleton lines={8} />}
      </Cell>
    </div>
  )
  if (!narrow) return shown
  const tab = route.tab === 'timeline' ? 'timeline' : 'pipeline'
  return (
    <>
      <nav className="runs-back" aria-label="Runs">
        <RouteLink className="goes" to={href({ name: 'pr', repo, number: route.number, tab })}>
          All runs
        </RouteLink>
        {run ? (
          <RouteLink className="goes clip" to={runLink({ ...(view?.run ?? run), repo })}>
            {name}
          </RouteLink>
        ) : null}
        <Segmented
          label="Pipeline: view"
          value={tab}
          options={pipelineViews}
          onChange={(next) => {
            rememberPipelineTab(next)
            go(href({ ...route, tab: next }))
          }}
        />
      </nav>
      {shown}
    </>
  )
}

export type PrPipelineProps = {
  pr: PrSummary
  context: PrContext | undefined
  route: PrRoute
  now: number
}

/** The CI of a pull request: the runs of its commits, and beside them the pipeline of the one that is open, which works as on the page of a run. A narrow window shows the runs first and then the pipeline in their place. */
export const PrPipeline = ({ pr, context, route, now }: PrPipelineProps) => {
  const answer = usePrRunsQuery({ repo: pr.repo, number: pr.number })
  const [withQueue, setWithQueue] = useState(true)
  const narrow = useMedia(STACKED)
  const data = answer.currentData
  const commits = (data?.commits ?? []).map(commitRuns)
  const wanted = route.run
  const picked = wanted ?? (narrow ? undefined : pickRun(commits)?.id)

  if (data && wanted === undefined && commits.every((c) => c.runs.length === 0))
    return (
      <div className="panel-frame">
        <Cell id="pr-runs" size="fill" title="Runs">
          <GuidedEmpty
            title="No CI run on this branch"
            why={noRunReason(pr, context)}
            action={{
              kind: 'link',
              href: branchRunsUrl(pr),
              label: 'Open Actions on GitHub',
              external: true,
            }}
          />
        </Cell>
      </div>
    )

  const opened =
    picked === undefined ? (
      <div className="panel-frame">
        <Cell id="run-canvas" size="fill" title="Pipeline">
          <Skeleton lines={8} />
        </Cell>
      </div>
    ) : (
      <OpenRun
        key={picked}
        route={route}
        id={picked}
        listed={commits.flatMap((c) => c.runs).find((r) => r.id === picked)}
        narrow={narrow}
        withQueue={withQueue}
        onQueue={setWithQueue}
      />
    )
  if (narrow && wanted !== undefined) return opened

  const list = (
    <PrCommits
      pr={pr}
      context={context}
      route={route}
      commits={commits}
      picked={picked}
      answer={answer}
      now={now}
    />
  )
  return narrow ? (
    <div className="panel-frame">{list}</div>
  ) : (
    <div className="panel-frame pane-pipeline">
      {list}
      {opened}
    </div>
  )
}
