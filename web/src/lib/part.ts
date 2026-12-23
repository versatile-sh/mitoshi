import { createElement, lazy, useState, type ReactNode } from 'react'

type Draw<P extends object> = (props: P) => ReactNode

/** Code of the app that loads apart: `warm` brings it, `isWarm` says whether it is here. */
export type Loaded = { warm: () => Promise<void>; isWarm: () => boolean }

/** A component whose code loads apart. With its code here it draws at once; else it waits in the nearest Suspense, which React then holds for 300 ms. */
export const part = <M, P extends object>(
  load: () => Promise<M>,
  pick: (m: M) => Draw<P>,
): Draw<P> & Loaded => {
  const Late = lazy(() => load().then((m) => ({ default: pick(m) })))
  let here: Draw<P> | undefined
  const Part = (props: P) => {
    const [Body] = useState<Draw<P>>(() => here ?? Late)
    return createElement(Body, props)
  }
  return Object.assign(Part, {
    warm: async (): Promise<void> => {
      here = pick(await load())
    },
    isWarm: (): boolean => here !== undefined,
  })
}
