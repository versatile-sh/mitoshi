import { href, parseRoute } from '../../app/route'
import { isFailedItem } from '../../model/conclusion'
import type { IconName } from '../../ui'
import type { Gate } from '../actions/derive'
import type { RunAsk } from '../actions/runQuestion'
import { isSilentJob, isSilentStep } from '../joblog/api'
import { isPipelineView, paneOf, resolveTab, runTabLabel, type RunRoute } from '../run/tabs'
import { githubOf, jobHref, logHref } from './addresses'
import type { Held } from './held'
import { mayHaveScript } from './stepCommand'
import type { Thing } from './target'
import { testCommand } from './testCommand'

export type CopyKind = 'link' | 'results' | 'failing' | 'command' | 'line' | 'branch' | 'name'

/** What choosing an item does: go to an address of the app, open one in a new tab, copy something, ask before a change, or turn a favourite or a follow over. */
export type Act =
  | { kind: 'go'; to: string }
  | { kind: 'out'; to: string }
  | { kind: 'copy'; what: CopyKind }
  | { kind: 'ask'; what: RunAsk | 'quarantine' | 'lift' }
  | { kind: 'favourite' }
  | { kind: 'follow'; on: boolean }

/** What an item says once it has done what it promised; null for one that leads elsewhere or asks first. */
export const doneOf = (act: Act): string | null => {
  if (act.kind === 'copy') return 'Copied'
  return act.kind === 'follow' && act.on ? 'Following' : null
}

export type Entry = {
  id: string
  label: string
  icon: IconName
  act: Act
  disabled?: boolean
}

/** Items that belong together; `note` says why one of them is missing or cannot be used. */
export type Group = { entries: Entry[]; note: string | null }

/** What decides over the items of a thing: what is known of it, the address on screen, the page of its run when that is on screen, whether its row shows a line of a log, and what this reader may do. */
export type Facts = Held & {
  here: string
  screen: RunRoute | null
  text: boolean
  gate: Gate | null
  favourite: boolean
  quarantining: { allowed: true } | { allowed: false; reason: string }
}

type Of<K extends Thing['kind']> = Extract<Thing, { kind: K }>

const goes = (id: string, label: string, icon: IconName, to: string): Entry => ({
  id,
  label,
  icon,
  act: { kind: 'go', to },
})

const opens = (label: string, to: string): Entry => goes('open', label, 'arrow-right', to)

const newTab = (to: string): Entry => ({
  id: 'tab',
  label: 'Open in new tab',
  icon: 'browser',
  act: { kind: 'out', to },
})

const onGithub = (thing: Thing, { origin }: Held, label = 'Open on GitHub'): Entry[] => {
  const to = githubOf(thing, origin)
  return to === null ? [] : [{ id: 'github', label, icon: 'external', act: { kind: 'out', to } }]
}

const copies = (what: CopyKind, label: string, icon: IconName = 'copy'): Entry => ({
  id: `copy-${what}`,
  label,
  icon,
  act: { kind: 'copy', what },
})

const link = copies('link', 'Copy link', 'link')

const asks = (what: RunAsk | 'quarantine' | 'lift', label: string, icon: IconName, off: boolean): Entry => ({
  id: what,
  label,
  icon,
  act: { kind: 'ask', what },
  ...(off ? { disabled: true } : {}),
})

const group = (...entries: Entry[]): Group => ({ entries, note: null })

const following = ({ run, follow }: Facts): Group => {
  if (follow)
    return group({
      id: 'unfollow',
      label: follow.status === 'completed' ? 'Remove from Following' : 'Stop following',
      icon: 'x',
      act: { kind: 'follow', on: false },
    })
  return follow === null && run && run.status !== 'completed'
    ? group({ id: 'follow', label: 'Follow', icon: 'bell', act: { kind: 'follow', on: true } })
    : group()
}

const relatedRuns = (thing: Of<'run'>, { run }: Facts): Group => {
  const { repo } = thing.run
  const toWorkflow = run
    ? href({ name: 'repo', repo, tab: 'workflows', workflow: run.workflow_path ?? run.workflow })
    : ''
  const toBranch = run?.branch ? href({ name: 'repo', repo, tab: 'runs', q: run.branch }) : ''
  const off = run ? {} : { disabled: true }
  return group(
    ...(run?.workflow === ''
      ? []
      : [{ ...goes('workflow', 'Runs of this workflow', 'workflow', toWorkflow), ...off }]),
    ...(run && !run.branch ? [] : [{ ...goes('branch', 'Runs of this branch', 'branch', toBranch), ...off }]),
  )
}

const runChanges = (thing: Of<'run'>, { run, origin, gate }: Facts): Group => {
  if (githubOf(thing, origin) === null) return group()
  const off = !run || gate?.mode !== 'open'
  const entries =
    run && run.status !== 'completed'
      ? [asks('cancel', 'Cancel run', 'stop', off)]
      : [
          asks('rerun', 'Run all jobs again', 'refresh', off),
          ...(run && isFailedItem(run)
            ? [asks('rerun-failed', 'Run failed jobs again', 'refresh', off)]
            : []),
        ]
  return { entries, note: gate?.mode === 'locked' ? gate.reason : null }
}

/** A link to a part of a run says which part it opens. */
const runPart = (to: string): string => {
  const at = parseRoute(to)
  const tab = (at.name === 'run' && at.tab) || 'summary'
  if (tab === 'summary') return 'Open run'
  return tab === 'compare' ? 'Open comparison' : `Open ${runTabLabel[tab].toLowerCase()}`
}

const runMenu = (thing: Of<'run'>, facts: Facts): Group[] => [
  group(opens(runPart(thing.href), thing.href), newTab(thing.href), ...onGithub(thing, facts)),
  following(facts),
  group(link, copies('results', 'Copy for AI', 'spark')),
  relatedRuns(thing, facts),
  runChanges(thing, facts),
]

/** A job that nobody has read may have failed, unless its whole run passed. */
const mayHaveFailed = ({ job, run }: Facts): boolean =>
  job ? isFailedItem(job) : run?.conclusion !== 'success'

const jobMenu = (thing: Of<'job'>, facts: Facts): Group[] => [
  group(
    opens('Open job', jobHref(thing.run, thing.job, facts.screen)),
    ...(facts.job && isSilentJob(facts.job)
      ? []
      : [goes('log', 'Open job log', 'logs', logHref(thing.run, thing.job, {}, facts.screen))]),
    newTab(thing.href),
    ...onGithub(thing, facts),
  ),
  group(link, ...(mayHaveFailed(facts) ? [copies('failing', 'Copy failing lines')] : [])),
]

const silentStepMenu = (thing: Of<'step'>, facts: Facts, skipped: boolean): Group[] => {
  const web = onGithub(thing, facts, 'Open step on GitHub')
  return [
    {
      entries: web.length > 0 ? web : [opens('Open job', jobHref(thing.run, thing.job, facts.screen))],
      note: skipped ? 'Skipped, so it has no log.' : 'Not started yet, so it has no log.',
    },
  ]
}

const stepMenu = (thing: Of<'step'>, facts: Facts): Group[] => {
  const { job, step, screen } = facts
  if (step && isSilentStep(step)) return silentStepMenu(thing, facts, step.conclusion === 'skipped')
  const noScript = job && step && !(job.status === 'completed' && mayHaveScript(step, job.step_views ?? []))
  return [
    group(
      goes('open', 'Open step log', 'logs', logHref(thing.run, thing.job, { step: thing.step }, screen)),
      newTab(thing.href),
      ...onGithub(thing, facts, 'Open step on GitHub'),
    ),
    group(link, ...(noScript ? [] : [copies('command', 'Copy command', 'terminal')])),
  ]
}

const showsLog = (screen: RunRoute, job: number): boolean => {
  const tab = resolveTab(screen, true)
  return (
    (tab === 'jobs' || isPipelineView(tab)) &&
    (screen.job ?? job) === job &&
    paneOf(screen, screen.job) === 'logs'
  )
}

const lineMenu = (thing: Of<'line'>, facts: Facts): Group[] => {
  const { run, job, step, line } = thing
  const { screen } = facts
  return [
    group(copies('line', 'Copy line'), copies('link', 'Copy link to line', 'link')),
    group(
      ...(screen && showsLog(screen, job)
        ? []
        : [goes('open', 'Open in job log', 'logs', logHref(run, job, { step, line }, screen))]),
      newTab(thing.href),
      ...onGithub(thing, facts, step ? 'Open step on GitHub' : 'Open job on GitHub'),
    ),
  ]
}

const testMenu = (thing: Of<'test'>, { test, quarantining }: Facts): Group[] => {
  const command = test ? testCommand({ ...test, line: test.line ?? 0 }) : undefined
  const aside = test?.quarantine != null && !test.quarantine.expired
  const off = !quarantining.allowed
  return [
    group(
      ...(thing.run ? [opens('Open test', thing.href)] : []),
      goes('history', 'Open history', 'clock', href({ name: 'e2e', repo: thing.repo, test: thing.test })),
      newTab(thing.href),
    ),
    group(
      link,
      copies('name', 'Copy test name'),
      ...(command === null
        ? []
        : [
            copies(
              'command',
              command?.runs === 'file' ? 'Copy command of its file' : 'Copy test command',
              'terminal',
            ),
          ]),
    ),
    {
      entries: [
        aside
          ? asks('lift', 'Lift quarantine', 'flag', off)
          : asks('quarantine', 'Quarantine this test', 'flag', off),
      ],
      note: quarantining.allowed ? null : quarantining.reason,
    },
  ]
}

const repoMenu = (thing: Of<'repo'>, facts: Facts): Group[] => [
  group(
    opens(
      thing.href === href({ name: 'repo', repo: thing.repo, tab: 'overview' })
        ? 'Open repository'
        : 'Open page',
      thing.href,
    ),
    newTab(thing.href),
    ...onGithub(thing, facts),
  ),
  group({
    id: 'favourite',
    label: facts.favourite ? 'Remove from favourites' : 'Add to favourites',
    icon: 'star',
    act: { kind: 'favourite' },
  }),
  group(link, copies('name', 'Copy name')),
]

const groupsOf = (thing: Thing, facts: Facts): Group[] => {
  switch (thing.kind) {
    case 'run':
      return runMenu(thing, facts)
    case 'job':
      return jobMenu(thing, facts)
    case 'step':
      return stepMenu(thing, facts)
    case 'line':
      return lineMenu(thing, facts)
    case 'test':
      return testMenu(thing, facts)
    case 'pr':
      return [
        group(opens('Open pull request', thing.href), newTab(thing.href), ...onGithub(thing, facts)),
        group(link, ...(facts.pr?.branch ? [copies('branch', 'Copy branch name', 'branch')] : [])),
      ]
    case 'file':
      return [
        group(opens('Open changes', thing.href), newTab(thing.href), ...onGithub(thing, facts)),
        group(link, copies('name', 'Copy path')),
      ]
    case 'workflow':
      return [
        group(opens('Open workflow', thing.href), newTab(thing.href), ...onGithub(thing, facts)),
        group(link),
      ]
    case 'repo':
      return repoMenu(thing, facts)
    default:
      return [group(opens('Open page', thing.href), newTab(thing.href)), group(link)]
  }
}

const ofText = (thing: Thing, { text }: Facts): Group[] =>
  text && thing.kind !== 'line' ? [group(copies('line', 'Copy line'))] : []

/** The menu of a thing, from reading to changing it. What cannot be done with it is left out, and so is the way to the address on screen. */
export const menuOf = (thing: Thing, facts: Facts): Group[] =>
  [...ofText(thing, facts), ...groupsOf(thing, facts)]
    .map(({ entries, note }) => ({
      entries: entries.filter(({ act }) => act.kind !== 'go' || act.to !== facts.here),
      note,
    }))
    .filter((g) => g.entries.length > 0)
