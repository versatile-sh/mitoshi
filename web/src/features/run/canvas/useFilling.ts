import { useEffect, useState } from 'react'

/** How many strips are drawn in one frame. */
export const EACH = 40

/** How many of so many strips are drawn so far: a few at once, many of them some more in each frame. It has no end once all were there, so that a run that grows never loses a part it showed. */
export const useFilling = (strips: number): number => {
  const [drawn, setDrawn] = useState(() => (strips > 0 && strips <= EACH ? Infinity : EACH))
  useEffect(
    function drawSomeMore() {
      if (strips === 0 || drawn === Infinity) return undefined
      const frame = requestAnimationFrame(() => setDrawn(drawn < strips ? drawn + EACH : Infinity))
      return () => cancelAnimationFrame(frame)
    },
    [drawn, strips],
  )
  return drawn
}
