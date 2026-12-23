import { pathOf, place, push, replacePlace } from '../../app/address'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'
import type { TourId } from './pageHelp'
import { findTarget, TOURS, type TourStop } from './tourSteps'

/** A tour on screen: the titles of its stops, the one it is at, the place where the reader started it and the place it is on now. */
export type Tour = { id: TourId; stops: string[]; at: number; from: string; here: string }

export const tourStore = createExternalStore<Tour | null>(null)

export const useTour = (): Tour | null => useExternalStore(tourStore)

/** The titles of the stops of a tour that can be told, each once. */
export const tourStopsOf = (id: TourId, canTell: (stop: TourStop) => boolean): string[] => [
  ...new Set(TOURS[id].filter(canTell).map((stop) => stop.title)),
]

/** The forms of the stop that a tour is at. */
export const formsOf = ({ id, stops, at }: Tour): TourStop[] =>
  TOURS[id].filter((stop) => stop.title === stops[at])

const isElsewhere = (id: TourId, { tab }: TourStop): boolean =>
  tab !== undefined && document.getElementById(`${id}-tab-${tab}`)?.getAttribute('aria-selected') === 'false'

const placeOfTab = (tab = ''): string =>
  tab === 'overview' ? pathOf(place()) : `${pathOf(place())}?tab=${tab}`

/** Goes to the stop a tour is at. The first tab it opens is a new entry of the history and the next ones take its place, so that Back leads to where the reader was. */
const show = (tour: Tour): void => {
  const [stop] = formsOf(tour)
  if (!stop || !isElsewhere(tour.id, stop)) {
    tourStore.set(tour)
    return
  }
  const here = placeOfTab(stop.tab)
  tourStore.set({ ...tour, here })
  if (place() === tour.from) push(here)
  else replacePlace(here)
}

const canTell =
  (id: TourId) =>
  (stop: TourStop): boolean =>
    (stop.when === undefined || document.querySelector(stop.when) !== null) &&
    (isElsewhere(id, stop) || findTarget(stop) !== null)

/** Starts a tour on the stops that the page on screen has, in whatever tab they stand; false when there is none. */
export const startTour = (id: TourId): boolean => {
  const stops = tourStopsOf(id, canTell(id))
  if (stops.length === 0) return false
  const from = place()
  show({ id, stops, at: 0, from, here: from })
  return true
}

export const stopTour = (): void => tourStore.set(null)

/** Ends the tour when the reader goes to another place, and not when the tour itself does. */
export const leaveTour = (): void => {
  if (tourStore.get()?.here !== place()) stopTour()
}

export const stepTour = (delta: 1 | -1): void => {
  const tour = tourStore.get()
  if (tour?.stops[tour.at + delta] !== undefined) show({ ...tour, at: tour.at + delta })
}

/** Leaves out the stop a tour is at, for a tab that turned out not to have what the stop points at. */
export const skipStop = (): void => {
  const tour = tourStore.get()
  if (!tour) return
  const stops = tour.stops.toSpliced(tour.at, 1)
  if (stops.length === 0) stopTour()
  else show({ ...tour, stops, at: Math.min(tour.at, stops.length - 1) })
}

export const canGoBack = (s: Tour): boolean => s.at > 0

export const isLastStop = (s: Tour): boolean => s.at === s.stops.length - 1
