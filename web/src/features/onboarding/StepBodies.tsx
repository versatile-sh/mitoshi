import type { ComponentType, ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { duration } from '../../lib/format'
import { pageTime } from '../../lib/now'
import { Badge, Button, CodeBlock, Icon, LinkButton, Meter, Note, Skeleton, RouteLink } from '../../ui'
import { openHelp } from '../help/helpStore'
import { confirmStep } from './setupState'
import { MCP_COMMAND, MCP_JSON, SAMPLER_STEPS, SERVE_COMMAND } from './snippets'
import { StackCommands } from './StackCommands'
import { missingFix, missingLead, repoScopeMissing, sourceLabel, type GithubStatus } from './read'
import { FollowHere } from '../settings/FollowForm'
import type { SetupFacts, StepId } from './steps'
import { TokenPage, WaysIn } from './WaysIn'

type BodyProps = { facts: SetupFacts; recheck: () => void }

const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="su-fact">
    <dt>{name}</dt>
    <dd>{children}</dd>
  </div>
)

const FixToken = ({ recheck, status }: { recheck: () => void; status: GithubStatus }) => (
  <div className="su-fix">
    <p className="su-text">
      {missingLead(status)} {missingFix(status).text}
    </p>
    <WaysIn status={status} recheck={recheck} />
  </div>
)

const RateFact = ({ status }: { status: GithubStatus }) => {
  const rate = status.rate
  if (status.noLimit) return <span>No limit of requests</span>
  if (!rate) return <span className="muted">Not known yet</span>
  const left = (100 * rate.remaining) / rate.limit
  const reset = Math.max(0, (Date.parse(rate.reset) - pageTime()) / 1000)
  return (
    <span className="su-rate">
      <span>
        {rate.remaining.toLocaleString()} of {rate.limit.toLocaleString()} requests left
        {Number.isFinite(reset) && reset > 0 ? `, all of them again in ${duration(reset)}` : ''}
      </span>
      <Meter
        value={left}
        label="GitHub requests left"
        tone={left < 10 ? 'danger' : left < 25 ? 'warn' : 'ok'}
      />
    </span>
  )
}

const ConnectedGithub = ({ status }: { status: GithubStatus }) => (
  <>
    <dl className="su-facts">
      <Fact name="Token">From {sourceLabel(status.source)}</Fact>
      <Fact name="Its rights">
        {status.scopes === null ? (
          <span className="muted">GitHub does not name them for this kind of token</span>
        ) : status.scopes.length === 0 ? (
          <span className="muted">Public repositories only</span>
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
      <Fact name="This hour">
        <RateFact status={status} />
      </Fact>
    </dl>
    {repoScopeMissing(status.scopes) ? (
      <Note icon="alert">
        This token has neither <code>repo</code> nor <code>public_repo</code>, so GitHub shows it no
        repository. <TokenPage page={status.tokenPage}>Make another one</TokenPage>.
      </Note>
    ) : null}
    <p className="su-text muted">
      Mitoshi reads Actions, Contents and pull requests with it. The token stays inside the program and never
      reaches the browser.
    </p>
  </>
)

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
          On a team server you see what your own GitHub account can read. Sign in with the account of your
          company, then link your GitHub account.
        </p>
        <div className="su-actions">
          <LinkButton href="/auth/login">Sign in</LinkButton>
          <LinkButton href="/auth/link">Link GitHub</LinkButton>
        </div>
      </div>
    )
  const g = facts.github
  if (g.kind === 'skipped')
    return (
      <>
        <p className="su-text">
          This is sample data, and nobody is signed in to GitHub. Start Mitoshi on your machine to see your
          own repositories:
        </p>
        <CodeBlock code={SERVE_COMMAND} label="serve command" />
      </>
    )
  if (g.kind === 'loading') return <Skeleton lines={3} />
  if (g.kind === 'unknown')
    return (
      <p className="su-text">
        This server does not say where its token is from. When you see your runs, it works.
      </p>
    )
  if (g.status.connected) return <ConnectedGithub status={g.status} />
  return <FixToken recheck={recheck} status={g.status} />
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
        A team server shows the repositories that its administrator chose. Ask for yours to be added.
      </p>
    ) : (
      <>
        <p className="su-text">
          {facts.mode === 'demo'
            ? 'Start Mitoshi on your machine, and you see every repository that you can see on GitHub:'
            : 'Is one missing? Add it here:'}
        </p>
        {facts.mode === 'demo' ? <CodeBlock code={SERVE_COMMAND} label="serve command" /> : <FollowHere />}
      </>
    )}
  </>
)

const gives: { icon: 'cpu' | 'memory' | 'disk'; name: string; text: string }[] = [
  {
    icon: 'cpu',
    name: 'CPU per step',
    text: 'Which step uses all of the processor, and which one leaves the machine idle.',
  },
  {
    icon: 'memory',
    name: 'Memory per step',
    text: 'The most that each step used, and what was stopped because no memory was left.',
  },
  {
    icon: 'disk',
    name: 'Disk per step',
    text: 'How long a step waited for the disk, to tell a slow disk from slow code.',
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
      GitHub does not say it. The sampler, a small program in the job, measures it: start it first and stop it
      last. When it has a problem of its own, your job goes on.
    </p>
    <CodeBlock code={SAMPLER_STEPS} label="sampler workflow steps" />
    <p className="su-text muted">
      <code>@main</code> is always the newest version. To decide yourself when it changes, write the id of a
      commit in its place.
      {facts.sampled.kind === 'unsampled'
        ? ` Add these steps to a workflow of ${facts.sampled.repo} and run it once.`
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

const LocalBody = () => (
  <>
    <p className="su-text">
      Put <code>mitoshi run --</code> in front of a command, and Mitoshi keeps it as a run: how long it took
      and what it used of this machine. It stays on this machine, under{' '}
      <RouteLink className="goes" to={href({ name: 'local' })}>
        Runs, Local
      </RouteLink>
      .
    </p>
    <StackCommands />
  </>
)

const AiBody = ({ facts }: BodyProps) => {
  const done = facts.confirmed.includes('ai')
  return (
    <>
      <p className="su-text">
        A coding agent can ask Mitoshi why a run failed and what to change, and gets the same answer as you.
        It can only read. For Claude Code, type this in your project:
      </p>
      <CodeBlock code={MCP_COMMAND} label="Claude Code MCP command" />
      <p className="su-text muted">
        Cursor, VS Code and others take this entry in their list of MCP servers:
      </p>
      <CodeBlock code={MCP_JSON} label="MCP client configuration" />
      <div>
        <Button
          variant={done ? 'secondary' : 'primary'}
          icon="check"
          onClick={() => confirmStep('ai', !done)}
        >
          {done ? 'Undo: not connected yet' : 'I connected it'}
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
