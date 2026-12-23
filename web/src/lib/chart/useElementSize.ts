import { useCallback, useState } from 'react'
import { forgetSize, takeSize } from '../hold'

export type Size = { w: number; h: number }

const UNKNOWN: Size = { w: 0, h: 0 }

type Measure = (el: HTMLElement | null) => (() => void) | undefined

/** The content box of an element, kept current by a resize observer; zero until the element is measured. */
export const useElementSize = (): [Size, Measure] => {
  const [size, setSize] = useState<Size>(UNKNOWN)
  const measure = useCallback<Measure>((el) => {
    if (!el) return undefined
    const ro = new ResizeObserver(([entry]) => {
      if (!entry) return
      const w = Math.round(entry.contentRect.width)
      const h = Math.round(entry.contentRect.height)
      takeSize(ro, () => setSize((was) => (was.w === w && was.h === h ? was : { w, h })))
    })
    ro.observe(el)
    return () => {
      ro.disconnect()
      forgetSize(ro)
    }
  }, [])
  return [size, measure]
}
