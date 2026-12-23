import { useEffect, useMemo, useState } from 'react'
import { skipToken } from '@reduxjs/toolkit/query'
import { useRunQuery } from '../../api/api'
import { addressOf, place } from '../../app/address'
import { useAppDispatch, useAppSelector, useAppStore } from '../../app/hooks'
import { go } from '../../app/navigate'
import { isPage } from '../../app/route'
import type { RootState } from '../../app/store'
import { selectFavourite, toggleFavourite } from '../../app/workspaceSlice'
import { copyText } from '../../lib/clipboard'
import { ContextMenu, type ContextMenuGroup, type ContextMenuPlace } from '../../ui'
import { closeNow } from '../../ui/tooltipStore'
import { useGithubActionsQuery } from '../actions/api'
import { failureMessage, runGateOf, type Gate } from '../actions/derive'
import type { Capabilities } from '../actions/types'
import { useQuarantining } from '../flaky/Quarantining'
import { useFollowMutation, useUnfollowMutation } from '../follow/api'
import type { RunRoute } from '../run/tabs'
import { githubOf, repoOfThing } from './addresses'
import { copyOf, testOf } from './copies'
import { followFrom } from './followFrom'
import { actionsOff, heldFor, screenOf, type Held, type TestFacts } from './held'
import { menuOf, type Act, type Facts, type Group } from './items'
import { nameOf } from './nameOf'
import { listenForLeaving, listenForMenus } from './press'
import { QuestionDialog, type Question } from './Questions'
import { readsOf } from './reads'
import { ofAttempt, type Found, type Thing } from './target'
import './context.css'

const OPEN = 'data-context-open'
const TEXT = 'data-context-text'

type Asked = Extract<Act, { kind: 'ask' }>['what']

type Opened = {
  thing: Thing
  mark: Element
  place: ContextMenuPlace
  line: string
  here: string
  screen: RunRoute | null
  held: Held
  off: Capabilities | undefined
}

const lineIn = (el: Element, thing: Thing): string =>
  el.getAttribute(TEXT) ??
  (thing.kind === 'line' ? (el.querySelector('.log-text') ?? el).textContent : null) ??
  ''

/** The parts a row is drawn in: beside each other they carry the same `data-row`. */
const partsOf = (mark: Element): Element[] => {
  const row = mark.getAttribute('data-row')
  return row === null ? [mark] : [...document.querySelectorAll(`[data-row="${CSS.escape(row)}"]`)]
}

const openedAt = (
  { api: { queries } }: RootState,
  { thing: named, at, mark }: Found<Element>,
  spot: ContextMenuPlace,
): Opened => {
  const held = heldFor(queries, named)
  const thing = ofAttempt(named, held.view?.run.attempt)
  const here = place()
  return {
    thing,
    mark,
    place: spot,
    line: lineIn(at, thing),
    here,
    screen: screenOf(queries, here, thing),
    held,
    off: actionsOff(queries),
  }
}

const copy = async (text: string | Promise<string>): Promise<void> => {
  let refusal: unknown
  const kept =
    typeof text === 'string'
      ? text
      : text.catch((error: unknown) => {
          refusal = error
          throw error
        })
  if (await copyText(kept)) return
  throw refusal instanceof Error ? refusal : new Error('The browser did not allow the copy')
}

const sent = async (answer: Promise<unknown>): Promise<void> => {
  try {
    await answer
  } catch (error) {
    throw new Error(failureMessage(error), { cause: error })
  }
}

const gateOf = (caps: Capabilities | undefined, failed: boolean): Gate | null => {
  if (caps) return runGateOf(caps)
  return failed ? { mode: 'locked', reason: 'This server did not say what you may do here.' } : null
}

const shownAs = ({ entries, note }: Group): ContextMenuGroup => ({
  items: entries.map(({ act, ...item }) => ({
    ...item,
    ...(act.kind === 'out' ? { to: isPage(act.to) ? addressOf(act.to) : act.to } : {}),
    ...(act.kind === 'copy' ? { done: 'Copied' } : {}),
    ...(act.kind === 'follow' && act.on ? { done: 'Following' } : {}),
  })),
  ...(note === null ? {} : { note }),
})

const NOWHERE: Thing = { kind: 'page', href: '/' }

const useFacts = (opened: Opened | null, open: boolean): Facts => {
  const { thing = NOWHERE, held = {}, line = '', here = '', screen = null, off } = opened ?? {}
  const repo = repoOfThing(thing)
  const isRun = open && thing.kind === 'run'
  const late = useRunQuery(isRun && !held.run ? thing.run : skipToken).currentData
  const origin = held.origin ?? late?.run
  const asks = isRun && !off && githubOf(thing, origin) !== null
  const { currentData, isError } = useGithubActionsQuery(asks ? { repo, methods: false } : skipToken)
  const favourite = useAppSelector((s) => selectFavourite(s, repo))
  const quarantining = useQuarantining()
  return {
    ...held,
    origin,
    view: held.view ?? late,
    run: held.run ?? late?.run,
    here,
    screen,
    text: line !== '',
    gate: gateOf(off ?? currentData, isError),
    favourite,
    quarantining,
  }
}

const questionOf = (repo: string, test: TestFacts): Question => {
  const { quarantine: held } = test
  return held && !held.expired ? { about: 'lift', repo, held } : { about: 'quarantine', repo, test }
}

/** The menus of the right button for the whole app: finds the thing under a press, shows its menu and does what is chosen. */
export const ContextHost = () => {
  const store = useAppStore()
  const dispatch = useAppDispatch()
  const [opened, setOpened] = useState<Opened | null>(null)
  const [open, setOpen] = useState(false)
  const [asked, setAsked] = useState<{ turn: number; question: Question } | null>(null)
  const [follow] = useFollowMutation()
  const [unfollow] = useUnfollowMutation()
  const reads = useMemo(() => readsOf(dispatch), [dispatch])
  const facts = useFacts(opened, open)
  const groups = opened ? menuOf(opened.thing, facts) : []

  useEffect(
    function answerTheRightButton() {
      return listenForMenus({
        open: (found, spot) => {
          closeNow()
          setOpened(openedAt(store.getState(), found, spot))
          setOpen(true)
        },
        leave: () => setOpen(false),
      })
    },
    [store],
  )
  useEffect(
    function leaveWithThePage() {
      return open ? listenForLeaving(() => setOpen(false)) : undefined
    },
    [open],
  )
  useEffect(
    function markTheThing() {
      if (!open || !opened) return undefined
      const marks = partsOf(opened.mark)
      for (const part of marks) part.setAttribute(OPEN, '')
      return () => marks.forEach((part) => part.removeAttribute(OPEN))
    },
    [open, opened],
  )

  const ask = (question: Question): void => setAsked((last) => ({ turn: (last?.turn ?? 0) + 1, question }))

  const askAbout = async (what: Asked, thing: Thing): Promise<void> => {
    if (thing.kind === 'test') ask(questionOf(thing.repo, await testOf({ thing, held: facts }, reads)))
    else if (facts.run && what !== 'quarantine' && what !== 'lift')
      ask({ about: 'run', ask: what, run: facts.run, view: facts.view })
  }

  const onAct = (id: string): Promise<void> | undefined => {
    const act = groups.flatMap((g) => g.entries).find((e) => e.id === id)?.act
    if (!opened || !act) return undefined
    const { thing, line } = opened
    if (act.kind === 'copy') return copy(copyOf(act.what, { thing, held: facts, line }, reads))
    if (act.kind === 'ask') return askAbout(act.what, thing)
    if (act.kind === 'follow' && facts.run) {
      const { run, view } = facts
      const answer = act.on ? follow(followFrom(run, view)) : unfollow({ repo: run.repo, id: run.id })
      return sent(answer.unwrap())
    }
    if (act.kind === 'go') go(act.to)
    else if (act.kind === 'favourite') dispatch(toggleFavourite(repoOfThing(thing)))
    return undefined
  }

  return (
    <>
      <ContextMenu
        warm
        open={open}
        place={opened?.place ?? null}
        label={opened ? `Actions of ${nameOf(opened.thing, facts)}` : 'Actions'}
        groups={groups.map(shownAs)}
        onAct={onAct}
        onClose={() => setOpen(false)}
      />
      {asked ? <QuestionDialog key={asked.turn} question={asked.question} /> : null}
    </>
  )
}
