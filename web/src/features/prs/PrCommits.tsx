import { useId, useState } from 'react'
import { href } from '../../app/route'
import { duration, plural, shortSha } from '../../lib/format'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  Collapse,
  ErrorState,
  Icon,
  LinkButton,
  RelativeTime,
  Skeleton,
  StatusIcon,
} from '../../ui'
import type { RunSummary } from '../../model/types'
import { ClipText } from '../fleet/ClipText'
import { formatCount } from '../logs/derive'
import { Caret } from '../run/Caret'
import { branchRunsUrl, commitState, noRunReason, type CommitRuns, type PrRoute } from './pipeline'
import type { PrContext, PrRuns, PrSummary } from './types'

const INFO =
  'The commits of this branch that started a run, the latest one first. A commit opens on its pipeline and shows its runs, one for each workflow; those that were cancelled, skipped or run again fold behind one row.'

const runAt = (route: PrRoute, run: number): string =>
  href({ name: 'pr', repo: route.repo, number: route.number, tab: route.tab ?? 'pipeline', run })

const Run = ({ run, route, picked }: { run: RunSummary; route: PrRoute; picked: boolean }) => (
  <li className={picked ? 'commit-run is-picked' : 'commit-run'}>
    <StatusIcon status={run.status} conclusion={run.conclusion} size={14} />
    <ClipLink
      className="commit-run-name row-link"
      to={runAt(route, run.id)}
      tip={run.workflow}
      current={picked}
    >
      {run.workflow}
    </ClipLink>
    <span className="mono">{run.number ? `#${run.number}` : ''}</span>
    <span className="commit-run-time mono">{run.duration_s > 0 ? duration(run.duration_s) : '–'}</span>
  </li>
)

type CommitProps = {
  commit: CommitRuns
  route: PrRoute
  why: string
  open: boolean
  picked: number | undefined
  onFold: (sha: string) => void
  now: number
}

const Commit = ({ commit, route, why, open, picked, onFold, now }: CommitProps) => {
  const body = useId()
  const [all, setAll] = useState(false)
  const { main, rest, head } = commit
  const first = main[0]
  const state = commitState(commit)
  const short = shortSha(commit.sha)
  const name = commit.subject || short
  const every = all || rest.some((r) => r.id === picked)
  return (
    <li className="commit">
      <div className={first ? 'commit-head is-link' : 'commit-head'}>
        <button
          type="button"
          className="commit-fold"
          aria-expanded={open}
          aria-controls={body}
          aria-label={first ? `Runs of ${short}` : `Why ${short} has no run`}
          onClick={() => onFold(commit.sha)}
        >
          <Caret open={open} />
        </button>
        {state ? (
          <StatusIcon status={state.status} conclusion={state.conclusion} size={14} />
        ) : (
          <Icon name="slash" size={14} className="commit-none" />
        )}
        {first ? (
          <ClipLink className="commit-name row-link" to={runAt(route, first.id)} tip={name}>
            {name}
          </ClipLink>
        ) : (
          <ClipText className="commit-name" tabbable={false}>
            {name}
          </ClipText>
        )}
        <span className="commit-time">
          {first ? <RelativeTime at={first.created_at} now={now} short /> : null}
        </span>
        <span className="commit-foot">
          {commit.subject ? <span className="mono">{short}</span> : null}
          {head ? <Badge tone="neutral">latest</Badge> : null}
          <span>{first ? plural(commit.runs.length, 'run') : 'No CI run'}</span>
        </span>
      </div>
      <Collapse open={open} id={body}>
        {first ? (
          <ul className="commit-runs" aria-label={`Runs of ${short}`}>
            {[...main, ...(every ? rest : [])].map((r) => (
              <Run key={r.id} run={r} route={route} picked={r.id === picked} />
            ))}
          </ul>
        ) : (
          <p className="commit-why">{why}</p>
        )}
        {rest.length > 0 && !every ? (
          <Button variant="ghost" onClick={() => setAll(true)}>
            {`Show ${plural(rest.length, 'other run')}`}
          </Button>
        ) : null}
      </Collapse>
    </li>
  )
}

const NONE: ReadonlySet<string> = new Set()

const flipped = (all: ReadonlySet<string>, sha: string): ReadonlySet<string> => {
  const next = new Set(all)
  if (!next.delete(sha)) next.add(sha)
  return next
}

/** The commits that are open: the one of the run on screen joins them and stays, so nothing moves under the pointer when the next one opens. */
const useOpenCommits = (commits: readonly CommitRuns[], picked: number | undefined) => {
  const [open, setOpen] = useState(NONE)
  const [shown, setShown] = useState<number | null>()
  if (commits.length > 0 && shown !== (picked ?? null)) {
    const joins = commits.filter(
      (c) => c.runs.some((r) => r.id === picked) || (shown === undefined && c.head && c.runs.length === 0),
    )
    setShown(picked ?? null)
    setOpen(new Set([...open, ...joins.map((c) => c.sha)]))
  }
  return { open, fold: (sha: string) => setOpen(flipped(open, sha)) }
}

/** How many runs there are and on how many commits. */
const countOf = (commits: readonly CommitRuns[]): string => {
  const ran = commits.filter((c) => c.runs.length > 0)
  const runs = ran.reduce((n, c) => n + c.runs.length, 0)
  return `${formatCount(runs)} on ${plural(ran.length, 'commit')}`
}

export type PrCommitsProps = {
  pr: PrSummary
  context: PrContext | undefined
  route: PrRoute
  commits: readonly CommitRuns[]
  picked: number | undefined
  answer: { currentData?: PrRuns | undefined; isError: boolean; error?: unknown; refetch: () => unknown }
  now: number
}

/** The runs of a pull request by commit, the latest first: a commit opens its pipeline beside the list and shows its runs under it. */
export const PrCommits = ({ pr, context, route, commits, picked, answer, now }: PrCommitsProps) => {
  const { open, fold } = useOpenCommits(commits, picked)
  const data = answer.currentData
  const why = noRunReason(pr, context)
  return (
    <Cell
      id="pr-runs"
      size="fill"
      body="list"
      title="Runs"
      meta={data ? countOf(commits) : undefined}
      metaReserve="00 on 0 commits"
      info={INFO}
    >
      {data ? (
        <>
          <ol className="commits" aria-label="Commits of this branch, the latest first">
            {commits.map((c) => (
              <Commit
                key={c.sha}
                commit={c}
                route={route}
                why={why}
                open={open.has(c.sha)}
                picked={picked}
                onFold={fold}
                now={now}
              />
            ))}
          </ol>
          {data.more ? (
            <p className="commits-more">
              <LinkButton href={branchRunsUrl(pr)} icon="external" external>
                Older runs on GitHub
              </LinkButton>
            </p>
          ) : null}
        </>
      ) : answer.isError ? (
        <ErrorState error={answer.error} onRetry={() => void answer.refetch()} />
      ) : (
        <Skeleton lines={8} />
      )}
    </Cell>
  )
}
