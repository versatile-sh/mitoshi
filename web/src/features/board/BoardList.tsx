import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { setBoards } from '../../app/workspaceSlice'
import { Button, Icon, Menu, MenuItem, SearchField, type IconName } from '../../ui'
import type { PanelSpec } from '../overview/types'
import { ByHand, NameForm, Question, type Asked } from './BoardForms'
import { MAX_BOARDS } from './boards'
import { useCopying, type Copied } from './copying'
import { useHomeBoards, type HomeBoards, type Listed } from './home'
import { boardPlace, linkedOf, STANDARD } from './open'

const MANY = 10

const factOf = ({ id, isUnsaved }: Listed): string | null => {
  if (isUnsaved) return 'not saved'
  if (id === STANDARD) return 'default'
  return linkedOf(id) ? 'from a link' : null
}

const Facts = ({ board, isOpen }: { board: Listed; isOpen: boolean }) => {
  const fact = factOf(board)
  return (
    <>
      {fact ? <span className="board-fact">{fact}</span> : null}
      {isOpen ? <Icon name="check" /> : null}
    </>
  )
}

type EntriesProps = { all: readonly Listed[]; open: string; close: () => void }

const Entries = ({ all, open, close }: EntriesProps) =>
  all.map((b) => (
    <MenuItem
      key={b.id}
      to={boardPlace(b.id)}
      active={b.id === open}
      trailing={<Facts board={b} isOpen={b.id === open} />}
      onSelect={close}
    >
      {b.name}
    </MenuItem>
  ))

const Group = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="board-group" role="group" aria-label={name}>
    <p className="board-group-name" aria-hidden="true">
      {name}
    </p>
    {children}
  </div>
)

const holding = (all: readonly Listed[], typed: string): Listed[] =>
  all.filter((b) => b.name.toLowerCase().includes(typed.trim().toLowerCase()))

const Lists = ({ home, typed, close }: { home: HomeBoards; typed: string; close: () => void }) => {
  const linked = home.linked ? [home.linked] : []
  const [first, mine] = [[...linked, ...home.mine.slice(0, 1)], home.mine.slice(1)].map((all) =>
    holding(all, typed),
  )
  const shared = holding(home.shared, typed)
  const entries = (all: readonly Listed[] = []) => <Entries all={all} open={home.id} close={close} />
  if (home.shared.length === 0) return entries(holding([...linked, ...home.mine], typed))
  return (
    <>
      {entries(first)}
      {mine && mine.length > 0 ? <Group name="Mine">{entries(mine)}</Group> : null}
      {shared.length > 0 ? <Group name="Shared with everybody">{entries(shared)}</Group> : null}
      {typed && !first?.length && !mine?.length && shared.length === 0 ? (
        <p className="board-group-name">No dashboard has this name.</p>
      ) : null}
    </>
  )
}

type Does = Asked | Copied

type Act = { does: Does; icon: IconName; text: string; isOff?: boolean }

const actsOf = (home: HomeBoards): Act[] => {
  const { id, presence, isShared, isFull, linked, mayShare, mayEdit, shown } = home
  const acts: Act[] = [{ does: 'new', icon: 'plus', text: 'New dashboard', isOff: isFull }]
  if (presence !== 'there') return acts
  const isMine = !isShared && linked === null
  const isOwned = id !== STANDARD && mayEdit === true
  const isEmpty = shown === null
  acts.push({ does: 'copy', icon: 'copy', text: isMine ? 'Duplicate' : 'Copy to mine', isOff: isFull })
  if (isOwned) acts.push({ does: 'rename', icon: 'pencil', text: 'Rename' })
  if (mayShare)
    acts.push(
      isShared
        ? { does: 'unshare', icon: 'user', text: 'Stop sharing', isOff: isFull }
        : { does: 'share', icon: 'org', text: 'Share with everybody', isOff: isEmpty },
    )
  acts.push(
    { does: 'link', icon: 'link', text: 'Copy link', isOff: isEmpty && !isShared },
    { does: 'configuration', icon: 'code', text: 'Copy as configuration', isOff: isEmpty },
  )
  if (isOwned) acts.push({ does: 'delete', icon: 'x', text: 'Delete' })
  return acts
}

type ListProps = {
  home: HomeBoards
  isBack: boolean
  copied: Copied | null
  onAct: (does: Does) => void
  close: () => void
}

const List = ({ home, isBack, copied, onAct, close }: ListProps) => {
  const host = useRef<HTMLDivElement>(null)
  const [typed, setTyped] = useState('')
  const acts = actsOf(home)
  useEffect(
    function goOnWhereItWasLeft() {
      if (isBack) host.current?.querySelector<HTMLElement>('[aria-current]')?.focus()
    },
    [isBack],
  )
  return (
    <div
      ref={host}
      style={{ ['--board-acts' as string]: acts.length }}
      onKeyDown={(e) => {
        if (e.key !== 'ArrowDown' || !(e.target instanceof HTMLInputElement)) return
        e.preventDefault()
        host.current?.querySelector<HTMLElement>('[role="menuitem"]')?.focus()
      }}
    >
      {home.mine.length + home.shared.length > MANY ? (
        <div className="board-find">
          <SearchField label="Search the dashboards" placeholder="Search" value={typed} onChange={setTyped} />
        </div>
      ) : null}
      <Menu label="Dashboards">
        <div className="board-lists">
          <Lists home={home} typed={typed} close={close} />
        </div>
        <hr className="board-list-line" />
        {acts.map(({ does, icon, text, isOff = false }) => (
          <MenuItem
            key={does}
            icon={does === copied ? 'check' : icon}
            disabled={isOff}
            onSelect={() => onAct(does)}
          >
            {does === copied ? 'Copied' : text}
          </MenuItem>
        ))}
      </Menu>
    </div>
  )
}

const Again = ({ text, onAgain }: { text: string; onAgain: () => void }) => (
  <>
    <p className="board-form-note" role="status">
      {text}
    </p>
    <div className="board-form-end">
      <Button onClick={onAgain}>Try again</Button>
    </div>
  </>
)

const Notes = ({ isFull, isLost, retry }: Pick<HomeBoards, 'isFull' | 'isLost' | 'retry'>) => {
  const dispatch = useAppDispatch()
  const { remote, sync, prefs } = useAppSelector((s) => s.workspace)
  const isStuck = remote && sync === 'error'
  if (!isStuck && !isFull && !isLost) return null
  return (
    <div className="board-form board-notes">
      {isFull ? <p className="board-form-note">{MAX_BOARDS} dashboards is as many as there can be.</p> : null}
      {isStuck ? (
        <Again
          text="The server did not take your last change. This browser has it."
          onAgain={() => dispatch(setBoards(prefs.boards ?? { list: [] }))}
        />
      ) : null}
      {isLost ? <Again text="The shared dashboards could not be read." onAgain={retry} /> : null}
    </div>
  )
}

/** The dashboards behind their tab, those of the reader and those that everybody on the server sees: opens one, starts a new one, and copies, renames, shares or deletes the one that is open, or copies a link to it or its configuration. */
export const BoardList = ({ panels, close }: { panels: readonly PanelSpec[]; close: () => void }) => {
  const home = useHomeBoards(panels)
  const { copied, refused, copy, forgetRefused } = useCopying()
  const [asked, setAsked] = useState<Asked | null>(null)
  const [isBack, setBack] = useState(false)
  const back = (): void => {
    setBack(true)
    setAsked(null)
    forgetRefused()
  }
  if (refused) return <ByHand {...refused} onBack={back} />
  if (asked === 'delete' || asked === 'unshare')
    return <Question home={home} what={asked} onBack={back} close={close} />
  if (asked) return <NameForm key={asked} home={home} what={asked} onBack={back} close={close} />
  return (
    <>
      <List
        home={home}
        isBack={isBack}
        copied={copied}
        onAct={(does) => {
          if (does === 'link' || does === 'configuration') void copy(does, home)
          else setAsked(does)
        }}
        close={close}
      />
      <Notes isFull={home.isFull} isLost={home.isLost} retry={home.retry} />
      <p className="visually-hidden" role="status">
        {copied ? 'Copied' : ''}
      </p>
    </>
  )
}
