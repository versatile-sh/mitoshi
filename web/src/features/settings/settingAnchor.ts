import { useCallback, useEffect, useRef } from 'react'
import { place } from '../../app/address'
import { go } from '../../app/navigate'
import { parseRoute, usePlace } from '../../app/route'
import { EASE, scrollBehavior } from '../../lib/motion'
import { settingHref, type SettingEntry } from './settingIndex'

const FLASH_MS = 1600
const CONTROLS =
  'input:not(:disabled), select:not(:disabled), button:not(:disabled), textarea:not(:disabled), a[href]'

/** The element id of a setting, which the search and a link with `?at=` go to. */
export const settingId = (id: string): string => `set-${id}`

/** The row of a setting, while it is on the page. */
export const settingRow = (id: string): HTMLElement | null => document.getElementById(settingId(id))

/** The control of a row, or a link in its help where it has none. */
export const settingControl = (row: HTMLElement | null): HTMLElement | null =>
  row?.querySelector('.st-control')?.querySelector<HTMLElement>(CONTROLS) ??
  row?.querySelector<HTMLElement>(CONTROLS) ??
  null

/** Brings a setting into view, puts the focus on its control and lights the row for a moment. */
export const showSetting = (row: HTMLElement): void => {
  row.scrollIntoView({ block: 'center', behavior: scrollBehavior() })
  settingControl(row)?.focus({ preventScroll: true })
  if (typeof row.animate === 'function')
    row.animate([{ opacity: 1 }, { opacity: 1, offset: 0.4 }, { opacity: 0 }], {
      duration: FLASH_MS,
      easing: EASE.settle,
      pseudoElement: '::after',
    })
}

/** The ref of an answer that arrives under its form: scrolls as little as it takes to have it in view. */
export const showAnswer = (answer: HTMLElement | null): void =>
  answer?.scrollIntoView({ block: 'nearest', behavior: scrollBehavior() })

/** Goes to a setting, and shows its row again when the address names it already. */
export const openSetting = (setting: Pick<SettingEntry, 'tab' | 'id'>): void => {
  const to = settingHref(setting)
  const row = setting.id && place() === to ? settingRow(setting.id) : null
  if (row) showSetting(row)
  else go(to)
}

/** The setting that the address names with `?at=`, or with the `?open=` of an older link. */
export const useSettingAt = (): string | null => {
  const route = parseRoute(usePlace())
  if (route.name !== 'settings') return null
  const asked = new URLSearchParams(route.query)
  return asked.get('at') ?? asked.get('open')
}

/** The ref of a row, which shows itself once when the address names it, however late the row arrives. */
export const useShownSetting = (id: string): ((row: HTMLElement | null) => void) => {
  const row = useRef<HTMLElement>(null)
  const found = useSettingAt() === id
  useEffect(
    function showWhenNamed() {
      if (found && row.current) showSetting(row.current)
    },
    [found],
  )
  return useCallback((el: HTMLElement | null) => {
    row.current = el
  }, [])
}
