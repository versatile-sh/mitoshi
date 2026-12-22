import { useId, useState } from 'react'
import { useLiveRun } from '../../api/live'
import { useRunQuery } from '../../api/api'
import { go } from '../../app/navigate'
import { href, runHref } from '../../app/route'
import { runLink } from '../../app/runLink'
import { duration, plural, shortSha } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Button,
  Cell,
  Collapse,
  ErrorState,
  LinkButton,
  RelativeTime,
  RouteLink,
  Skeleton,
  StatusIcon,
} from '../../ui'
import type { RunSummary } from '../../model/types'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty } from '../onboarding/empty'
import { Caret } from '../run/Caret'
import { drift } from '../run/derive'
import type { Groups } from '../run/groups'
import { Timeline } from '../run/Timeline'
import { usePrRunsQuery } from './api'
import {
  branchRunsUrl,
  commitRuns,
  commitState,
  COMMITS_SHOWN,
  noRunReason,
  pickRun,
  type CommitRuns,
} from './pipeline'
import type { PrContext, PrSummary } from './types'
import '../run/run.css'
import './pipeline.css'

const RUNS_INFO =
  'Every workflow run of this branch, by commit, the latest commit first. Pick a run to see its jobs. Runs of a commit that were cancelled, skipped or run again fold behind one row.'

const RunRow = ({ run, pr, selected }: { run: RunSummary; pr: PrSummary; selected: boolean }) => (
  <li>
    <RouteLink
      className={selected ? 'pr-run is-selected' : 'pr-run'}
      to={href({ name: 'pr', repo: pr.repo, number: pr.number, tab: 'pipeline', run: run.id })}
      aria-current={selected ? 'true' : undefined}
    >
      <StatusIcon status={run.status} conclusion={run.conclusion} size={14} />
      <ClipText className="pr-run-name" tabbable={false}>
        {run.workflow}
      </ClipText>
      <span className="pr-run-number mono muted">{run.number ? `#${run.number}` : ''}</span>
      <span className="pr-run-time mono muted">{run.duration_s > 0 ? duration(run.duration_s) : '–'}</span>
    </RouteLink>
  </li>
)

type CommitProps = {
  commit: CommitRuns
  pr: PrSummary
  context: PrContext | undefined
  picked: number | undefined
  now: number
}

const Commit = ({ commit, pr, context, picked, now }: CommitProps) => {
  const body = useId()
  const holdsPicked = commit.runs.some((r) => r.id === picked)
  const [chosen, setChosen] = useState<boolean | null>(null)
  const [all, setAll] = useState(false)
  const open = chosen ?? (commit.head || holdsPicked)
  const state = commitState(commit)
  const at = commit.runs[0]?.created_at
  const showsRest = all || commit.rest.some((r) => r.id === picked)
  return (
    <section className="pr-commit" aria-label={`Commit ${shortSha(commit.sha)}`}>
      <h3 className="pr-commit-head">
        <button
          type="button"
          className="pr-commit-toggle"
          aria-expanded={open}
          aria-controls={body}
          onClick={() => setChosen(!open)}
        >
          <Caret open={open} />
          {state ? <StatusIcon status={state.status} conclusion={state.conclusion} size={14} /> : null}
          <span className="mono">{shortSha(commit.sha)}</span>
          {commit.head ? <Badge tone="neutral">latest</Badge> : null}
          {commit.subject ? (
            <ClipText className="pr-commit-subject" tabbable={false}>
              {commit.subject}
            </ClipText>
          ) : null}
        </button>
        {at ? (
          <span className="pr-commit-time">
            <RelativeTime at={at} now={now} short />
          </span>
        ) : null}
      </h3>
      <Collapse open={open} id={body}>
        {commit.main.length === 0 ? (
          <div className="pr-norun">
            <p className="pr-norun-title">No CI run on this commit</p>
            <p className="pr-norun-why">{noRunReason(pr, context)}</p>
          </div>
        ) : (
          <ul className="pr-run-list">
            {[...commit.main, ...(showsRest ? commit.rest : [])].map((r) => (
              <RunRow key={r.id} run={r} pr={pr} selected={r.id === picked} />
            ))}
          </ul>
        )}
        {commit.rest.length > 0 && !showsRest ? (
          <Button variant="ghost" icon="chevron-right" onClick={() => setAll(true)}>
            {`Show ${plural(commit.rest.length, 'other run')}`}
          </Button>
        ) : null}
      </Collapse>
    </section>
  )
}

const NO_GROUPS: Groups = { open: [], shut: [] }

const Jobs = ({ repo, id }: { repo: string; id: number }) => {
  const key = { repo, id, attempt: 0 }
  const { currentData: view, isError, error, refetch } = useRunQuery(key, { refetchOnMountOrArgChange: true })
  useLiveRun(key)
  const now = useNow(!view || view.run.status === 'completed' ? null : 1000)
  const [withQueue, setWithQueue] = useState(false)
  const [groups, setGroups] = useState(NO_GROUPS)
  if (!view)
    return (
      <Cell id="timeline" size="fill" title="Pipeline">
        {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : <Skeleton lines={8} />}
      </Cell>
    )
  const { run } = view
  return (
    <Timeline
      title={run.number ? `${run.workflow} #${run.number}` : run.workflow}
      actions={
        <LinkButton variant="secondary" icon="workflow" href={runLink({ ...run, repo })}>
          Open run
        </LinkButton>
      }
      view={view}
      drift={drift(view, now)}
      selected={null}
      onSelect={(job) => go(runHref({ repo, id, attempt: run.attempt }, { tab: 'jobs', job }))}
      withQueue={withQueue}
      onQueue={setWithQueue}
      groups={groups}
      onGroups={setGroups}
    />
  )
}

export type PrPipelineProps = {
  pr: PrSummary
  context: PrContext | undefined
  wanted: number | undefined
  now: number
}

/** The CI of a pull request: the runs of its branch, commit by commit, beside the jobs of the selected one on a time axis. */
export const PrPipeline = ({ pr, context, wanted, now }: PrPipelineProps) => {
  const answer = usePrRunsQuery({ repo: pr.repo, number: pr.number })
  const [older, setOlder] = useState(false)
  const data = answer.currentData
  const commits = (data?.commits ?? []).map(commitRuns)
  const picked = wanted ?? pickRun(commits)?.id
  const runs = commits.reduce((n, c) => n + c.runs.length, 0)
  const ran = commits.filter((c) => c.runs.length > 0).length

  if (data && runs === 0 && wanted === undefined)
    return (
      <div className="panel-frame">
        <Cell id="pr-runs" size="fill" title="Runs" info={RUNS_INFO}>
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

  const shown = older || commits.length === COMMITS_SHOWN + 1 ? commits : commits.slice(0, COMMITS_SHOWN)
  return (
    <div className="panel-frame pane-pipeline">
      <Cell
        id="pr-runs"
        size="fill"
        body="list"
        title="Runs"
        meta={data ? `${plural(runs, 'run')} · ${plural(ran, 'commit')}` : undefined}
        info={RUNS_INFO}
      >
        {data ? (
          <div className="pr-commits">
            {shown.map((c) => (
              <Commit key={c.sha} commit={c} pr={pr} context={context} picked={picked} now={now} />
            ))}
            {commits.length > shown.length ? (
              <Button variant="ghost" icon="chevron-right" onClick={() => setOlder(true)}>
                {`Show ${plural(commits.length - shown.length, 'older commit')}`}
              </Button>
            ) : data.more ? (
              <LinkButton href={branchRunsUrl(pr)} icon="external" external>
                Older runs on GitHub
              </LinkButton>
            ) : null}
          </div>
        ) : answer.isError ? (
          <ErrorState error={answer.error} onRetry={() => void answer.refetch()} />
        ) : (
          <Skeleton lines={8} />
        )}
      </Cell>
      {picked === undefined ? (
        <Cell id="timeline" size="fill" title="Pipeline">
          <Skeleton lines={8} />
        </Cell>
      ) : (
        <Jobs key={picked} repo={pr.repo} id={picked} />
      )}
    </div>
  )
}
