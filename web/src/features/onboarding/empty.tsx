import type { ReactNode } from 'react'
import { setTimeRange, useTimeRange, type Range } from '../../app/range'
import { useConfig } from '../../app/config'
import { showsOne } from '../../app/narrow'
import { filtersOf, followed } from '../../app/pageFilters'
import { href, useRouteFact, type Route } from '../../app/route'
import { replaceSearch } from '../../app/urlState'
import { useUrlVariables, variableKeys, writeVariable } from '../../app/variables'
import { projectFile } from '../../lib/docs'
import { repoWeb } from '../../lib/githubWeb'
import { listOrgs, orgsOf } from '../../lib/workspace'
import type { AppConfig } from '../../model/types'
import { Button, CodeBlock, Empty, LinkButton, Skeleton } from '../../ui'
import { isLocalRepo } from '../fleet/derive'
import { firstReadText, useFirstReadScope, useIdleRepos } from '../fleet/firstRead'
import { openHelp } from '../help/helpStore'
import { useSignOut } from '../login/useSignOut'
import { FollowHere } from '../settings/FollowForm'
import { StackCommands } from './StackCommands'
import { emptyReasonOf, type EmptyReason } from './emptyReason'
import { SAMPLER_STEPS } from './snippets'
import { useGithubLink } from './useGithubLink'
import { missingFix, missingLead } from './read'
import { SeeExample, WaysIn } from './WaysIn'
import './empty.css'

type ButtonAction = { kind: 'button'; label: string; onClick: () => void; primary?: boolean }

export type EmptyAction =
  | { kind: 'command'; code: string; label: string }
  | { kind: 'stacks' }
  | { kind: 'link'; href: string; label: string; external?: boolean; primary?: boolean }
  | ButtonAction
  | { kind: 'form'; form: ReactNode }

const GUIDE = /^guide\/(.+)\.md$/

/** One page of the project documentation: a guide opens in Help at the chapter, every other file on GitHub. */
export const docsAction = (file: string, label: string, anchor = ''): EmptyAction => {
  const guide = GUIDE.exec(file)?.[1]
  return guide
    ? {
        kind: 'button',
        label,
        onClick: () =>
          openHelp({ view: 'guide', guide, ...(anchor ? { anchor: anchor.replace('#', '') } : {}) }),
      }
    : { kind: 'link', href: projectFile(`docs/${file}${anchor}`), label, external: true }
}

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
      return <StackCommands />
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
  also?: EmptyAction | null | undefined
  example?: string
}

/** An empty panel that says why it is empty and offers the action that fills it, `also` a second one that may, with `example` as the route that shows it filled with sample data; while repositories are still being read for the first time it says that instead. */
export const GuidedEmpty = (props: GuidedEmptyProps) => {
  const read = useFirstReadScope()
  const { title, why, action, also, example }: GuidedEmptyProps = read ? firstReadText(read) : props
  return (
    <div className="ge">
      <Empty title={title}>{why}</Empty>
      {action ? (
        <div className="ge-action">
          <Action action={action} />
          {also ? <Action action={also} /> : null}
          {example ? <SeeExample at={example} /> : null}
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

/** The action that widens the time range one step, or null when it is already the widest or custom, and where no workflow ever ran, because no range shows more there. */
export const useWidenAction = (): EmptyAction | null => {
  const time = useTimeRange()
  const idle = useIdleRepos()
  if (idle || time.kind !== 'preset') return null
  const next = WIDER[time.preset]
  return next
    ? {
        kind: 'button',
        label: widerLabel[time.preset],
        onClick: () => setTimeRange({ kind: 'preset', preset: next }),
      }
    : null
}

const filterText = (route: Route): string => filtersOf(route).join(' ')

/** The action that takes away the filters which narrow the page, or null when none does. */
export const useUnfilterAction = (): ButtonAction | null => {
  const obeyed = useRouteFact(filterText).split(' ')
  const single = useRouteFact(showsOne)
  const vars = useUrlVariables()
  const held = variableKeys.filter((k) => obeyed.includes(k) && followed(vars[k], single).length > 0)
  return held.length > 0
    ? {
        kind: 'button',
        label: held.length > 1 ? 'Clear the filters' : 'Clear the filter',
        onClick: () =>
          replaceSearch((q) => {
            for (const k of held) writeVariable(q, k, [])
          }),
      }
    : null
}

type NeverRanProps = { repos: readonly string[]; clear?: EmptyAction | null }

/** Repositories in which no workflow ever ran: what makes the first run, and an example of what the page shows then. */
export const NeverRan = ({ repos, clear = null }: NeverRanProps) => {
  const [repo = ''] = repos
  const fill: EmptyAction =
    repos.length === 1
      ? {
          kind: 'link',
          href: `${repoWeb({ repo })}/actions`,
          label: 'Open Actions on GitHub',
          external: true,
        }
      : docsAction(
          'guide/33-which-repositories-appear.md',
          'Choose other repositories',
          '#choose-the-repositories',
        )
  return (
    <GuidedEmpty
      title="No workflow has run here yet"
      why={
        repos.length === 1
          ? `GitHub has no run of ${repo}. Add a workflow, a file that says what to do after each push, and its runs appear here by themselves.`
          : `GitHub has no run of these ${repos.length} repositories. Add a workflow, a file that says what to do after each push, to one of them, or follow a repository that has one.`
      }
      action={clear ?? fill}
      also={clear ? fill : null}
      example={href({ name: 'overview' })}
    />
  )
}

type NothingInRangeProps = {
  title: string
  why: ReactNode
  /** Another panel of the page says it when no workflow ever ran. */
  beside?: boolean
}

/** Nothing in the time range: offers a wider one, and to clear the filters first when they narrow the page. Where no workflow ever ran it says that instead. */
export const NothingInRange = ({ title, why, beside = false }: NothingInRangeProps) => {
  const idle = useIdleRepos()
  const widen = useWidenAction()
  const clear = useUnfilterAction()
  if (idle) return beside ? <GuidedEmpty title={title} why={why} /> : <NeverRan repos={idle} clear={clear} />
  return <GuidedEmpty title={title} why={why} action={clear ?? widen} also={clear ? widen : null} />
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
  const { data: github, isLoading, refetch } = useGithubLink()
  if (isLoading) return <Skeleton lines={4} />
  if (github && !github.connected)
    return (
      <GuidedEmpty
        title="GitHub is not connected"
        why={`${missingLead(github)} ${missingFix(github).text}`}
        action={{ kind: 'form', form: <WaysIn status={github} recheck={() => void refetch()} /> }}
      />
    )
  return (
    <GuidedEmpty
      title="No repository followed yet"
      why="Name one that your token can read, and its runs, pull requests and health appear here."
      action={{ kind: 'form', form: <FollowHere /> }}
      example={href({ name: 'overview' })}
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
  isLocalRepo(repo) ? (
    <GuidedEmpty
      title="No runs yet"
      why="Nothing was recorded for this directory. Run a command through mitoshi and it shows up here."
      action={{ kind: 'stacks' }}
    />
  ) : (
    <NeverRan repos={[repo]} />
  )

/** A job whose machine was not measured: the sampler steps to add. */
export const NoSamples = () => (
  <GuidedEmpty
    title="CPU, memory and disk were not measured"
    why="GitHub does not say what a step used of its machine. The sampler, a small program in the job, measures it. Add these steps to the job and run it again."
    action={{ kind: 'command', code: SAMPLER_STEPS, label: 'sampler workflow steps' }}
  />
)

/** No recorded local run: the command that records one. */
export const NoLocalRuns = () => (
  <GuidedEmpty
    title="No runs recorded"
    why="Nothing was recorded for this repository yet. Run a command through mitoshi and it appears here."
    action={{ kind: 'stacks' }}
  />
)
