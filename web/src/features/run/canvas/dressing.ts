import { detailAt, isSeen, textScale, type Area, type Rect, type View } from './viewport'

/** What the stage writes on an element: the size of its text and how much of it is shown. */
export type Cloth = {
  dataset: DOMStringMap
  style: { setProperty: (name: string, value: string) => void }
}

/** Something of the picture with a look of its own: a node, or the row of one job in it. */
export type Part = Rect & { el: Cloth }

export type Dressing = {
  know: (parts: readonly Part[]) => void
  dress: (at: { view: View; room: Area; rests: boolean }, most?: number) => void
  stop: () => void
}

/** How many parts a frame has the time for. */
export const BATCH = 24

/** Gives what is in sight the text and the details a zoom has room for: at once while that is little, else frame after frame as soon as the hand rests. */
export const createDressing = (): Dressing => {
  const worn = new WeakMap<Cloth, string>()
  let parts: readonly Part[] = []
  let frame = 0

  const dress: Dressing['dress'] = ({ view, room, rests }, most = BATCH) => {
    cancelAnimationFrame(frame)
    const text = textScale(view.z).toFixed(3)
    const detail = detailAt(view.z)
    const look = `${text} ${detail}`
    const due = parts.filter((p) => worn.get(p.el) !== look && isSeen(view, p, room))
    const wear = (from: number): void => {
      for (const { el } of due.slice(from, from + most)) {
        worn.set(el, look)
        el.style.setProperty('--text', text)
        el.dataset['detail'] = detail
      }
      if (from + most < due.length) frame = requestAnimationFrame(() => wear(from + most))
    }
    if (due.length <= most) wear(0)
    else if (rests) frame = requestAnimationFrame(() => wear(0))
  }

  return {
    know: (next) => {
      parts = next
    },
    dress,
    stop: () => cancelAnimationFrame(frame),
  }
}
