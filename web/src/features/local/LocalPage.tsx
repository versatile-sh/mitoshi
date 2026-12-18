import { useMemo, useState } from 'react'
import { useRunQuery, useRunsQuery } from '../../api/api'
import { href } from '../../app/route'
import { duration, relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Cell, Empty, ErrorState, Page, Skeleton, StatusIcon, Tabs } from '../../ui'
import { useRepoList } from '../fleet/api'
import { isLocalRepo } from '../fleet/derive'
import { useOverview } from '../overview/api'
import { RunsTable } from '../runs/RunsTable'
import '../scope/fit.css'
import { CodeBlock } from './CodeBlock'
import { groupCommands, type CommandGroup } from './derive'
import './local.css'

const single = `mitoshi run -- go test ./...
mitoshi run --name unit -- make test`

const steps = `mitoshi run --name ci \\
  --step "build=go build ./..." \\
  --step "test=go test ./..." \\
  --step "lint=golangci-lint run"`

const workflow = `mitoshi run --workflow .github/workflows/ci.yml --job test`

const STEPS_SHOWN = 4

const Steps = ({ run }: { run: RunSummary }) => {
  const { data } = useRunQuery({ repo: run.repo, id: run.id, attempt: run.attempt })
  const list = (data?.jobs ?? []).flatMap((j) => j.step_views ?? [])
  if (list.length === 0)
    return (
      <span className="muted mono">
        {run.jobs_done} of {run.jobs_total} {run.jobs_total === 1 ? 'job' : 'jobs'}
      </span>
    )
  return (
    <ul className="lc-steps" aria-label={`Steps of the latest ${run.workflow} run`}>
      {list.slice(0, STEPS_SHOWN).map((s) => (
        <li key={s.number} className="lc-step-item">
          <StatusIcon status={s.status} conclusion={s.conclusion} size={12} />
          <span className="lc-step-name" title={s.name}>
            {s.name}
          </span>
          <span className="muted mono">{duration(s.duration_s)}</span>
        </li>
      ))}
      {list.length > STEPS_SHOWN ? <li className="muted">+{list.length - STEPS_SHOWN} more</li> : null}
    </ul>
  )
}

const Commands = ({ groups }: { groups: CommandGroup[] }) => {
  const now = useNow()
  return (
    <div className="dt-wrap">
      <table className="dt">
        <thead>
          <tr>
            <th scope="col">Command</th>
            <th scope="col">Latest</th>
            <th scope="col" className="col-num">
              Duration
            </th>
            <th scope="col" className="col-num">
              Runs
            </th>
            <th scope="col" className="col-num">
              Median
            </th>
            <th scope="col">Steps of the latest run</th>
          </tr>
        </thead>
        <tbody>
          {groups.map((g) => (
            <tr key={g.name}>
              <td className="lc-name">
                <a
                  className="dt-name"
                  href={href({
                    name: 'run',
                    repo: g.latest.repo,
                    id: g.latest.id,
                    attempt: g.latest.attempt,
                  })}
                  title={g.name}
                >
                  {g.name}
                </a>
              </td>
              <td className="lc-nowrap">
                <span className="lc-latest">
                  <StatusIcon status={g.latest.status} conclusion={g.latest.conclusion} />
                  <span className="muted mono">{relative(g.latest.created_at, now)}</span>
                </span>
              </td>
              <td className="col-num mono">{duration(g.latest.duration_s)}</td>
              <td className="col-num mono">
                {g.runs}
                {g.failed > 0 ? <span className="lc-failed"> · {g.failed} failed</span> : null}
              </td>
              <td className="col-num mono">{duration(g.p50)}</td>
              <td>
                <Steps run={g.latest} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const LocalDir = ({ repo }: { repo: string }) => {
  const { data, isLoading, isError, error, refetch } = useRunsQuery({ repo })
  const groups = useMemo(() => groupCommands(data ?? []), [data])
  const id = repo.replaceAll('/', '-')
  const state = isLoading ? (
    <Skeleton lines={4} />
  ) : isError ? (
    <ErrorState error={error} onRetry={() => void refetch()} />
  ) : null
  return (
    <>
      <Cell
        id={`local-commands-${id}`}
        title="Commands"
        info="Runs recorded with mitoshi run in this directory, grouped by the name they were recorded under. The steps are those of the latest run."
        meta={data ? `${groups.length} commands` : undefined}
        scroll
        data={groups.map((g) => ({
          command: g.name,
          runs: g.runs,
          failed: g.failed,
          p50_s: g.p50,
          latest_run: g.latest.id,
        }))}
      >
        {state ??
          (groups.length > 0 ? (
            <Commands groups={groups} />
          ) : (
            <Empty title="No runs recorded">Run a command with mitoshi run to record one.</Empty>
          ))}
      </Cell>
      <Cell
        id={`local-runs-${id}`}
        title="Runs"
        info="Every run recorded in this directory, newest first."
        meta={data ? `${data.length} runs` : undefined}
        scroll
        data={data}
      >
        {state ?? (data && data.length > 0 ? <RunsTable runs={data} /> : <Empty title="No runs recorded" />)}
      </Cell>
    </>
  )
}

const HowTo = () => (
  <Cell
    id="local-howto"
    scroll
    title="Record your first local run"
    info="mitoshi run records a command as a run of the provider local. Nothing leaves 127.0.0.1."
  >
    <div className="lc-howto">
      <p className="lc-lead">
        No local run yet. <code>mitoshi run</code> executes a command on your machine and records it as a run,
        so it shows here with the same step timings, runner samples and better or worse against earlier runs
        as a GitHub run. Nothing leaves 127.0.0.1.
      </p>
      <section className="lc-step">
        <h3 className="lc-h">Run a command</h3>
        <CodeBlock code={single} label="run command" />
        <p className="lc-note muted">
          The command runs without a shell, its output reaches your terminal untouched and the exit code is
          the command&apos;s.
        </p>
      </section>
      <section className="lc-step">
        <h3 className="lc-h">Several steps</h3>
        <CodeBlock code={steps} label="multi step command" />
        <p className="lc-note muted">
          Steps run in order. The first failure stops the run; later steps are recorded as skipped.
        </p>
      </section>
      <section className="lc-step">
        <h3 className="lc-h">A job of a workflow file</h3>
        <CodeBlock code={workflow} label="workflow job command" />
        <p className="lc-note muted">Only run steps are executed; uses steps are shown as skipped.</p>
      </section>
      <section className="lc-step">
        <h3 className="lc-h">What is recorded</h3>
        <ul className="lc-list">
          <li>
            A repository named <code>local/&lt;git toplevel name&gt;</code>, or the directory name outside
            git, with one job and one step.
          </li>
          <li>
            Runner samples every 2 s: CPU, memory, disk, network, pressure and top processes, attributed to
            the job.
          </li>
          <li>
            Runs and samples are kept in <code>~/.local/state/mitoshi</code> unless you pass{' '}
            <code>--store</code>.
          </li>
        </ul>
      </section>
    </div>
  </Cell>
)

const dirName = (repo: string): string => repo.slice(repo.indexOf('/') + 1)

/** Runs recorded by mitoshi run, grouped by the directory and the command they ran in. */
export const LocalPage = () => {
  const repos = useRepoList()
  const { isLoading } = useOverview()
  const local = repos.filter(isLocalRepo)
  const [picked, setPicked] = useState('')
  const active = local.includes(picked) ? picked : (local[0] ?? '')
  const rows =
    local.length > 1
      ? 'auto minmax(0, 2fr) minmax(0, 3fr)'
      : local.length === 1
        ? 'minmax(0, 2fr) minmax(0, 3fr)'
        : ''
  return (
    <Page
      title="Local runs"
      subtitle="Commands you ran on this machine with mitoshi run, grouped by the directory they ran in."
      width="wide"
      className="fit"
    >
      <div className="fit-body" style={rows ? { ['--fit-body-rows' as string]: rows } : undefined}>
        {isLoading && local.length === 0 ? (
          <Cell title="Local runs">
            <Skeleton lines={5} />
          </Cell>
        ) : local.length === 0 ? (
          <HowTo />
        ) : (
          <>
            {local.length > 1 ? (
              <Tabs
                label="Local directories"
                base="local"
                value={active}
                tabs={local.map((r) => ({ value: r, label: dirName(r) }))}
                onChange={setPicked}
              />
            ) : null}
            <LocalDir key={active} repo={active} />
          </>
        )}
      </div>
    </Page>
  )
}
