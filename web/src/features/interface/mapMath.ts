import { layerOf } from './derive'
import type { Box, MapControl, MapScreen, Place, ViewMap } from './types'

/** One control on the map, with its place on the page in CSS pixels. */
export type Drawn = { control: MapControl; box: Box }

/** The most boxes a map draws; the list beside it has every control. */
export const MOST_BOXES = 1000

/** The layer of the controls that stood on the page only at other times than the look that the map shows. */
export const OTHER = 'other'

const ROW_PX = 12

const middle = ([x, y, w, h]: Box): [number, number] => [x + w / 2, y + h / 2]

/** Boxes in the order a page is read: rows from the top, each from the left. */
export const readingOrder = (list: readonly Drawn[]): Drawn[] => {
  const rows: { y: number; items: Drawn[] }[] = []
  for (const d of list.toSorted((a, b) => middle(a.box)[1] - middle(b.box)[1])) {
    const y = middle(d.box)[1]
    const row = rows.at(-1)
    if (row && y - row.y < ROW_PX) row.items.push(d)
    else rows.push({ y, items: [d] })
  }
  return rows.flatMap((r) => r.items.toSorted((a, b) => a.box[0] - b.box[0]))
}

const placeOn = (c: MapControl, screen: number): Place | undefined =>
  c.places.find((p) => p.screen === screen && p.box[2] > 0 && p.box[3] > 0)

const layerAt = (c: MapControl, { look }: Place): string => layerOf(c) || (look ? '' : OTHER)

/** The controls that have a place on a screen in one layer, in reading order; '' is the page as the look with the most controls had it. */
export const drawnOn = (controls: readonly MapControl[], screen: number, layer: string): Drawn[] =>
  readingOrder(
    controls.flatMap((control) => {
      const place = placeOn(control, screen)
      return place && layerAt(control, place) === layer ? [{ control, box: place.box }] : []
    }),
  )

/** The layers that have controls on a screen: the page first, then what stood on it at other times, then each dialog, menu and popover by its name. */
export const layersOn = (controls: readonly MapControl[], screen: number): string[] => {
  const names = new Set(
    controls.flatMap((c) => {
      const place = placeOn(c, screen)
      return place ? [layerAt(c, place)] : []
    }),
  )
  const other = names.has(OTHER) ? [OTHER] : []
  return ['', ...other, ...[...names].filter((n) => n !== '' && n !== OTHER).toSorted()]
}

/** The size of what is drawn: the whole page, and never less than the window or the boxes. */
export const canvasOf = ({ page, viewport }: MapScreen, drawn: readonly Drawn[]): [number, number] => {
  const width = Math.max(1, page[0], viewport[0])
  const lowest = drawn.reduce((y, { box }) => Math.max(y, box[1] + box[3]), 0)
  return [width, Math.max(1, page[1], viewport[1], lowest)]
}

const gap = (a: number, aLong: number, b: number, bLong: number): number =>
  Math.max(0, b - (a + aLong), a - (b + bLong))

const nearest = (list: readonly Drawn[], from: Drawn, way: 1 | -1): Drawn | undefined => {
  const [, y] = middle(from.box)
  const [left, , width] = from.box
  let best: Drawn | undefined
  let least = Infinity
  for (const d of list) {
    const down = (middle(d.box)[1] - y) * way
    if (down < ROW_PX) continue
    const cost = down + 3 * gap(left, width, d.box[0], d.box[2])
    if (cost < least) {
      least = cost
      best = d
    }
  }
  return best
}

/** Where a key goes on the map: left and right follow the reading order, so that every box is reached, up and down go to the nearest box, Home and End to the ends. Null for any other key. */
export const stepOf = (list: readonly Drawn[], id: string | undefined, key: string): Drawn | null => {
  const at = list.findIndex((d) => d.control.id === id)
  const here = list[at]
  switch (key) {
    case 'Home':
      return list[0] ?? null
    case 'End':
      return list.at(-1) ?? null
    case 'ArrowRight':
      return list[Math.min(list.length - 1, at + 1)] ?? null
    case 'ArrowLeft':
      return list[Math.max(0, at - 1)] ?? null
    case 'ArrowDown':
      return (here ? nearest(list, here, 1) : list[0]) ?? here ?? null
    case 'ArrowUp':
      return (here ? nearest(list, here, -1) : list[0]) ?? here ?? null
    default:
      return null
  }
}

/** How far up each box lies: the smaller one is above, so that what is inside a large one can be pointed at. */
export const stackOf = (list: readonly Drawn[]): Map<string, number> =>
  new Map(
    list.toSorted((a, b) => b.box[2] * b.box[3] - a.box[2] * a.box[3]).map((d, i) => [d.control.id, i + 1]),
  )

type Shown = Pick<ViewMap, 'screens' | 'controls'>

const isOn = (c: MapControl, screen: number): boolean => placeOn(c, screen) !== undefined

const screenOf = (
  { screens, controls }: Shown,
  asked: string | undefined,
  chosen: MapControl | undefined,
): MapScreen | undefined => {
  const count = (s: MapScreen) => controls.filter((c) => isOn(c, s.screen)).length
  const has = chosen ? screens.filter((s) => isOn(chosen, s.screen)) : screens
  const fit = has.length > 0 ? has : screens
  return (
    fit.find((s) => String(s.screen) === asked) ??
    fit.toSorted((a, b) => count(b) - count(a) || b.viewport[0] - a.viewport[0])[0]
  )
}

/** What a map shows of a view: the size of its window, the layers that have controls there, the one on top and the one of the chosen control, the boxes on top with those of the page under them, and how many boxes the limit left out. */
export type Scene = {
  screen: MapScreen
  layers: string[]
  layer: string
  home: string | null
  drawn: Drawn[]
  behind: Drawn[]
  size: [number, number]
  left: number
}

/** Decides what a map shows. The window is the one asked for, or the one that shows most of the view, and always one that has the chosen control; the layer is the one asked for, or that of the chosen control. Null for a view that no window size is known of. */
export const sceneOf = (
  view: Shown,
  asked: { screen?: string | undefined; layer?: string | null; control?: string | undefined },
): Scene | null => {
  const chosen = view.controls.find((c) => c.id === asked.control)
  const screen = screenOf(view, asked.screen, chosen)
  if (!screen) return null
  const layers = layersOn(view.controls, screen.screen)
  const place = chosen && placeOn(chosen, screen.screen)
  const home = chosen && place ? layerAt(chosen, place) : null
  const wanted = asked.layer ?? home ?? ''
  const layer = layers.includes(wanted) ? wanted : ''
  const all = drawnOn(view.controls, screen.screen, layer)
  const behind = layer ? drawnOn(view.controls, screen.screen, '').slice(0, MOST_BOXES) : []
  const drawn = all.slice(0, MOST_BOXES)
  return {
    screen,
    layers,
    layer,
    home,
    drawn,
    behind,
    size: canvasOf(screen, [...behind, ...drawn]),
    left: all.length - drawn.length,
  }
}

/** The size of a window in words. */
export const sizeText = ([w, h]: MapScreen['viewport']): string => `${w} × ${h}`
