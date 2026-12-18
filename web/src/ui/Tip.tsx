import { useId, useRef, useState, type ReactNode } from 'react'

export type TipAlign = 'start' | 'center' | 'end'

export type TipProps = {
  tip: ReactNode
  children: ReactNode
  placement?: 'above' | 'below'
  align?: TipAlign
}

const EDGE = 16

export const Tip = ({ tip, children, placement = 'above', align = 'center' }: TipProps) => {
  const id = useId()
  const box = useRef<HTMLSpanElement>(null)
  const [shift, setShift] = useState<TipAlign | null>(null)
  const place = () => {
    const r = box.current?.getBoundingClientRect()
    if (!r) return
    if (r.right > innerWidth - EDGE) setShift('end')
    else if (r.left < EDGE) setShift('start')
  }
  return (
    <span
      className={`tip-anchor tip-${placement} tip-${shift ?? align}`}
      tabIndex={0}
      aria-describedby={id}
      onPointerEnter={place}
      onFocus={place}
    >
      {children}
      <span role="tooltip" id={id} className="tip" ref={box}>
        {tip}
      </span>
    </span>
  )
}
