import { useRunsQuery } from '../../api/api'
import { Cell, Empty, ErrorState, Page, Skeleton } from '../../ui'
import { useRepoList } from '../fleet/api'
import { isLocalRepo } from '../fleet/derive'
import { useOverview } from '../overview/api'
import { RunsTable } from '../runs/RunsTable'
import { CodeBlock } from './CodeBlock'
import './local.css'

const single = `versatile-actions run -- go test ./...
versatile-actions run --name unit -- make test`

const steps = `versatile-actions run --name ci \\
  --step "build=go build ./..." \\
  --step "test=go test ./..." \\
  --step "lint=golangci-lint run"`

const workflow = `versatile-actions run --workflow .github/workflows/ci.yml --job test`

const LocalRepo = ({ repo }: { repo: string }) => {
  const { data, isLoading, isError, error, refetch } = useRunsQuery({ repo })
  return (
    <Cell
      id={`local-${repo.replaceAll('/', '-')}`}
      title={repo}
      info="Runs recorded on this machine by versatile-actions run."
      meta={data ? `${data.length} runs` : undefined}
      data={data}
    >
      {isLoading ? (
        <Skeleton lines={4} />
      ) : isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : data && data.length > 0 ? (
        <RunsTable runs={data} />
      ) : (
        <Empty title="No runs recorded">Run a command with versatile-actions run to record one.</Empty>
      )}
    </Cell>
  )
}

const HowTo = () => (
  <Cell
    id="local-howto"
    title="Record your first local run"
    info="versatile-actions run records a command as a run of the provider local. Nothing leaves 127.0.0.1."
  >
    <div className="lc-howto">
      <p className="lc-lead">
        No local run yet. <code>versatile-actions run</code> executes a command on your machine and records it
        as a run, so it shows here with the same step timings, runner samples and better or worse against
        earlier runs as a GitHub run. Nothing leaves 127.0.0.1.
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
            Runs and samples are kept in <code>~/.local/state/versatile-actions</code> unless you pass{' '}
            <code>--store</code>.
          </li>
        </ul>
      </section>
    </div>
  </Cell>
)

/** Runs recorded by versatile-actions run, one panel per local repository. */
export const LocalPage = () => {
  const repos = useRepoList()
  const { isLoading } = useOverview()
  const local = repos.filter(isLocalRepo)
  return (
    <Page
      title="Local runs"
      subtitle="Commands you ran on this machine with versatile-actions run."
      width="wide"
    >
      {isLoading && local.length === 0 ? (
        <Cell title="Local runs">
          <Skeleton lines={5} />
        </Cell>
      ) : local.length === 0 ? (
        <HowTo />
      ) : (
        local.map((repo) => <LocalRepo key={repo} repo={repo} />)
      )}
    </Page>
  )
}
