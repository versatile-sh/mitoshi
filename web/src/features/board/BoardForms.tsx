import { useState, type FormEvent } from 'react'
import { panesOf, withoutHidden, type Node } from '../../lib/board'
import { plural } from '../../lib/format'
import { Button, Field, Textarea, TextField } from '../../ui'
import { FIRST_NAME, freeName, nameProblem } from './boards'
import type { Copied } from './copying'
import type { Done, HomeBoards, Listed } from './home'
import { cleanName, linkedOf, MAX_NAME, STANDARD } from './open'
import type { Refusal } from './shared'

type Named = 'new' | 'copy' | 'rename' | 'share'

/** What the list can be asked for: the first four ask for a name, the others are asked once more. */
export type Asked = Named | 'unshare' | 'delete'

const useAct = (close: () => void) => {
  const [isBusy, setBusy] = useState(false)
  const [refusal, setRefusal] = useState<Refusal | null>(null)
  const act = async (does: () => Done): Promise<void> => {
    if (isBusy) return
    setBusy(true)
    const refused = await does()
    setBusy(false)
    setRefusal(refused)
    if (!refused) close()
  }
  return { isBusy, refusal, act }
}

const Refusing = ({ refusal, ifChanged }: { refusal: Refusal | null; ifChanged: string }) =>
  refusal ? (
    <p className="board-form-note board-drop" role="alert">
      {refusal.why === 'refused' ? refusal.text : ifChanged}
    </p>
  ) : null

type Words = { title: string; act: string; ifChanged: string }

const words: Record<Named, Words> = {
  new: { title: 'New dashboard', act: 'Create', ifChanged: '' },
  copy: { title: 'Duplicate', act: 'Duplicate', ifChanged: '' },
  rename: { title: 'Rename', act: 'Rename', ifChanged: 'Somebody changed it just now. Try again.' },
  share: {
    title: 'Share with everybody',
    act: 'Share',
    ifChanged: 'Somebody shared one with this name just now. Give yours another name.',
  },
}

const wordsOf = (what: Named, isMine: boolean): Words =>
  what === 'copy' && !isMine ? { ...words.copy, title: 'Copy to mine', act: 'Copy' } : words[what]

const firstName = (what: Named, { id, name, isShared }: HomeBoards, others: readonly Listed[]): string => {
  const link = linkedOf(id)
  if (what === 'rename') return name
  if (what === 'share')
    return freeName(others, link?.name || (id === STANDARD || link ? 'Team dashboard' : name))
  if (what === 'new' || id === STANDARD) return freeName(others, FIRST_NAME)
  return freeName(others, link ? link.name || FIRST_NAME : isShared ? name : `Copy of ${name}`)
}

const doesOf = (what: Named, home: HomeBoards, name: string): Done => {
  if (what === 'rename') return home.rename(name)
  if (what === 'share') return home.share(name)
  if (what === 'new') home.begin(name)
  else home.copy(name)
  return Promise.resolve(null)
}

type NameProps = { home: HomeBoards; what: Named; onBack: () => void; close: () => void }

/** Asks for the name of a dashboard and then starts, copies, renames or shares it. A name that another one has is not taken. */
export const NameForm = ({ home, what, onBack, close }: NameProps) => {
  const isAmongShared = what === 'share' || (what === 'rename' && home.isShared)
  const others = (isAmongShared ? home.shared : home.mine).filter(
    (b) => what !== 'rename' || b.id !== home.id,
  )
  const [name, setName] = useState(() => firstName(what, home, others))
  const [isTried, setTried] = useState(false)
  const { isBusy, refusal, act } = useAct(close)
  const problem = nameProblem(others, name)
  const { title, act: verb, ifChanged } = wordsOf(what, !home.isShared && home.linked === null)
  const submit = (e: FormEvent): void => {
    e.preventDefault()
    if (problem) setTried(true)
    else void act(() => doesOf(what, home, cleanName(name)))
  }
  return (
    <form className="board-form" onSubmit={submit}>
      <p className="board-form-title">{title}</p>
      <TextField
        label="Name"
        value={name}
        maxLength={MAX_NAME}
        autoFocus
        onFocus={(e) => e.currentTarget.select()}
        error={isTried ? problem : undefined}
        onChange={setName}
      />
      {what === 'share' ? (
        <p className="board-form-note">
          Everybody who signs in here sees it. A panel about one repository stays empty for people who may not
          see that repository.
          {home.id === STANDARD ? ' Your own default dashboard stays as it is.' : ''}
        </p>
      ) : null}
      <Refusing refusal={refusal} ifChanged={ifChanged} />
      <div className="board-form-end">
        <Button onClick={onBack}>Back</Button>
        <Button type="submit" variant="primary" aria-disabled={isBusy || undefined}>
          {verb}
        </Button>
      </div>
    </form>
  )
}

const effectOf = (panels: number): string => {
  if (panels === 0) return 'It has no panel. It cannot be brought back.'
  const stay =
    panels === 1
      ? 'Its panel stays on its own page.'
      : `Its ${plural(panels, 'panel')} stay on their own pages.`
  return `${stay} The dashboard cannot be brought back.`
}

const leftOut = (root: Node | null): string => {
  const count = panesOf(root).length - panesOf(withoutHidden(root)).length
  return count === 0
    ? ''
    : ` ${plural(count, 'panel')} about repositories you may not see ${count === 1 ? 'is' : 'are'} left out.`
}

type AskProps = { home: HomeBoards; what: 'unshare' | 'delete'; onBack: () => void; close: () => void }

/** Asks once more, with the name and what is lost, before a dashboard is deleted or not shared any more. */
export const Question = ({ home, what, onBack, close }: AskProps) => {
  const { isBusy, refusal, act } = useAct(close)
  const root = home.draft ? home.draft.root : home.root
  const isDelete = what === 'delete'
  return (
    <div className="board-form" role="group" aria-labelledby="board-question" aria-describedby="board-effect">
      <p id="board-question" className="board-form-title">
        {isDelete ? `Delete ${home.name}?` : `Stop sharing ${home.name}?`}
      </p>
      <p id="board-effect" className="board-form-note">
        {isDelete
          ? `${home.isShared ? 'Everybody loses it. ' : ''}${effectOf(panesOf(root).length)}`
          : `It becomes one of your own dashboards, and nobody else sees it any more.${leftOut(root)}`}
      </p>
      <Refusing refusal={refusal} ifChanged="Somebody changed it just now. Look at it again first." />
      <div className="board-form-end">
        <Button autoFocus onClick={onBack}>
          Keep it
        </Button>
        <Button
          className="board-drop"
          aria-disabled={isBusy || undefined}
          onClick={() => void act(isDelete ? home.remove : home.unshare)}
        >
          {isDelete ? 'Delete' : 'Stop sharing'}
        </Button>
      </div>
    </div>
  )
}

const takeAll = (el: HTMLTextAreaElement | null): void => {
  el?.focus()
  el?.select()
}

/** Shows what the browser did not let the page copy, selected, to copy it by hand. */
export const ByHand = ({ what, text, onBack }: { what: Copied; text: string; onBack: () => void }) => (
  <div className="board-form board-by-hand">
    <Field
      label={what === 'link' ? 'Link' : 'Configuration'}
      hint="This browser did not let the page copy it. It is selected: copy it from here."
    >
      <Textarea
        ref={takeAll}
        mono
        readOnly
        rows={what === 'link' ? 4 : 8}
        wrap={what === 'link' ? 'soft' : 'off'}
        value={text}
      />
    </Field>
    <div className="board-form-end">
      <Button onClick={onBack}>Back</Button>
    </div>
  </div>
)
