import { useState, type PointerEvent, type ReactNode } from 'react'
import type { RunView } from '../../../model/types'
import { Tooltip } from '../../../ui'
import type { RunCaches } from '../../performance/cacheUses'
import { jobs } from '../derive'
import { pieceText, stripOf } from './strip'

export type TipHands = { onPointerOver: (e: PointerEvent<HTMLElement>) => void; onPointerLeave: () => void }

type Words = { title: string; text: string }

/** One tooltip for every piece and every cut name under it; the elements say what they are with `data-piece` and `data-full`. */
export const PieceTips = ({
  view,
  caches,
  drift,
  children,
}: {
  view: RunView
  caches: RunCaches | undefined
  drift: number
  children: (hands: TipHands) => ReactNode
}) => {
  const [words, setWords] = useState<Words>({ title: '', text: '' })
  const wordsOf = (el: HTMLElement): Words | null => {
    if (el.dataset.full !== undefined)
      return el.scrollWidth > el.clientWidth || el.textContent !== el.dataset.full
        ? { title: el.dataset.full, text: '' }
        : null
    const id = Number(el.closest<HTMLElement>('[data-job]')?.dataset.job)
    const job = jobs(view).find((j) => j.id === id)
    const piece = job
      ? stripOf(job, caches, drift).pieces.find((p) => p.key === Number(el.dataset.piece))
      : undefined
    return piece ? pieceText(piece) : null
  }
  return (
    <Tooltip title={words.title} description={words.text}>
      {(bind) =>
        children({
          onPointerOver: (e) => {
            const el =
              e.target instanceof Element ? e.target.closest<HTMLElement>('[data-piece], [data-full]') : null
            const next = el ? wordsOf(el) : null
            if (el && next) {
              setWords(next)
              bind.onPointerEnter({ ...e, currentTarget: el })
            } else bind.onPointerLeave()
          },
          onPointerLeave: bind.onPointerLeave,
        })
      }
    </Tooltip>
  )
}
