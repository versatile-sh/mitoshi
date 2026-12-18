import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import type { TourId } from './pageHelp'
import { findTarget, TOURS, type TourStop } from './tourSteps'

export type TourState = { id: TourId; stops: number[]; at: number } | null

const store = createExternalStore<TourState>(null)

export const useTour = (): TourState => useExternalStore(store)

export const tourStopsOf = (id: TourId, present: (stop: TourStop) => boolean): number[] =>
  TOURS[id].flatMap((stop, i) => (present(stop) ? [i] : []))

/** Starts a tour on the stops whose target is on the page now; false when none is. */
export const startTour = (id: TourId): boolean => {
  const stops = tourStopsOf(id, (s) => findTarget(s) !== null)
  if (stops.length === 0) return false
  store.set({ id, stops, at: 0 })
  return true
}

export const stopTour = (): void => store.set(null)

export const stepTour = (delta: 1 | -1): void =>
  store.update((s) => {
    if (!s) return s
    const at = s.at + delta
    return at < 0 || at >= s.stops.length ? s : { ...s, at }
  })

export const canGoBack = (s: NonNullable<TourState>): boolean => s.at > 0

export const isLastStop = (s: NonNullable<TourState>): boolean => s.at === s.stops.length - 1
