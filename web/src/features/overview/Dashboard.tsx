import { useEffect, useLayoutEffect } from 'react'
import { place, replacePlace } from '../../app/address'
import { useConfig } from '../../app/config'
import { useAppSelector } from '../../app/hooks'
import { routeOf } from '../../app/route'
import { Button, Cell, Empty, ErrorState, isModalOpen, RouteLink, Skeleton } from '../../ui'
import { Board } from '../board/Board'
import { EDIT_HELP } from '../board/EditLayer'
import { useHomeBoards, type HomeBoards } from '../board/home'
import { noteExtensions } from '../board/known'
import { boardPlace, isBoardId, linkedOf, rememberOpen, sharedIdOf, STANDARD } from '../board/open'
import { redraft, replaceDraft, showBoard, showGallery, undoDraft } from '../board/session'
import { useExtensionParts } from '../extensions/parts'
import { usePreferencesQuery } from '../workspace/api'
import type { PanelSpec } from './types'

const isTyped = (at: EventTarget | null): boolean =>
  at instanceof HTMLElement && (at.isContentEditable || at.closest('input, textarea, select') !== null)

const useUndoKey = (on: boolean): void =>
  useEffect(
    function undoWithTheKeyboard() {
      if (!on) return undefined
      const onKey = (e: KeyboardEvent): void => {
        if (e.key !== 'z' || !(e.ctrlKey || e.metaKey) || e.shiftKey || isTyped(e.target) || isModalOpen())
          return
        e.preventDefault()
        undoDraft()
      }
      window.addEventListener('keydown', onKey)
      return () => window.removeEventListener('keydown', onKey)
    },
    [on],
  )

const useAddedPanels = (): void => {
  const { panels } = useExtensionParts()
  useLayoutEffect(
    function noteTheAddedPanels() {
      noteExtensions(panels)
    },
    [panels],
  )
}

const isUnnamed = (at: string): boolean => {
  const route = routeOf(at)
  return route.name === 'overview' && route.tab === 'dashboard' && route.board === undefined
}

const useOnScreen = ({ id, name, linked, presence, isSaved, isAsked }: HomeBoards): void => {
  const comesBack = presence === 'there' && linked === null
  useLayoutEffect(
    function sayWhichOneIsOnScreen() {
      showBoard(id)
      return () => showBoard(null)
    },
    [id],
  )
  useEffect(
    function makeItTheOneThatComesBack() {
      if (comesBack) rememberOpen({ id, ...(isSaved ? {} : { name }) })
    },
    [id, name, comesBack, isSaved],
  )
  useEffect(
    function nameItInTheAddress() {
      if (!isAsked && id !== STANDARD && isUnnamed(place())) replacePlace(boardPlace(id))
    },
    [id, isAsked],
  )
}

const goOnWithTheFirstPanel = (): void => {
  requestAnimationFrame(() =>
    document.querySelector<HTMLElement>('.board-grip')?.focus({ preventScroll: true }),
  )
}

const Nothing = ({ name, standard }: Pick<HomeBoards, 'name' | 'standard'>) => (
  <section className="board-empty" aria-label={`Dashboard ${name}`}>
    <Empty title={`${name} has no panel yet`}>
      <p>Add what you want to see here, from every page of Mitoshi, or start with the default panels.</p>
      <div className="board-begin">
        <Button variant="primary" icon="plus" onClick={() => showGallery(true)}>
          Add a panel
        </Button>
        <Button
          icon="grid"
          onClick={() => {
            replaceDraft(
              () => standard,
              () => 'Filled with the default panels',
            )
            goOnWithTheFirstPanel()
          }}
        >
          Start with the default
        </Button>
      </div>
    </Empty>
  </section>
)

const waiting = (
  <Cell title="Dashboard" body="list" size="fill">
    <Skeleton lines={6} />
  </Cell>
)

const Missing = ({ title, children }: { title: string; children: string }) => (
  <section className="board-empty" aria-label="Dashboard">
    <Empty title={title}>
      <p>{children}</p>
      <p>
        <RouteLink to={boardPlace(STANDARD)} className="goes">
          Open the default dashboard
        </RouteLink>
      </p>
    </Empty>
  </section>
)

const NotThere = ({ id }: { id: string }) => {
  const isOfAll = useConfig().shared_dashboards === true
  const of = sharedIdOf(id)
  const isAnswered = useAppSelector((s) => of !== null || !s.workspace.remote || s.workspace.isAnswered)
  const { isError } = usePreferencesQuery(undefined, {
    skip: isAnswered,
    selectFromResult: (r) => ({ isError: r.isError }),
  })
  if (!isAnswered && !isError) return waiting
  const said = of ?? id
  const isShared = isOfAll && of !== null
  const kind = isShared ? 'shared dashboard' : 'dashboard'
  return (
    <Missing title={isBoardId(said) ? `There is no ${kind} “${said}” here` : `There is no such ${kind} here`}>
      {isShared
        ? 'It was deleted, or somebody stopped sharing it.'
        : 'It was deleted, or it belongs to somebody else.'}
    </Missing>
  )
}

/** The dashboard of Home that is open: one that a person made or that everybody on the server sees, else the one an operator laid out under `dashboard.panels`, else the one Mitoshi comes with. */
export const Dashboard = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const home = useHomeBoards(panels)
  const { id, name, root, draft, change, presence, standard } = home
  const isEdited = draft !== null
  const shown = draft ? draft.root : root
  useOnScreen(home)
  useUndoKey(isEdited)
  useAddedPanels()
  if (presence === 'gone')
    return linkedOf(id) ? (
      <Missing title="This link brings no dashboard">
        Its layout is not whole, too long, or from a newer version of Mitoshi. Ask for the link once more.
      </Missing>
    ) : (
      <NotThere id={id} />
    )
  if (presence === 'waiting') return waiting
  if (presence === 'failed')
    return (
      <Cell title={name} size="fill">
        <ErrorState error={home.error} onRetry={home.retry} />
      </Cell>
    )
  return (
    <>
      {shown ? (
        <Board
          key={id}
          root={shown}
          label={id === STANDARD ? name : `Dashboard ${name}`}
          change={isEdited ? redraft : change}
          isEdited={isEdited}
        />
      ) : (
        <Nothing name={name} standard={standard} />
      )}
      {draft ? (
        <>
          <p id={EDIT_HELP} className="visually-hidden">
            Arrow keys move the panel, Shift and an arrow resize it, Delete removes it, Control and Z undoes.
          </p>
          <p className="visually-hidden" role="status">
            {draft.said}
          </p>
        </>
      ) : null}
    </>
  )
}
