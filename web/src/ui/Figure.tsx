import { useLayoutEffect, useRef } from 'react'
import { roll } from './roll'

const UNIT = /(\d[\d.,]*)|([^\d]+)/g

/** How long a figure has to stand before a change of it rolls: until then its page is still opening and it just takes its value. */
const STOOD_MS = 1000

/** A number with its units set small. It is whole from the first frame, and its digits roll to the new value when it changes on a page that stands. */
export const Figure = ({ text }: { text: string }) => {
  const el = useRef<HTMLSpanElement>(null)
  const was = useRef(text)
  const since = useRef(Infinity)
  useLayoutEffect(function stand() {
    since.current = performance.now()
  }, [])
  useLayoutEffect(
    function rollDigits() {
      const before = was.current
      was.current = text
      if (el.current && before !== text && performance.now() - since.current > STOOD_MS)
        roll(el.current, before)
    },
    [text],
  )
  return (
    <span ref={el} className="stat-figure">
      {Array.from(text.matchAll(UNIT), (m, i) =>
        m[1] ? (
          <span key={i}>{m[1]}</span>
        ) : (
          <span key={i} className="stat-unit">
            {m[2]}
          </span>
        ),
      )}
    </span>
  )
}
