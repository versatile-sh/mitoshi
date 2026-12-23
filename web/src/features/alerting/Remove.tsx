import { useState } from 'react'
import { Button } from '../../ui'
import { Setting } from '../settings/Setting'

export type RemoveProps = {
  /** What is removed, in one or two words. */
  what: string
  /** What happens once it is gone. */
  effect: string
  busy: boolean
  onRemove: () => void
}

/** Removes a thing at the second click: the first one asks, in the same place. */
export const Remove = ({ what, effect, busy, onRemove }: RemoveProps) => {
  const [asking, setAsking] = useState(false)
  return (
    <Setting id="alerting-remove" label={`Remove this ${what}`} help={effect}>
      <Button variant="secondary" disabled={busy} onClick={() => setAsking((v) => !v)}>
        {asking ? 'Keep it' : 'Remove'}
      </Button>
      {asking ? (
        <Button variant="secondary" disabled={busy} onClick={onRemove}>
          Remove for good
        </Button>
      ) : null}
    </Setting>
  )
}
