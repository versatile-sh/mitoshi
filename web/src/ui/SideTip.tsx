import { useId, useState, type FocusEvent, type PointerEvent, type ReactNode } from 'react'

export type SideTipBind = {
  onPointerEnter: (e: PointerEvent<HTMLElement>) => void
  onPointerLeave: () => void
  onFocus: (e: FocusEvent<HTMLElement>) => void
  onBlur: () => void
  'aria-describedby': string
}

export type SideTipProps = {
  title: string
  description?: string
  children: (bind: SideTipBind) => ReactNode
}

type Spot = { x: number; y: number }

export const SideTip = ({ title, description, children }: SideTipProps) => {
  const id = useId()
  const [spot, setSpot] = useState<Spot | null>(null)
  const show = (el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    setSpot({ x: r.right + 8, y: r.top + r.height / 2 })
  }
  const hide = () => setSpot(null)
  const bind: SideTipBind = {
    onPointerEnter: (e) => {
      if (e.pointerType !== 'touch') show(e.currentTarget)
    },
    onPointerLeave: hide,
    onFocus: (e) => {
      if (e.currentTarget.matches(':focus-visible')) show(e.currentTarget)
    },
    onBlur: hide,
    'aria-describedby': id,
  }
  return (
    <>
      {children(bind)}
      <span
        id={id}
        role="tooltip"
        className={spot ? 'side-tip is-shown' : 'side-tip'}
        style={spot ? { insetInlineStart: spot.x, insetBlockStart: spot.y } : undefined}
      >
        <span className="side-tip-title">{title}</span>
        {description ? <span className="side-tip-text">{description}</span> : null}
      </span>
    </>
  )
}
