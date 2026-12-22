import { useEffect, useState, type RefObject } from 'react'

type Listener = (near: boolean) => void

const MARGIN = '200% 0px'

const listeners = new Map<Element, Listener>()

let observer: IntersectionObserver | null = null

const shared = (): IntersectionObserver => {
  observer ??= new IntersectionObserver(
    (entries) => {
      for (const e of entries) listeners.get(e.target)?.(e.isIntersecting)
    },
    { rootMargin: MARGIN, scrollMargin: MARGIN },
  )
  return observer
}

/** Whether an element is on screen or within two screens of it, in the page or in a panel that scrolls; always true while `off`. */
export const useNearView = (ref: RefObject<Element | null>, off: boolean): boolean => {
  const [near, setNear] = useState(false)
  useEffect(
    function watchTheElement() {
      const el = ref.current
      if (off || !el) return undefined
      const io = shared()
      listeners.set(el, setNear)
      io.observe(el)
      return () => {
        listeners.delete(el)
        io.unobserve(el)
      }
    },
    [ref, off],
  )
  return off || near
}
