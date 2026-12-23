import { addressOf } from '../../app/address'
import { ranges, rangeLabel, type Range } from '../../app/range'
import { href, isPage, parseRoute, runHref } from '../../app/route'
import { own } from '../../lib/own'
import { shortRepo } from '../../lib/repo'
import { runIdLabel, runName, runWorkflowLine } from '../../lib/runName'
import { closeLarge, openLarge } from '../../lib/panelLink'
import { orgLabel, sameOrg } from '../../lib/workspace'
import { navPageOf } from '../../shell/nav'
import type { SizedPanel } from '../../ui'
import { runGateOf } from '../actions/derive'
import { repoOfThing } from '../context/addresses'
import { testName } from '../context/copies'
import { actionsOff, heldFor, screenOf, type Held, type Queries } from '../context/held'
import { doneOf, menuOf, type Facts, type Group } from '../context/items'
import { ofAttempt, thingAt, type Thing } from '../context/target'
import type { Doing } from '../context/useActs'
import { entryOf, HERE, line, type Entry } from './entry'
import { followOf, type Known, type KnownRun } from './known'

/** What the actions on things are made from: the cache, the address on screen, the repository its page shows alone and what this person may do. Where nobody has asked yet whether a run may be changed, the question before the change finds out. */
export type Reach = {
  queries: Queries
  known: Known
  here: string
  only: string | null
  org: string
  isFavourite: (repo: string) => boolean
  quarantining: Facts['quarantining']
  act: (doing: Doing) => Promise<void> | undefined
}

/** How many runs that are not on screen bring their actions. */
const MOST_RUNS = 20

/** Other words people use for an action. */
const ALSO: Readonly<Record<string, readonly string[]>> = {
  rerun: ['Rerun', 'Retry', 'Restart'],
  'rerun-failed': ['Rerun', 'Retry', 'Restart'],
  cancel: ['Stop', 'Abort'],
  follow: ['Watch', 'Notify me'],
  unfollow: ['Unfollow'],
  favourite: ['Favorite', 'Star'],
  github: ['View on GitHub'],
  'copy-link': ['Copy address', 'Share'],
  'copy-results': ['Copy results'],
}

const OPENS: ReadonlySet<string> = new Set(['open', 'tab'])
const OF_A_LISTED_RUN: ReadonlySet<string> = new Set(['follow', 'unfollow', 'cancel', 'rerun-failed'])

const calledRun = (run: Held['run'], id: number): string =>
  run ? (runWorkflowLine(run) ?? runName(run)) : runIdLabel(id)

const calledBy = (thing: Thing, { run, job, test }: Held, org: string): string => {
  const repo = shortRepo(repoOfThing(thing), org)
  switch (thing.kind) {
    case 'run':
      return line(calledRun(run, thing.run.id), repo)
    case 'job':
    case 'step':
    case 'line':
      return line(job?.name ?? 'This job', calledRun(run, thing.run.id))
    case 'test':
      return test ? testName(test) : 'This test'
    case 'pr':
      return line(`#${thing.number}`, repo)
    case 'workflow':
      return line(thing.workflow.split('/').pop(), repo)
    case 'repo':
      return repo
    default:
      return navPageOf(parseRoute(thing.href))?.label ?? 'This page'
  }
}

const factsOf = (thing: Thing, held: Held, reach: Reach): Facts => {
  const { queries, known, here, isFavourite, quarantining } = reach
  const repo = repoOfThing(thing)
  const caps = actionsOff(queries) ?? known.caps.get(repo)
  return {
    ...held,
    here,
    screen: screenOf(queries, here, thing),
    text: false,
    gate: caps ? runGateOf(caps) : { mode: 'open' },
    favourite: isFavourite(repo),
    quarantining,
  }
}

const openApart = (to: string): void => {
  window.open(isPage(to) ? addressOf(to) : to, '_blank', 'noopener')
}

const actEntries = (
  thing: Thing,
  held: Held,
  groups: readonly Group[],
  { org, act }: Reach,
  { near, behind }: Pick<Entry, 'near' | 'behind'>,
): Entry[] => {
  const called = calledBy(thing, held, org)
  return groups.flatMap(({ entries, note }) =>
    entries.map(({ id, label, icon, act: what, disabled = false }) => {
      const done = doneOf(what)
      return entryOf(
        {
          id: `act:${id}:${thing.href}`,
          label,
          detail: line(called, disabled ? note : null),
          icon,
          kind: 'Action',
          names: own(ALSO, id),
          about: line(called, held.run ? runName(held.run) : null, held.run?.branch),
          behind,
          ...(disabled ? { disabled } : {}),
          ...(done === null ? {} : { done }),
          ...(what.kind === 'go' ? { to: what.to } : {}),
          ...(what.kind === 'out' ? { onSelect: () => openApart(what.to) } : {}),
          ...(what.kind === 'go' || what.kind === 'out'
            ? {}
            : { work: () => act({ act: what, thing, held }) }),
        },
        near,
      )
    }),
  )
}

const only = (groups: readonly Group[], keep: (id: string) => boolean): Group[] =>
  groups.map(({ entries, note }) => ({ entries: entries.filter((e) => keep(e.id)), note }))

/** What the address on screen shows, from the inside out: a job before its run, a run before the only repository of the page. */
export const thingsAt = ({ here, only: repo }: Pick<Reach, 'here' | 'only'>): Thing[] => {
  const route = parseRoute(here)
  const inner = thingAt(here)
  const run = route.name === 'run' && inner?.kind !== 'run' ? thingAt(runHref(route)) : null
  const whole = repo && inner?.kind !== 'repo' ? thingAt(href({ name: 'repo', repo, tab: 'overview' })) : null
  return [inner, run, whole].filter((thing) => thing !== null)
}

/** Everything the right button does with what is on screen, the innermost thing first. */
export const screenActs = (reach: Reach): Entry[] =>
  thingsAt(reach).flatMap((named, depth) => {
    const held = heldFor(reach.queries, named)
    const thing = ofAttempt(named, held.view?.run.attempt)
    const groups = only(menuOf(thing, factsOf(thing, held, reach)), (id) => !OPENS.has(id))
    return actEntries(thing, held, groups, reach, { near: HERE - depth, behind: 0 })
  })

const mayAct = (run: KnownRun): boolean =>
  run.status !== 'completed' || (run.conclusion !== 'success' && run.conclusion !== 'skipped')

/** What can be done with the newest runs that go on or have failed, wherever they are; it stands behind a thing that fits as well. */
export const runActs = (reach: Reach): Entry[] => {
  const shown = new Set(thingsAt(reach).flatMap((t) => (t.kind === 'run' ? [t.run.id] : [])))
  return reach.known.runs
    .filter((run) => mayAct(run) && !shown.has(run.id))
    .slice(0, MOST_RUNS)
    .flatMap((run) => {
      const thing = thingAt(runHref(run))
      if (!thing) return []
      const held: Held = { run, origin: run, follow: followOf(reach.known, run) }
      const groups = only(menuOf(thing, factsOf(thing, held, reach)), (id) => OF_A_LISTED_RUN.has(id))
      return actEntries(thing, held, groups, reach, { near: 0, behind: 1 })
    })
}

/** Gives a panel of the page on screen the whole of it, or puts the one that has it back. */
export const panelActs = (panels: readonly SizedPanel[]): Entry[] =>
  panels.map(({ id, title, large }) =>
    entryOf(
      {
        id: `act:size:${id}`,
        label: `${large ? 'Restore' : 'Maximise'} ${title}`,
        icon: large ? 'fit' : 'expand',
        kind: 'Action',
        names: large ? ['Smaller'] : ['Maximize', 'Enlarge', 'Full screen'],
        onSelect: () => (large ? closeLarge() : openLarge(id)),
      },
      HERE,
    ),
  )

/** What the app itself can do; an action that this person or this screen has no use for is absent. */
export type AppDoings = {
  ask: (() => void) | null
  sidebar: (() => void) | null
  theme: { dark: boolean; toggle: () => void }
  org: { open: string; all: readonly string[]; change: (org: string) => void }
  refresh: () => void
  help: () => void
  range: (range: Range) => void
}

/** The actions that belong to no thing. */
export const appActs = ({ ask, sidebar, theme, org, refresh, help, range }: AppDoings): Entry[] => [
  ...(ask
    ? [entryOf({ id: 'app:ask', label: 'Ask Mitoshi', icon: 'spark', kind: 'Action', onSelect: ask })]
    : []),
  entryOf({
    id: 'app:refresh',
    label: 'Refresh now',
    icon: 'refresh',
    kind: 'Action',
    names: ['Reload'],
    onSelect: refresh,
  }),
  entryOf({
    id: 'app:theme',
    label: theme.dark ? 'Use the light theme' : 'Use the dark theme',
    icon: theme.dark ? 'sun' : 'moon',
    kind: 'Action',
    names: theme.dark
      ? ['Switch theme', 'Light mode', 'Leave the dark theme']
      : ['Switch theme', 'Dark mode', 'Leave the light theme'],
    onSelect: theme.toggle,
  }),
  ...(sidebar
    ? [
        entryOf({
          id: 'app:sidebar',
          label: 'Fold or unfold the menu',
          icon: 'sidebar',
          kind: 'Action',
          names: ['Collapse or expand the sidebar'],
          onSelect: sidebar,
        }),
      ]
    : []),
  entryOf({
    id: 'app:help',
    label: 'Keyboard shortcuts',
    icon: 'keyboard',
    kind: 'Action',
    names: ['Hotkeys'],
    onSelect: help,
  }),
  ...org.all
    .filter((name) => !sameOrg(name, org.open))
    .map((name) =>
      entryOf({
        id: `app:org:${name}`,
        label: `Switch to ${orgLabel(name)}`,
        detail: 'Organization',
        names: ['Organization'],
        icon: 'org',
        kind: 'Action',
        onSelect: () => org.change(name),
      }),
    ),
  ...ranges.map((preset) =>
    entryOf({
      id: `app:range:${preset}`,
      label: rangeLabel[preset],
      detail: 'Time range',
      names: ['Time range'],
      icon: 'clock',
      kind: 'Action',
      onSelect: () => range(preset),
    }),
  ),
]
