import { useRef, type KeyboardEvent, type PointerEvent } from 'react'

export type SplitterProps = { value: number; min: number; max: number; onChange: (v: number) => void }

const STEP = 24

export const Splitter = ({ value, min, max, onChange }: SplitterProps) => {
  const start = useRef<{ x: number; w: number } | null>(null)
  const clamp = (v: number) => Math.min(max, Math.max(min, v))

  const down = (e: PointerEvent<HTMLDivElement>) => {
    e.currentTarget.setPointerCapture(e.pointerId)
    start.current = { x: e.clientX, w: value }
  }
  const move = (e: PointerEvent<HTMLDivElement>) => {
    const s = start.current
    if (s) onChange(clamp(s.w + (s.x - e.clientX)))
  }
  const up = () => {
    start.current = null
  }
  const key = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'ArrowLeft') onChange(clamp(value + STEP))
    else if (e.key === 'ArrowRight') onChange(clamp(value - STEP))
    else return
    e.preventDefault()
  }

  return (
    <div
      className="cv-splitter"
      role="separator"
      aria-orientation="vertical"
      aria-label="Resize details panel"
      aria-valuenow={Math.round(value)}
      aria-valuemin={min}
      aria-valuemax={max}
      tabIndex={0}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={up}
      onKeyDown={key}
    />
  )
}
