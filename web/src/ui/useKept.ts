import { useRef } from 'react'

/** What an overlay showed while it was open, held while it fades out, so a sheet never empties or shrinks on its way out. */
export const useKept = <T>(open: boolean, value: T): T => {
  const kept = useRef(value)
  if (open) kept.current = value
  return open ? value : kept.current
}
