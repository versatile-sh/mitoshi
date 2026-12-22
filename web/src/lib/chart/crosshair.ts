import { useSyncExternalStore } from 'react'
import { createExternalStore } from '../externalStore'
import type { Axis } from './chartKit'

type Reading = { axis: string; index: number; owner: string }

const reading = createExternalStore<Reading | null>(null)

/** Names a time axis; the charts of a page that draw the same one share a crosshair. */
export const axisKey = (axis: Axis, size: number): string => `${axis.from}/${axis.to}/${size}`

/** Moves the crosshair of an axis to a bucket; `owner` is the chart the reader points at, the only one that opens its tooltip. */
export const pointAt = (axis: string, index: number, owner: string): void => {
  const now = reading.get()
  if (now?.axis === axis && now.index === index && now.owner === owner) return
  reading.set({ axis, index, owner })
}

/** Takes the crosshair away, unless another chart holds it by now. */
export const release = (owner: string): void => {
  if (reading.get()?.owner === owner) reading.set(null)
}

/** The bucket the crosshair of an axis is on now, null when there is none. */
export const readingOn = (axis: string): number | null => {
  const now = reading.get()
  return now?.axis === axis ? now.index : null
}

/** The bucket under the crosshair of an axis and whether this chart holds it; renders again only when one of the two changes. */
export const useReading = (axis: string, owner: string): { index: number | null; mine: boolean } => {
  const index = useSyncExternalStore(
    reading.subscribe,
    () => readingOn(axis),
    () => null,
  )
  const mine = useSyncExternalStore(
    reading.subscribe,
    () => reading.get()?.owner === owner,
    () => false,
  )
  return { index, mine: mine && index !== null }
}
