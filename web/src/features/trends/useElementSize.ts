import { useEffect, useState } from 'react'

export type Size = { w: number; h: number }

/** The content box of an element, kept current by a resize observer; zero until the element is measured. */
export const useElementSize = (): [Size, (el: HTMLElement | null) => void] => {
  const [el, setEl] = useState<HTMLElement | null>(null)
  const [size, setSize] = useState<Size>({ w: 0, h: 0 })
  useEffect(() => {
    if (!el) return undefined
    const ro = new ResizeObserver(([entry]) => {
      if (entry) setSize({ w: Math.round(entry.contentRect.width), h: Math.round(entry.contentRect.height) })
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [el])
  return [size, setEl]
}
