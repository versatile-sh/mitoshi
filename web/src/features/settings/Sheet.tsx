import { createContext, useContext, useId, type ReactNode } from 'react'
import type { SettingsTab } from '../../app/route'
import { Cell, Icon } from '../../ui'
import { Finder } from './Finder'
import { settingId, useShownSetting } from './settingAnchor'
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

export type SheetProps = {
  tab: SettingsTab
  /** Why nothing here can be changed. */
  locked?: string
  /** The bar under the panel that saves or says what is saved; a locked section has none. */
  foot?: ReactNode
  onSave?: () => void
  children: ReactNode
}

/** One section of Settings: what it is for and the search on top, its groups in the one part that scrolls, and the foot that saves. */
export const Sheet = ({ tab, locked = '', foot, onSave, children }: SheetProps) => {
  const { label, lead } = settingsTabInfo(tab)
  const inside = (
    <Locked.Provider value={locked}>
      <Cell size="fill" title={label} meta={<Lead text={lead} locked={locked} />} actions={<Finder />}>
        {children}
      </Cell>
      {locked ? null : foot}
    </Locked.Provider>
  )
  return onSave ? (
    <form
      className="st-sheet"
      noValidate
      onSubmit={(e) => {
        e.preventDefault()
        onSave()
      }}
    >
      {inside}
    </form>
  ) : (
    <div className="st-sheet">{inside}</div>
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
