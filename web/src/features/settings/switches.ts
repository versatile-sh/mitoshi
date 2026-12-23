import { useState } from 'react'

type Turn = { on: boolean; refusal?: string }

/** The switches that were turned and whose answer is on its way or was a refusal, by the name of what they switch. */
export type Turned = Readonly<Record<string, Turn>>

/** How a switch stands: as it was turned while that is saved, as it was before once it was refused, and then why, until it stands as it was asked after all. */
export const standing = (turned: Turned, id: string, enabled: boolean): { on: boolean; refusal: string } => {
  const turn = turned[id]
  if (!turn) return { on: enabled, refusal: '' }
  if (turn.refusal === undefined) return { on: turn.on, refusal: '' }
  return { on: enabled, refusal: turn.on === enabled ? '' : turn.refusal }
}

/** The switches after the answer to one press: it is forgotten once it is saved and keeps its refusal when it is not; a later press of the same switch stands. */
export const settled = (turned: Turned, id: string, mine: Turn, refusal: string): Turned => {
  if (turned[id] !== mine) return turned
  const { [id]: _, ...rest } = turned
  return refusal === '' ? rest : { ...rest, [id]: { on: mine.on, refusal } }
}

export type Switches = {
  at: (id: string, enabled: boolean) => { on: boolean; refusal: string }
  turn: (id: string, on: boolean) => void
}

/** Switches that work at once, each by itself: one moves when it is pressed, and one that is refused goes back and says why. `save` answers with the refusal, or with nothing. */
export const useSwitches = (save: (id: string, on: boolean) => Promise<string>): Switches => {
  const [turned, setTurned] = useState<Turned>({})
  const turn = async (id: string, on: boolean) => {
    const mine: Turn = { on }
    setTurned((all) => ({ ...all, [id]: mine }))
    const refusal = await save(id, on)
    setTurned((all) => settled(all, id, mine, refusal))
  }
  return {
    at: (id, enabled) => standing(turned, id, enabled),
    turn: (id, on) => void turn(id, on),
  }
}
