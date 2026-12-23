import { EASE } from './motion'

const LIGHT_MS = 1600

/** Lights what a link led to for a moment, so that the eye finds it; the `::after` of the element is the light. */
export const light = (el: HTMLElement): void => {
  if (typeof el.animate === 'function')
    el.animate([{ opacity: 1 }, { opacity: 1, offset: 0.5, easing: EASE.settle }, { opacity: 0 }], {
      duration: LIGHT_MS,
      pseudoElement: '::after',
    })
}
