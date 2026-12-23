import { AskRow } from '../settings/AskFirst'

export type RemoveProps = {
  /** What is removed, in one or two words. */
  what: string
  /** What happens once it is gone. */
  effect: string
  /** Removes it and answers with why the server refused, or with nothing. */
  onRemove: () => Promise<string>
}

/** Removes a thing at the second click: the first one asks, in the same place. */
export const Remove = ({ what, effect, onRemove }: RemoveProps) => (
  <AskRow
    id="alerting-remove"
    label={`Remove this ${what}`}
    help={effect}
    act="Remove"
    sure="Remove for good"
    doing="Removing"
    onDo={onRemove}
  />
)
