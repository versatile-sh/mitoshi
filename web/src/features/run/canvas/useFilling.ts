import { useEffect, useState } from 'react'

const FIRST = 40

const NEXT = 24

/** How many jobs of a run are drawn so far: all of a usual one at once, those of a large one some more in each frame. */
export const useFilling = (jobs: number): number => {
  const [drawn, setDrawn] = useState(FIRST)
  useEffect(
    function drawSomeMore() {
      if (drawn >= jobs) return undefined
      const frame = requestAnimationFrame(() => setDrawn(drawn + NEXT))
      return () => cancelAnimationFrame(frame)
    },
    [drawn, jobs],
  )
  return drawn
}
