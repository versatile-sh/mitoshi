import { useEffect, useState } from 'react'

const PATIENCE_MS = 250

/** True once a page can be drawn whole: its own answer is there, and so are the others it opens with, or it waited a moment for them. */
export const useDrawnOnce = (own: boolean, others: boolean): boolean => {
  const [drawn, setDrawn] = useState(own)
  if (own && others && !drawn) setDrawn(true)
  useEffect(
    function drawWithoutTheOthers() {
      if (!own || drawn) return undefined
      const timer = setTimeout(() => setDrawn(true), PATIENCE_MS)
      return () => clearTimeout(timer)
    },
    [own, drawn],
  )
  return drawn
}
