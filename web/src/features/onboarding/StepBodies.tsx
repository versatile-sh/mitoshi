import type { ComponentType, ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { duration } from '../../lib/format'
import { Badge, Button, Icon, LinkButton, Meter, Note, Skeleton, RouteLink } from '../../ui'
import { CodeBlock } from '../local/CodeBlock'
import { openHelp } from '../help/helpStore'
import { confirmStep } from './setupState'
import {
  KEEP_HISTORY_COMMAND,
  LOCAL_RUN_COMMAND,
  LOGIN_COMMAND,
  MCP_COMMAND,
  MCP_JSON,
  SAMPLER_STEPS,
  SERVE_COMMAND,
  TOKEN_COMMAND,
} from './snippets'
import { repoScopeMissing, sourceLabel, type GithubStatus } from './read'
import type { SetupFacts, StepId } from './steps'

type BodyProps = { facts: SetupFacts; recheck: () => void }

const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="su-fact">
    <dt>{name}</dt>
    <dd>{children}</dd>
  </div>
)

const FixToken = ({ recheck, lead }: { recheck: () => void; lead: string }) => (
  <div className="su-fix">
    <p className="su-text">{lead}</p>
    <CodeBlock code={LOGIN_COMMAND} label="GitHub CLI sign-in command" />
    <p className="su-text muted">Or export a token that can read Actions and pull requests:</p>
    <CodeBlock code={TOKEN_COMMAND} label="token export command" />
    <p className="su-text muted">Restart mitoshi so it reads the token, then check again.</p>
    <div>
      <Button icon="refresh" onClick={recheck}>
        Check again
      </Button>
    </div>
  </div>
)

const RateFact = ({ status }: { status: GithubStatus }) => {
  const rate = status.rate
  if (!rate) return <span className="muted">Not measured yet</span>
  const left = (100 * rate.remaining) / rate.limit
  const reset = Math.max(0, (Date.parse(rate.reset) - Date.now()) / 1000)
  return (
    <span className="su-rate">
      <span>
        {rate.remaining.toLocaleString()} of {rate.limit.toLocaleString()} calls left
        {Number.isFinite(reset) && reset > 0 ? `, resets in ${duration(reset)}` : ''}
      </span>
      <Meter value={left} label="GitHub calls left" tone={left < 10 ? 'danger' : left < 25 ? 'warn' : 'ok'} />
    </span>
  )
}

const ConnectedGithub = ({ status }: { status: GithubStatus }) => (
  <>
    <dl className="su-facts">
      <Fact name="Token">Found in {sourceLabel(status.source)}</Fact>
      <Fact name="Scopes">
        {status.scopes === null ? (
          <span className="muted">Not reported. Fine-grained tokens do not list scopes.</span>
        ) : status.scopes.length === 0 ? (
          <span className="muted">No scope: public data only</span>
        ) : (
          <span className="su-scopes">
            {status.scopes.map((s) => (
              <Badge key={s} tone="neutral">
                {s}
              </Badge>
            ))}
          </span>
        )}
      </Fact>
      <Fact name="Rate limit">
        <RateFact status={status} />
      </Fact>
    </dl>
    {repoScopeMissing(status.scopes) ? (
      <Note icon="alert">
        This token has neither <code>repo</code> nor <code>public_repo</code>, so repositories will not load.
        Create a token with one of them.
      </Note>
    ) : null}
    <p className="su-text muted">
      Mitoshi needs read access to Actions and pull requests. The token stays in the mitoshi process and never
      reaches the browser.
    </p>
  </>
)

const missingLead: Record<string, string> = {
  bad_credentials:
    'GitHub rejected the token. It may be expired or revoked. Sign in again or use a new token.',
  rate_limited: 'GitHub is not answering until the rate limit resets. Wait for the reset, then check again.',
  unreachable:
    'Mitoshi could not reach GitHub. Check the network, or the --api-url of a GitHub Enterprise Server.',
}

const GithubBody = ({ facts, recheck }: BodyProps) => {
  const { user } = useConfig()
  if (facts.mode === 'server')
    return facts.signedIn ? (
      <p className="su-text">
        You are signed in{user ? ` as ${user}` : ''} and your GitHub account is linked. Mitoshi shows the
        repositories your account can read.
      </p>
    ) : (
      <div className="su-fix">
        <p className="su-text">
          A team server reads repositories with your own GitHub account. Sign in with your identity provider,
          then link GitHub.
        </p>
        <div className="su-actions">
          <LinkButton href="auth/login">Sign in</LinkButton>
          <LinkButton href="auth/link">Link GitHub</LinkButton>
        </div>
      </div>
    )
  const g = facts.github
  if (g.kind === 'skipped')
    return (
      <>
        <p className="su-text">
          You are looking at demo data, so no GitHub token is in use. Start mitoshi against your own
          repository to connect:
        </p>
        <CodeBlock code={SERVE_COMMAND} label="serve command" />
      </>
    )
  if (g.kind === 'loading') return <Skeleton lines={3} />
  if (g.kind === 'unknown')
    return (
      <p className="su-text">
        This server does not report its token. Mitoshi reads it from <code>MITOSHI_TOKEN</code>,{' '}
        <code>GH_TOKEN</code>, <code>GITHUB_TOKEN</code>, then <code>gh auth token</code>. If your runs load,
        it works.
      </p>
    )
  if (g.status.connected) return <ConnectedGithub status={g.status} />
  const lead =
    g.status.source === 'none'
      ? 'Mitoshi found no token in MITOSHI_TOKEN, GH_TOKEN, GITHUB_TOKEN or gh auth token. Use either one:'
      : (missingLead[g.status.problem] ?? 'The token does not work. Use either one:')
  return <FixToken recheck={recheck} lead={lead} />
}

const FollowBody = ({ facts }: BodyProps) => (
  <>
    {facts.followed.length > 0 ? (
      <ul className="su-repos">
        {facts.followed.map((r) => (
          <li key={r}>
            <RouteLink className="mono" to={href({ name: 'runs', repo: r })}>
              {r}
            </RouteLink>
          </li>
        ))}
      </ul>
    ) : null}
    {facts.mode === 'server' ? (
      <p className="su-text muted">
        {facts.discovery === 'rbac-only'
          ? 'Repositories come from RBAC bindings, not GitHub discovery. Ask an administrator for a binding.'
          : 'A team server follows the repositories of its configuration. Ask an administrator to add yours.'}
      </p>
    ) : (
      <>
        <p className="su-text">
          {facts.followed.length > 0
            ? 'Repeat --repo to follow more, and keep history across restarts with --store.'
            : 'Mitoshi follows the repositories you name when you start it. Repeat --repo for more.'}
        </p>
        <CodeBlock code={SERVE_COMMAND} label="serve command" />
        {facts.followed.length > 0 ? (
          <CodeBlock code={KEEP_HISTORY_COMMAND} label="keep history command" />
        ) : null}
      </>
    )}
  </>
)

const gives: { icon: 'cpu' | 'memory' | 'disk'; name: string; text: string }[] = [
  {
    icon: 'cpu',
    name: 'CPU per step',
    text: 'Which step pins the cores at 90% or more, and which leave the runner idle.',
  },
  {
    icon: 'memory',
    name: 'Memory per step',
    text: 'The peak of each step and any out-of-memory kill, before the runner dies.',
  },
  {
    icon: 'disk',
    name: 'Disk per step',
    text: 'I/O wait and disk traffic, to tell a slow disk from slow code.',
  },
]

const SamplerBody = ({ facts }: BodyProps) => (
  <>
    <ul className="su-gives">
      {gives.map((g) => (
        <li key={g.name}>
          <Icon name={g.icon} size={16} />
          <span>
            <strong>{g.name}.</strong> {g.text}
          </span>
        </li>
      ))}
    </ul>
    <p className="su-text">
      Start the sampler first in the job and stop it last. It records its own CPU and memory and exits 0 on
      its own errors, so it does not fail the job.
    </p>
    <CodeBlock code={SAMPLER_STEPS} label="sampler workflow steps" />
    <p className="su-text muted">
      <code>@main</code> follows the default branch; pin the action to a commit SHA in your own workflows.
      {facts.sampled.kind === 'unsampled'
        ? ` The latest run of ${facts.sampled.repo} has no samples yet: add the steps to that workflow and run it once.`
        : facts.sampled.kind === 'no-runs'
          ? ' Mitoshi checks the latest run of a followed repository, so it needs one run first.'
          : ''}
    </p>
    <div>
      <Button
        variant="ghost"
        icon="book"
        onClick={() => openHelp({ view: 'guide', guide: '04-sampler-action' })}
      >
        Read the sampler guide
      </Button>
    </div>
  </>
)

const LocalBody = ({ facts }: BodyProps) => (
  <>
    <p className="su-text">
      Run any command through mitoshi. It is recorded as a run with step timings and runner samples, and shows
      under Local runs. Nothing leaves 127.0.0.1.
    </p>
    <CodeBlock code={LOCAL_RUN_COMMAND} label="local run command" />
    <div>
      <LinkButton href={href({ name: 'local' })} icon="arrow-right">
        {facts.localRepos.length > 0 ? 'Open Local runs' : 'Go to Local runs'}
      </LinkButton>
    </div>
  </>
)

const AiBody = ({ facts }: BodyProps) => {
  const done = facts.confirmed.includes('ai')
  return (
    <>
      <p className="su-text">
        Mitoshi has a read-only MCP server. Your agent can list runs, read findings and get a ready fix prompt
        for a failed run. In Claude Code:
      </p>
      <CodeBlock code={MCP_COMMAND} label="Claude Code MCP command" />
      <p className="su-text muted">Any other MCP client takes this entry in its configuration:</p>
      <CodeBlock code={MCP_JSON} label="MCP client configuration" />
      <div>
        <Button
          variant={done ? 'secondary' : 'primary'}
          icon="check"
          onClick={() => confirmStep('ai', !done)}
        >
          {done ? 'Undo: not connected yet' : 'I connected my AI'}
        </Button>
      </div>
    </>
  )
}

const bodies: Record<StepId, ComponentType<BodyProps>> = {
  github: GithubBody,
  follow: FollowBody,
  sampler: SamplerBody,
  local: LocalBody,
  ai: AiBody,
}

export const StepBody = ({ id, facts, recheck }: BodyProps & { id: StepId }) => {
  const Body = bodies[id]
  return <Body facts={facts} recheck={recheck} />
}
