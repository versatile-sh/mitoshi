import { useRef, useState } from 'react'
import { Button } from '../../ui'
import type { PanelSpec } from '../overview/types'
import { useHomeBoard } from './home'
import { startEditing, stopEditing, useDraft } from './session'
import { setWhole } from './whole'
import './board.css'

const Cancel = ({ changes, onCancel }: { changes: number; onCancel: () => void }) => {
  const [isAsked, setAsked] = useState(false)
  const asks = isAsked && changes > 0
  return (
    <Button
      className={asks ? 'board-cancel board-drop' : 'board-cancel'}
      {...(asks ? {} : { icon: 'x' })}
      onClick={() => {
        if (changes > 0 && !asks) setAsked(true)
        else onCancel()
      }}
      onBlur={() => setAsked(false)}
    >
      {asks ? 'Discard?' : 'Cancel'}
    </Button>
  )
}

const hasTwoRows = (from: Element | null): boolean => {
  const head = from?.closest('.page-head')
  const views = head?.querySelector('.page-views')?.getBoundingClientRect()
  const tools = head?.querySelector('.page-tools')?.getBoundingClientRect()
  return views !== undefined && tools !== undefined && tools.bottom <= views.top + 1
}

/** What starts to edit the dashboard. While it is edited the same button saves it, with the one that drops the changes beside it, which asks once more when there are any. */
export const BoardActions = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const { root, save } = useHomeBoard(panels)
  const draft = useDraft()
  const host = useRef<HTMLSpanElement>(null)
  const next = draft?.root
  const cancel = (): void => {
    host.current?.querySelector<HTMLElement>(':scope > :last-child')?.focus()
    stopEditing()
  }
  return (
    <span ref={host} className="toolbar">
      {draft ? <Cancel changes={draft.past.length} onCancel={cancel} /> : null}
      <Button
        key="edit"
        variant={draft ? 'primary' : 'secondary'}
        icon={draft ? 'check' : 'pencil'}
        disabled={draft !== null && !next}
        onClick={() => {
          if (!draft) {
            setWhole(null)
            startEditing(root, hasTwoRows(host.current))
          } else if (next) {
            save(next)
            stopEditing()
          }
        }}
      >
        {draft ? 'Save' : 'Edit'}
      </Button>
    </span>
  )
}
