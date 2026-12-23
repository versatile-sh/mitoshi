import { createElement, lazy, useState, type ComponentType, type ReactNode } from 'react'
import { bring } from './bring'

type Draw<P extends object> = (props: P) => ReactNode

/** Code of the app that loads apart: `warm` brings it, `isWarm` says whether it is here. */
export type Loaded = { warm: () => Promise<void>; isWarm: () => boolean }

/** A component whose code loads apart. With its code here it draws at once; else it waits in the nearest Suspense, which React then holds for 300 ms.
 * After a failure the next one that mounts, such as by "Try again", asks for the code anew. */
export const part = <M, P extends object>(
  load: () => Promise<M>,
  pick: (m: M) => Draw<P>,
): Draw<P> & Loaded => {
  const make = (): ComponentType<P> =>
    lazy(async () => {
      try {
        return { default: pick(await bring(load)) }
      } catch (e) {
        late = make()
        throw e
      }
    })
  let late = make()
  let here: Draw<P> | undefined
  const Part = (props: P) => {
    const [Body] = useState<ComponentType<P>>(() => here ?? late)
    return createElement(Body, props)
  }
  return Object.assign(Part, {
    warm: async (): Promise<void> => {
      here = pick(await bring(load, false))
    },
    isWarm: (): boolean => here !== undefined,
  })
}
