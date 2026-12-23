import { useRef, type MouseEvent } from 'react'

type Place = { area: Element; top: number }

const placesAround = (from: Element, sheet: Element): Place[] => {
  const places: Place[] = []
  for (let area: Element | null = from; area && area !== sheet; area = area.parentElement)
    places.push({ area, top: area.scrollTop })
  return places
}

/** Keeps a sheet where it is while something in it is pressed. Its library brings what gets the focus into sight, which is right for a key;
 * what is pressed is in sight, and what moves away under a held pointer is never clicked. */
export const useStillUnderPress = () => {
  const places = useRef<Place[]>([])
  const forget = (): void => {
    places.current = []
  }
  return {
    onMouseDownCapture: (e: MouseEvent<HTMLElement>): void => {
      const { target, currentTarget: sheet } = e
      places.current = target instanceof Element && sheet.contains(target) ? placesAround(target, sheet) : []
      setTimeout(forget)
    },
    onFocus: (): void => {
      for (const { area, top } of places.current) area.scrollTo({ top, behavior: 'instant' })
      forget()
    },
    onMouseUpCapture: forget,
  }
}
