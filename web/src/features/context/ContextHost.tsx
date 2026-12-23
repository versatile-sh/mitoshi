import { useEffect, useState } from 'react'
import { skipToken } from '@reduxjs/toolkit/query'
import { useRunQuery } from '../../api/api'
import { addressOf, place } from '../../app/address'
import { useAppSelector, useAppStore } from '../../app/hooks'
import { isPage } from '../../app/route'
import type { RootState } from '../../app/store'
import { selectFavourite } from '../../app/workspaceSlice'
import { useExternalStore } from '../../lib/externalStore'
import { ContextMenu, type ContextMenuGroup, type ContextMenuPlace } from '../../ui'
import { closeNow } from '../../ui/tooltipStore'
import { useGithubActionsQuery } from '../actions/api'
import { runGateOf, type Gate } from '../actions/derive'
import type { Capabilities } from '../actions/types'
import { useQuarantining } from '../flaky/Quarantining'
import type { RunRoute } from '../run/tabs'
import { githubOf, repoOfThing } from './addresses'
import { asked } from './asked'
import { actionsOff, heldFor, screenOf, type Held } from './held'
import { doneOf, menuOf, type Facts, type Group } from './items'
import { nameOf } from './nameOf'
import { listenForLeaving, listenForMenus } from './press'
import { QuestionDialog } from './Questions'
import { ofAttempt, type Found, type Thing } from './target'
import { useActs } from './useActs'
import './context.css'

const OPEN = 'data-context-open'
const TEXT = 'data-context-text'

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

const gateOf = (caps: Capabilities | undefined, failed: boolean): Gate | null => {
  if (caps) return runGateOf(caps)
  return failed ? { mode: 'locked', reason: 'This server did not say what you may do here.' } : null
}

const shownAs = ({ entries, note }: Group): ContextMenuGroup => ({
  items: entries.map(({ act, ...item }) => {
    const done = doneOf(act)
    return {
      ...item,
      ...(act.kind === 'out' ? { to: isPage(act.to) ? addressOf(act.to) : act.to } : {}),
      ...(done === null ? {} : { done }),
    }
  }),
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

/** The menus of the right button for the whole app: finds the thing under a press, shows its menu and does what is chosen. */
export const ContextHost = () => {
  const store = useAppStore()
  const [opened, setOpened] = useState<Opened | null>(null)
  const [open, setOpen] = useState(false)
  const question = useExternalStore(asked)
  const act = useActs()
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

  const onAct = (id: string): Promise<void> | undefined => {
    const chosen = groups.flatMap((g) => g.entries).find((e) => e.id === id)?.act
    return opened && chosen
      ? act({ act: chosen, thing: opened.thing, held: facts, line: opened.line })
      : undefined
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
      {question ? <QuestionDialog key={question.turn} question={question.question} /> : null}
    </>
  )
}
