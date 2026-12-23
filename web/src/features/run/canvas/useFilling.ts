import { useEffect, useState } from 'react'

const EACH = 40

/** How many jobs of a run are drawn so far: all of a usual one at once, those of a large one some more in each frame. */
export const useFilling = (jobs: number): number => {
  const [drawn, setDrawn] = useState(EACH)
  useEffect(
    function drawSomeMore() {
      if (drawn >= jobs) return undefined
      const frame = requestAnimationFrame(() => setDrawn(drawn + EACH))
      return () => cancelAnimationFrame(frame)
    },
    [drawn, jobs],
  )
  return drawn
}
