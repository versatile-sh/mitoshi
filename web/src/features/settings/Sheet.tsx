import { createContext, useContext, useEffect, useId, useState, type ReactNode } from 'react'
import type { SettingsTab } from '../../app/route'
import { useMedia } from '../../lib/media'
import { Cell, Icon } from '../../ui'
import { STACKED } from '../run/Detail'
import { Finder } from './Finder'
import { settingControl, settingId, settingRow, useShownSetting } from './settingAnchor'
import { settingsTabInfo } from './tabs'
import './sheet.css'

const Locked = createContext('')

/** Why nothing in the open section can be changed; empty when it can. */
export const useLocked = (): string => useContext(Locked)

const Lead = ({ text, locked }: { text: string; locked: string }) => (
  <span className="st-lead">
    <span>{text}</span>
    {locked ? (
      <span className="st-lock">
        <Icon name="info" size={14} />
        {locked}
      </span>
    ) : null}
  </span>
)

export type SheetFormProps = {
  className?: string
  /** Why nothing in it can be changed; the rows are greyed out and say it. */
  locked?: string
  /** The row whose control takes the focus, for a form that a person asked for. */
  first?: string | undefined
  onSave?: (() => void) | undefined
  children: ReactNode
}

/** What holds the rows of a form and the foot that saves them: a section of Settings, a panel beside a list, or a sheet over it. The rows answer to the room they have there. */
export const SheetForm = ({ className = '', locked = '', first, onSave, children }: SheetFormProps) => {
  const name = `st-sheet ${className}`.trim()
  const [start] = useState(first)
  useEffect(
    function focusFirstRow() {
      if (start) settingControl(settingRow(start))?.focus({ preventScroll: true })
    },
    [start],
  )
  return (
    <Locked.Provider value={locked}>
      {onSave ? (
        <form
          className={name}
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            onSave()
          }}
        >
          {children}
        </form>
      ) : (
        <div className={name}>{children}</div>
      )}
    </Locked.Provider>
  )
}

export type SheetProps = {
  tab: SettingsTab
  /** Why nothing here can be changed. */
  locked?: string
  /** The bar under the panel that saves or says what is saved; a locked section has none. */
  foot?: ReactNode
  onSave?: () => void
  children: ReactNode
}

/** One section of Settings: what it is for and the search on top, its groups in the one part that scrolls, and the foot that saves. On a small screen the search stands beside the switch between the sections. */
export const Sheet = ({ tab, locked = '', foot, onSave, children }: SheetProps) => {
  const { label, lead } = settingsTabInfo(tab)
  const stacked = useMedia(STACKED)
  return (
    <SheetForm className="is-section" locked={locked} onSave={onSave}>
      <Cell
        size="fill"
        title={label}
        meta={<Lead text={lead} locked={locked} />}
        actions={stacked ? undefined : <Finder />}
        foot={locked ? null : foot}
      >
        {children}
      </Cell>
    </SheetForm>
  )
}

export type GroupProps = {
  /** The name of the whole group in an address and in the search, when it is one list. */
  id?: string
  title: string
  note?: ReactNode
  /** A search over the rows, which stays in view while they scroll. */
  tools?: ReactNode
  children: ReactNode
}

/** Settings that belong together: the name of the group in the first column, its rows beside it. */
export const Group = ({ id, title, note, tools, children }: GroupProps) => {
  const heading = useId()
  const box = useShownSetting(id ?? '')
  return (
    <section
      ref={box}
      className={tools ? 'st-group has-tools' : 'st-group'}
      aria-labelledby={heading}
      {...(id ? { id: settingId(id) } : {})}
    >
      <div className="st-group-head">
        <h3 className="st-group-title" id={heading}>
          {title}
        </h3>
        {note ? <p className="st-group-note">{note}</p> : null}
        {tools ? <div className="st-group-tools">{tools}</div> : null}
      </div>
      <div className="st-rows">{children}</div>
    </section>
  )
}
