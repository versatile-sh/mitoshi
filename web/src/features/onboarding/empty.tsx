import type { ReactNode } from 'react'
import { setTimeRange, useTimeRange, type Range } from '../../app/range'
import { editPlace } from '../../app/address'
import { useConfig } from '../../app/config'
import { href, runHref, type Route } from '../../app/route'
import { plural } from '../../lib/format'
import { listOrgs, orgsOf } from '../../lib/workspace'
import type { AppConfig, RunSummary } from '../../model/types'
import { Button, CodeBlock, Empty, LinkButton, Skeleton } from '../../ui'
import { firstReadText, useFirstReadScope } from '../fleet/firstRead'
import { useSignOut } from '../login/useSignOut'
import { FollowHere } from '../settings/FollowForm'
import { StackCommands } from './StackCommands'
import { emptyReasonOf, type EmptyReason } from './emptyReason'
import { SAMPLER_STEPS } from './snippets'
import { useGithubLink } from './useGithubLink'
import { missingFix, missingLead } from './read'
import './empty.css'

export type EmptyAction =
  | { kind: 'command'; code: string; label: string }
  | { kind: 'stacks'; mode: 'sampler' | 'local' }
  | { kind: 'link'; href: string; label: string; external?: boolean; primary?: boolean }
  | { kind: 'button'; label: string; onClick: () => void; primary?: boolean }
  | { kind: 'form'; form: ReactNode }

const DOCS_BASE = 'https://github.com/versatile-sh/mitoshi/blob/main/docs'

/** An external link to one page of the project documentation. */
export const docsAction = (file: string, label: string, anchor = ''): EmptyAction => ({
  kind: 'link',
  href: `${DOCS_BASE}/${file}${anchor}`,
  label,
  external: true,
})

/** A link to one route of the portal. */
export const routeAction = (route: Route, label: string): EmptyAction => ({
  kind: 'link',
  href: href(route),
  label,
})

const Action = ({ action }: { action: EmptyAction }) => {
  switch (action.kind) {
    case 'command':
      return <CodeBlock code={action.code} label={action.label} />
    case 'stacks':
      return <StackCommands mode={action.mode} />
    case 'form':
      return action.form
    case 'link':
      return (
        <LinkButton
          href={action.href}
          {...(action.external ? { external: true } : {})}
          {...(action.primary ? { variant: 'primary' as const } : {})}
        >
          {action.label}
        </LinkButton>
      )
    default:
      return (
        <Button onClick={action.onClick} {...(action.primary ? { variant: 'primary' as const } : {})}>
          {action.label}
        </Button>
      )
  }
}

type GuidedEmptyProps = {
  title: string
  why: ReactNode
  action?: EmptyAction | null | undefined
  example?: string
}

/** An empty panel that says why it is empty and offers the one action that fills it, with `example` as the route that shows it filled with sample data; while repositories are still being read for the first time it says that instead. */
export const GuidedEmpty = (props: GuidedEmptyProps) => {
  const read = useFirstReadScope()
  const { title, why, action, example }: GuidedEmptyProps = read ? firstReadText(read) : props
  return (
    <div className="ge">
      <Empty title={title}>{why}</Empty>
      {action ? (
        <div className="ge-action">
          <Action action={action} />
          {example ? (
            <LinkButton href={editPlace(example, (q) => q.set('demo', ''))} apart>
              See an example
            </LinkButton>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

const WIDER: Record<Range, Range | null> = {
  '1h': '24h',
  '6h': '24h',
  '24h': '7d',
  '7d': '30d',
  '14d': '30d',
  '30d': null,
}

const widerLabel: Record<Range, string> = {
  '1h': 'Show the last 24 hours',
  '6h': 'Show the last 24 hours',
  '24h': 'Show the last 7 days',
  '7d': 'Show the last 30 days',
  '14d': 'Show the last 30 days',
  '30d': '',
}

/** The action that widens the time range one step, or null when it is already the widest or custom. */
export const useWidenAction = (): EmptyAction | null => {
  const time = useTimeRange()
  if (time.kind !== 'preset') return null
  const next = WIDER[time.preset]
  return next
    ? {
        kind: 'button',
        label: widerLabel[time.preset],
        onClick: () => setTimeRange({ kind: 'preset', preset: next }),
      }
    : null
}

/** Nothing in the time range: says what the range is and offers a wider one. */
export const NothingInRange = ({ title, why }: { title: string; why: ReactNode }) => {
  const widen = useWidenAction()
  return <GuidedEmpty title={title} why={why} action={widen} />
}

const signedInAs = (config: AppConfig): string => (config.user && config.user !== 'sso' ? config.user : '')

const orgOf = (config: AppConfig): string =>
  (config.org ? listOrgs(config.org) : orgsOf(config.repos).slice(0, 1)).join(', ')

const NoGithubAccess = ({ config }: { config: AppConfig }) => {
  const signOut = useSignOut()
  const login = signedInAs(config)
  return (
    <GuidedEmpty
      title="No repository to show"
      why={
        <>
          <span>
            Your GitHub account can&apos;t read any repository of {orgOf(config) || 'this organization'}. Ask
            an org admin for access.
          </span>
          {login ? (
            <span className="ge-who">
              Signed in as <span className="mono">{login}</span>
            </span>
          ) : null}
        </>
      }
      action={{ kind: 'button', label: 'Switch account', onClick: signOut }}
    />
  )
}

const ReasonEmpty = ({ config, reason }: { config: AppConfig; reason: EmptyReason }) => {
  switch (reason) {
    case 'signed_out':
      return (
        <GuidedEmpty
          title="Sign in to see your repositories"
          why="Mitoshi shows the repositories your GitHub account can read, and nothing else."
          action={{ kind: 'link', href: href({ name: 'login' }), label: 'Sign in', primary: true }}
        />
      )
    case 'no_github_access':
      return <NoGithubAccess config={config} />
    case 'nothing_followed':
      return (
        <GuidedEmpty
          title="No repository followed yet"
          why={
            <>
              This server follows no repository. An administrator sets <code className="mono">org:</code> in
              the server configuration and restarts it.
            </>
          }
          action={docsAction('CONFIG.md', 'Read the configuration reference')}
        />
      )
    case 'nothing_opened':
      return (
        <GuidedEmpty
          title="No repository is open to you"
          why="Your account has no GitHub login, and no repository that this server follows is open to it. Ask an administrator, or link a GitHub account to see what it can read."
          action={{ kind: 'link', href: '/auth/link', label: 'Link GitHub account' }}
        />
      )
    default:
      return (
        <GuidedEmpty
          title="Link your GitHub account"
          why="You are signed in with your company identity. Link your GitHub account so mitoshi can show only the repositories you can read."
          action={{ kind: 'link', href: '/auth/link', label: 'Link GitHub account', primary: true }}
        />
      )
  }
}

const NothingFollowedHere = () => {
  const { data: github, isLoading } = useGithubLink()
  if (isLoading) return <Skeleton lines={4} />
  if (github && !github.connected) {
    const fix = missingFix(github)
    return (
      <GuidedEmpty
        title="GitHub is not connected"
        why={`${missingLead(github)} ${fix.text}`}
        action={fix.command ? { kind: 'command', ...fix.command } : null}
      />
    )
  }
  return (
    <GuidedEmpty
      title="No repository followed yet"
      why="Name one that your token can read, and its runs, pull requests and health appear here."
      action={{ kind: 'form', form: <FollowHere /> }}
    />
  )
}

/** No repository is followed: why, by the server's reason on a team server (never opening one for you), else how to connect GitHub or a form that follows one. */
export const NoFollowedRepos = () => {
  const config = useConfig()
  const reason = config.mode === 'server' ? emptyReasonOf(config) : null
  if (reason) return <ReasonEmpty config={config} reason={reason} />
  return config.mode === 'server' ? (
    <GuidedEmpty
      title="No repository followed yet"
      why="This team server follows the repositories of its configuration, and none is set. Ask an administrator to add yours."
      action={{ kind: 'link', href: href({ name: 'settings' }), label: 'Open Settings' }}
    />
  ) : (
    <NothingFollowedHere />
  )
}

/** A repository with no listed run: how to get the first one. */
export const NoRuns = ({ repo }: { repo: string }) =>
  repo.startsWith('local/') ? (
    <GuidedEmpty
      title="No runs yet"
      why="Nothing was recorded for this directory. Run a command through mitoshi and it shows up here."
      action={{ kind: 'stacks', mode: 'local' }}
    />
  ) : (
    <GuidedEmpty
      title="No runs yet"
      why={`Mitoshi lists the runs GitHub reports for ${repo || 'this repository'}, and it reported none. Push a commit or re-run a workflow and the run appears here live.`}
      action={
        repo
          ? {
              kind: 'link',
              href: `https://github.com/${repo}/actions`,
              label: 'Open Actions on GitHub',
              external: true,
            }
          : null
      }
    />
  )

/** A job without runner samples: the sampler steps to add. */
export const NoSamples = () => (
  <GuidedEmpty
    title="No runner samples for this run"
    why="This job ran without the sampler, so Mitoshi has no CPU, memory or disk readings for its steps. Add these steps to the job and run it again."
    action={{ kind: 'command', code: SAMPLER_STEPS, label: 'sampler workflow steps' }}
  />
)

/** No recorded local run: the command that records one. */
export const NoLocalRuns = () => (
  <GuidedEmpty
    title="No runs recorded"
    why="Nothing was recorded for this repository yet. Run a command through mitoshi and it appears here."
    action={{ kind: 'stacks', mode: 'local' }}
  />
)

type HistoryProps = {
  repo: string
  listed: number
  completed: number
  inRange: number
  newest?: Pick<RunSummary, 'id' | 'attempt'> | undefined
}

/** The trend has no point: how many runs exist, what is missing and the one step that fills it. */
export const NoHistory = ({ repo, listed, completed, inRange, newest }: HistoryProps) => {
  const widen = useWidenAction()
  if (listed === 0)
    return (
      <GuidedEmpty
        title="No history yet"
        why="Mitoshi found no run of this repository in the selected time range, so there is nothing to trend. A trend needs finished runs."
        action={
          widen ??
          (repo
            ? {
                kind: 'link',
                href: `https://github.com/${repo}/actions`,
                label: 'Open Actions on GitHub',
                external: true,
              }
            : null)
        }
      />
    )
  if (completed === 0)
    return (
      <GuidedEmpty
        title="No history yet"
        why={`${plural(listed, 'run')} listed, none completed. A trend needs finished runs; it appears when the first one completes.`}
        action={
          newest
            ? {
                kind: 'link',
                href: runHref({ repo, id: newest.id, attempt: newest.attempt }),
                label: 'Watch the newest run',
              }
            : null
        }
      />
    )
  if (inRange === 0)
    return (
      <GuidedEmpty
        title="No history yet"
        why={`${plural(completed, 'run')} completed, none in the selected time range. The trend only draws runs inside it.`}
        action={widen}
      />
    )
  return (
    <GuidedEmpty
      title="No history yet"
      why={`${plural(inRange, 'run')} completed in this range, but the server has no stored history point for them yet. It fills as finished runs are stored.`}
    />
  )
}
