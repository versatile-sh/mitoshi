import { detailAt, isSeen, textScale, type Area, type Rect, type View } from './viewport'

/** What the stage writes on an element: the size of its text and how much of it is shown. */
export type Cloth = {
  dataset: DOMStringMap
  style: { setProperty: (name: string, value: string) => void }
}

/** Something of the picture with a look of its own: a node, or the row of one job in it. Each says its level of detail under a name of its own, so that the browser does not look for a change of a node in every row. */
export type Part = Rect & { el: Cloth; says: 'detail' | 'rowDetail' }

export type Dressing = {
  know: (parts: readonly Part[]) => void
  dress: (at: { view: View; room: Area; rests: boolean }) => void
  stop: () => void
}

/** How many parts a frame has the time for. */
export const BATCH = 24

/** Gives what is in sight the text and the details a zoom has room for: at once while that is little, else frame after frame as soon as the hand rests. What was never drawn before gets them at once: it costs nothing more. */
export const createDressing = (): Dressing => {
  const worn = new WeakMap<Cloth, string>()
  let parts: readonly Part[] = []
  let frame = 0

  const dress: Dressing['dress'] = ({ view, room, rests }) => {
    cancelAnimationFrame(frame)
    const text = textScale(view.z).toFixed(3)
    const detail = detailAt(view.z)
    const look = `${text} ${detail}`
    const wear = (some: readonly Part[]): void => {
      for (const { el, says } of some) {
        worn.set(el, look)
        el.style.setProperty('--text', text)
        el.dataset[says] = detail
      }
    }
    wear(parts.filter((p) => !worn.has(p.el)))
    const due = parts.filter((p) => worn.get(p.el) !== look && isSeen(view, p, room))
    const wearFrom = (at: number): void => {
      wear(due.slice(at, at + BATCH))
      if (at + BATCH < due.length) frame = requestAnimationFrame(() => wearFrom(at + BATCH))
    }
    if (due.length <= BATCH) wear(due)
    else if (rests) frame = requestAnimationFrame(() => wearFrom(0))
  }

  return {
    know: (next) => {
      parts = next
    },
    dress,
    stop: () => cancelAnimationFrame(frame),
  }
}
