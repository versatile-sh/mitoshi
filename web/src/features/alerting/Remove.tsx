import { AskRow } from '../settings/AskFirst'

export type RemoveProps = {
  /** What is removed, in one or two words. */
  what: string
  /** What happens once it is gone. */
  effect: string
  busy: boolean
  onRemove: () => Promise<void>
}

/** Removes a thing at the second click: the first one asks, in the same place. */
export const Remove = ({ what, effect, busy, onRemove }: RemoveProps) => (
  <AskRow
    id="alerting-remove"
    label={`Remove this ${what}`}
    help={effect}
    act="Remove"
    sure="Remove for good"
    doing="Removing"
    off={busy}
    onDo={async () => {
      await onRemove()
      return ''
    }}
  />
)
