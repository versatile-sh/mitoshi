import { useRef, useState, type FocusEvent, type PointerEvent, type ReactNode } from 'react'
import { Tooltip } from '../../../ui'
import { pieceText, type Piece } from './strip'

type Words = { title: string; text: string }

type Box = { left: number; right: number; top: number; bottom: number }

/** Words for a part of a drawing that is no element of its own, and where on the screen it is; `key` tells it from its neighbours. */
export type Tip = Words & { key: string; box: Box }

export type TipHands = {
  onPointerOver: (e: PointerEvent<HTMLElement>) => void
  onPointerLeave: () => void
  onPointerDown: (e: PointerEvent<HTMLElement>) => void
  point: (tip: Tip | null, e: PointerEvent<HTMLElement>) => void
  focus: (words: Words, e: FocusEvent<HTMLElement>) => void
  blur: () => void
}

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

const layOver = (spot: HTMLElement, { left, right, top, bottom }: Box): HTMLElement => {
  spot.style.cssText = `position:fixed;pointer-events:none;inset:${top}px auto auto ${left}px;inline-size:${Math.max(0, right - left)}px;block-size:${Math.max(0, bottom - top)}px`
  return spot
}

const inSight = (el: HTMLElement, host: HTMLElement): Box => {
  const a = el.getBoundingClientRect()
  const b = host.getBoundingClientRect()
  return {
    left: Math.max(a.left, b.left),
    right: Math.min(a.right, b.right),
    top: Math.max(a.top, b.top),
    bottom: Math.min(a.bottom, b.bottom),
  }
}

/** One tooltip for everything under it: elements say what they are with `data-piece`, or with `data-full` and `data-note`; what is only drawn is given to `point`. */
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
  const drawn = useRef<string | null>(null)
  const isPressed = (e: PointerEvent<HTMLElement>): boolean =>
    e.clientX === pressed.current.x && e.clientY === pressed.current.y
  return (
    <Tooltip title={words.title} description={words.text}>
      {(bind) => {
        const say = (next: Words, box: Box, e: PointerEvent<HTMLElement>): void => {
          if (!spot.current) return
          setWords(next)
          bind.onPointerEnter({ ...e, currentTarget: layOver(spot.current, box) })
        }
        const leave = (): void => {
          drawn.current = null
          bind.onPointerLeave()
        }
        return (
          <>
            {children({
              onPointerOver: (e) => {
                if (isPressed(e)) return
                const el =
                  e.target instanceof Element
                    ? e.target.closest<HTMLElement>('[data-piece], [data-full]')
                    : null
                const next = el ? wordsOf(el, pieceOf) : null
                drawn.current = null
                if (el && next) say(next, inSight(el, e.currentTarget), e)
                else bind.onPointerLeave()
              },
              onPointerLeave: leave,
              onPointerDown: (e) => {
                pressed.current = { x: e.clientX, y: e.clientY }
                leave()
              },
              point: (tip, e) => {
                if (isPressed(e) || (tip?.key ?? null) === drawn.current) return
                if (!tip) {
                  leave()
                  return
                }
                drawn.current = tip.key
                say(tip, tip.box, e)
              },
              focus: (next, e) => {
                setWords(next)
                bind.onFocus({ ...e, currentTarget: e.target })
              },
              blur: bind.onBlur,
            })}
            <i ref={spot} aria-hidden />
          </>
        )
      }}
    </Tooltip>
  )
}
