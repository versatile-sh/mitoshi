import { useRef, useState } from 'react'
import { useMedia } from '../../lib/media'
import { Button, useIsHeld } from '../../ui'
import { PopoverAt } from '../../ui/PopoverAt'
import type { PanelSpec } from '../overview/types'
import { useHomeBoards, type Done, type HomeBoards } from './home'
import { Refused } from './Refused'
import { isChanged } from './session'
import type { Refusal } from './shared'
import { setWhole } from './whole'
import './board.css'

const PHONE = '(max-width: 40rem)'
const MAIN = 'board-main-act'

type CancelProps = { asksFirst: boolean; isShort: boolean; onCancel: () => void }

const Cancel = ({ asksFirst, isShort, onCancel }: CancelProps) => {
  const [isAsked, setAsked] = useState(false)
  const asks = isAsked && asksFirst
  return (
    <Button
      className={asks ? 'board-cancel board-drop' : 'board-cancel'}
      {...(isShort && !asks ? { icon: 'x' } : {})}
      onClick={() => {
        if (asksFirst && !asks) setAsked(true)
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

const actOf = ({ draft, isShared, mayEdit }: HomeBoards): string => {
  if (draft) return isShared ? 'Save for all' : 'Save'
  return mayEdit === false ? 'Edit a copy' : 'Edit'
}

/** What starts to edit the dashboard that is open. While it is edited the same button saves it, with the one that drops the changes beside it, which asks once more when there are any. When it cannot be saved, a note below says why and what can be done. */
export const BoardActions = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const home = useHomeBoards(panels)
  const { draft, presence, mayEdit, giveUp } = home
  const isHeld = useIsHeld()
  const isShort = useMedia(PHONE)
  const host = useRef<HTMLSpanElement>(null)
  const [isSaving, setSaving] = useState(false)
  const [refusal, setRefusal] = useState<Refusal | null>(null)
  const save = async (inPlaceOfTheirs?: boolean): Done => {
    if (isSaving) return null
    setSaving(true)
    const refused = await home.save(inPlaceOfTheirs)
    setSaving(false)
    setRefusal(refused)
    return refused
  }
  const edit = (): void => {
    setWhole(null)
    setRefusal(home.edit(hasTwoRows(host.current)))
  }
  const cancel = (): void => {
    host.current?.querySelector<HTMLElement>(':scope > :last-child')?.focus()
    giveUp()
  }
  const icon = draft ? 'check' : mayEdit === false ? 'copy' : 'pencil'
  const isOff = draft ? draft.root === null : presence !== 'there' || mayEdit === null || isHeld
  return (
    <span ref={host} className="toolbar">
      {draft ? <Cancel asksFirst={isChanged(draft)} isShort={isShort} onCancel={cancel} /> : null}
      <Button
        key="edit"
        id={MAIN}
        variant={draft ? 'primary' : 'secondary'}
        {...(draft && !isShort ? {} : { icon })}
        aria-disabled={isOff || isSaving || undefined}
        onClick={() => {
          if (isOff) return
          if (draft) void save()
          else edit()
        }}
      >
        {actOf(home)}
      </Button>
      <PopoverAt
        open={refusal !== null}
        at={MAIN}
        label={draft ? 'Not saved' : 'Not copied'}
        onClose={() => setRefusal(null)}
      >
        {(close) => (refusal ? <Refused home={home} refusal={refusal} save={save} close={close} /> : null)}
      </PopoverAt>
    </span>
  )
}
