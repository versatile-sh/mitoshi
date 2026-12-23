import { useEffect, useState } from 'react'

const SETTLE_MS = 250

/** A text once it has not changed for a moment, so that a request does not follow every key. */
export const useSettled = (value: string): string => {
  const [settled, setSettled] = useState(value)
  useEffect(
    function waitForQuiet() {
      const timer = setTimeout(() => setSettled(value), SETTLE_MS)
      return () => clearTimeout(timer)
    },
    [value],
  )
  return settled
}
