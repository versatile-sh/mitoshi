import { useState } from 'react'

/** Which row of a list is open: with `onPick` one row opens beside the list and `picked` says if it is this one; without it each row opens in its place, the `picked` one by itself. */
export type RowPick = { picked?: boolean | undefined; onPick?: ((id: string) => void) | undefined }

/** Whether a row is open, and the way to open or close it. */
export const useRowOpen = (id: string, { picked = false, onPick }: RowPick): [boolean, () => void] => {
  const [here, setHere] = useState<boolean>()
  const open = onPick ? picked : (here ?? picked)
  return [open, () => (onPick ? onPick(id) : setHere(!open))]
}
