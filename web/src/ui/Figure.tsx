import { useLayoutEffect, useRef } from 'react'
import { roll } from './roll'

const UNIT = /(\d[\d.,]*)|([^\d]+)/g

/** A number with its units set small; its digits roll to the new value when it changes. */
export const Figure = ({ text }: { text: string }) => {
  const el = useRef<HTMLSpanElement>(null)
  const was = useRef(text)
  useLayoutEffect(
    function rollDigits() {
      const before = was.current
      was.current = text
      if (el.current && before !== text) roll(el.current, before)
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
