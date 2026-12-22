import { useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { Tooltip } from '../../../ui'
import { pieceText, type Piece } from './strip'

export type TipHands = {
  onPointerOver: (e: PointerEvent<HTMLElement>) => void
  onPointerLeave: () => void
  onPointerDown: (e: PointerEvent<HTMLElement>) => void
}

type Words = { title: string; text: string }

const wordsOf = (el: HTMLElement, pieceOf: (job: number, key: number) => Piece | undefined): Words | null => {
  const { full, note, piece } = el.dataset
  if (full !== undefined) {
    const cut = el.scrollWidth > el.clientWidth || el.textContent !== full
    return note || cut ? { title: full, text: note ?? '' } : null
  }
  const job = Number(el.closest<HTMLElement>('[data-job]')?.dataset.job)
  const found = pieceOf(job, Number(piece))
  return found ? pieceText(found) : null
}

const layOver = (spot: HTMLElement, el: HTMLElement, host: HTMLElement): HTMLElement => {
  const a = el.getBoundingClientRect()
  const b = (el.closest('[data-plot]') ?? host).getBoundingClientRect()
  const left = Math.max(a.left, b.left)
  const top = Math.max(a.top, b.top)
  spot.style.cssText = `position:fixed;pointer-events:none;inset:${top}px auto auto ${left}px;inline-size:${Math.max(0, Math.min(a.right, b.right) - left)}px;block-size:${Math.max(0, Math.min(a.bottom, b.bottom) - top)}px`
  return spot
}

/** One tooltip for every piece and every name under it, over the part of them that is in sight; the elements say what they are with `data-piece`, or with `data-full` and `data-note`. */
export const PieceTips = ({
  pieceOf,
  children,
}: {
  pieceOf: (job: number, key: number) => Piece | undefined
  children: (hands: TipHands) => ReactNode
}) => {
  const [words, setWords] = useState<Words>({ title: '', text: '' })
  const spot = useRef<HTMLElement>(null)
  const pressed = useRef({ x: -1, y: -1 })
  return (
    <Tooltip title={words.title} description={words.text}>
      {(bind) => (
        <>
          {children({
            onPointerOver: (e) => {
              if (e.clientX === pressed.current.x && e.clientY === pressed.current.y) return
              const el =
                e.target instanceof Element
                  ? e.target.closest<HTMLElement>('[data-piece], [data-full]')
                  : null
              const next = el ? wordsOf(el, pieceOf) : null
              if (el && next && spot.current) {
                setWords(next)
                bind.onPointerEnter({ ...e, currentTarget: layOver(spot.current, el, e.currentTarget) })
              } else bind.onPointerLeave()
            },
            onPointerLeave: bind.onPointerLeave,
            onPointerDown: (e) => {
              pressed.current = { x: e.clientX, y: e.clientY }
              bind.onPointerLeave()
            },
          })}
          <i ref={spot} aria-hidden />
        </>
      )}
    </Tooltip>
  )
}
