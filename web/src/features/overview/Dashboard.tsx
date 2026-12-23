import { useEffect, useLayoutEffect } from 'react'
import { Button, Empty, isModalOpen } from '../../ui'
import { Board } from '../board/Board'
import { EDIT_HELP } from '../board/EditLayer'
import { useHomeBoard } from '../board/home'
import { noteExtensions } from '../board/known'
import { redraft, showGallery, undoDraft, useDraft } from '../board/session'
import { useExtensionParts } from '../extensions/parts'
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

const Nothing = () => (
  <section className="board-empty" aria-label="Dashboard">
    <Empty title="No panel yet">
      <p>Choose what you want to see here, from every page of Mitoshi.</p>
      <Button variant="primary" icon="plus" onClick={() => showGallery(true)}>
        Add a panel
      </Button>
    </Empty>
  </section>
)

/** The dashboard of Home: the one a person made, else the one an operator laid out under `dashboard.panels`, else the one Mitoshi comes with. */
export const Dashboard = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const { root, change } = useHomeBoard(panels)
  const draft = useDraft()
  const isEdited = draft !== null
  const shown = draft ? draft.root : root
  useUndoKey(isEdited)
  useAddedPanels()
  return (
    <>
      {shown ? (
        <Board root={shown} label="Dashboard" change={isEdited ? redraft : change} isEdited={isEdited} />
      ) : (
        <Nothing />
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
