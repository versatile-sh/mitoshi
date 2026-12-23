import { useCallback, useState } from 'react'
import { forgetSize, takeSize } from '../hold'

export type Size = { w: number; h: number }

const UNKNOWN: Size = { w: 0, h: 0 }

const seen = new Map<string, Size>()

type Measure = (el: HTMLElement | null) => (() => void) | undefined

/** The content box of an element, kept current by a resize observer; zero until the element is measured.
 * With a `kind` it starts with the size that the last element of that kind had, so what is drawn with it is not drawn twice. */
export const useElementSize = (kind?: string): [Size, Measure] => {
  const [size, setSize] = useState<Size>(() => seen.get(kind ?? '') ?? UNKNOWN)
  const measure = useCallback<Measure>(
    (el) => {
      if (!el) return undefined
      const ro = new ResizeObserver(([entry]) => {
        if (!entry) return
        const w = Math.round(entry.contentRect.width)
        const h = Math.round(entry.contentRect.height)
        if (kind && w > 0) seen.set(kind, { w, h })
        takeSize(ro, () => setSize((was) => (was.w === w && was.h === h ? was : { w, h })))
      })
      ro.observe(el)
      return () => {
        ro.disconnect()
        forgetSize(ro)
      }
    },
    [kind],
  )
  return [size, measure]
}
