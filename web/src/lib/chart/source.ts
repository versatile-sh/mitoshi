import { useCallback, useRef, type RefCallback } from 'react'
import { dayLabel, isInstant, isMidnight, momentLabel, type AxisKind } from './chartKit'
import { exact } from './forms/exact'

/** One column of the data of a chart: text, an instant in milliseconds or a number of a kind; `say` writes a number its own way in a table. */
export type ChartColumn = { label: string; kind: 'text' | 'time' | AxisKind; say?: (v: number) => string }

export type ChartCell = string | number | null

/** What a chart draws, as the rows of a table. */
export type ChartSource = { label: string; columns: ChartColumn[]; rows: ChartCell[][] }

export type DrawnChart = { figure: HTMLElement; source: () => ChartSource }

const sources = new WeakMap<Element, () => ChartSource>()

/** A ref for the box of a chart: the menu of its panel can then show its data as a table and save it. `source` is only called when a reader asks. */
export const useChartSource = (source: () => ChartSource): RefCallback<HTMLElement> => {
  const latest = useRef(source)
  latest.current = source
  return useCallback((el: HTMLElement | null) => {
    if (!el) return undefined
    el.dataset.chart = ''
    sources.set(el, () => latest.current())
    return () => void sources.delete(el)
  }, [])
}

/** The charts on show in a panel that can say what they draw, in reading order. */
export const chartsIn = (panel: Element | null | undefined): DrawnChart[] =>
  Array.from(panel?.querySelectorAll<HTMLElement>('[data-chart]') ?? []).flatMap((figure) => {
    const source = sources.get(figure)
    return source && figure.checkVisibility() ? [{ figure, source }] : []
  })

const NOTHING = '–'

const timed = (values: readonly ChartCell[], zone: string): ((v: number) => string) => {
  const days = values.every((v) => typeof v !== 'number' || !isInstant(v) || isMidnight(v, zone))
  return (v) => (isInstant(v) ? (days ? dayLabel(v, zone) : momentLabel(v, zone)) : NOTHING)
}

/** Writes the values of a column as a table shows them: in full, times in the zone of the reader and as days alone when each one starts a day, a dash where nothing was measured. */
export const teller = (
  { kind, say }: ChartColumn,
  values: readonly ChartCell[],
  zone: string,
): ((v: ChartCell | undefined) => string) => {
  const number =
    kind === 'time'
      ? timed(values, zone)
      : (say ?? ((v: number) => exact(kind === 'text' ? 'count' : kind, v)))
  return (v) =>
    typeof v === 'number'
      ? Number.isFinite(v)
        ? number(v)
        : NOTHING
      : v === undefined || v === ''
        ? NOTHING
        : (v ?? NOTHING)
}
