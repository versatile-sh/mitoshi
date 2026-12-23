import { Button } from '../../ui'
import type { Done, HomeBoards } from './home'
import type { Refusal } from './shared'

const titles: Record<Refusal['why'], string> = {
  changed: 'Somebody changed it while you edited',
  gone: 'Somebody deleted it while you edited',
  refused: 'It could not be saved',
}

const noteOf = ({ why, text }: Refusal, { name, isFull, draft }: HomeBoards): string => {
  if (why === 'refused') return draft ? `${text} Your changes are still here.` : text
  const what =
    why === 'gone'
      ? `“${name}” is not shared any more, but nothing of yours is lost.`
      : `“${name}” is newer on the server than what you began with, but nothing of yours is lost.`
  return isFull ? `${what} There is no room for one more dashboard of your own.` : what
}

type RefusedProps = {
  home: HomeBoards
  refusal: Refusal
  save: (inPlaceOfTheirs?: boolean) => Done
  close: () => void
}

const Ways = ({ home, refusal, save, close }: RefusedProps) => {
  if (!home.draft)
    return (
      <Button autoFocus onClick={close}>
        Close
      </Button>
    )
  if (refusal.why === 'refused')
    return (
      <Button autoFocus onClick={() => void save()}>
        Try again
      </Button>
    )
  return (
    <>
      {home.isFull ? null : (
        <Button
          autoFocus
          onClick={() => {
            close()
            home.keepAsCopy()
          }}
        >
          Keep mine as a copy
        </Button>
      )}
      <Button className="board-drop" onClick={() => void save(true)}>
        {refusal.why === 'gone' ? 'Share it again' : 'Replace theirs'}
      </Button>
    </>
  )
}

/** Says why a dashboard was not saved and offers what can be done about it; closing it goes on with the changes. */
export const Refused = (props: RefusedProps) => (
  <div
    className="board-form board-refused"
    role="group"
    aria-labelledby="board-refused"
    aria-describedby="board-reason"
  >
    <p id="board-refused" className="board-form-title">
      {props.home.draft ? titles[props.refusal.why] : 'There is no room for a copy'}
    </p>
    <p id="board-reason" className="board-form-note">
      {noteOf(props.refusal, props.home)}
    </p>
    <div className="board-form-end">
      <Ways {...props} />
    </div>
  </div>
)
