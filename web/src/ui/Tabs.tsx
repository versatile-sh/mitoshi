import { useEffect, useRef, type KeyboardEvent } from 'react'
import { focusedByKeyboard } from '../lib/keyboardFocus'
import { useFade } from './fade'
import { revealInline } from './reveal'
import { useSlide } from './slide'

export type TabItem<T extends string> = { value: T; label: string; count?: number | undefined }

export type TabsProps<T extends string> = {
  label: string
  base: string
  value: T
  tabs: TabItem<T>[]
  onChange: (v: T) => void
  onAim?: ((tabs: T[], pressed?: boolean) => void) | undefined
}

export const tabIds = (base: string, value: string) => ({
  tab: `${base}-tab-${value}`,
  panel: `${base}-panel-${value}`,
})

const MARK = ['::after'] as const

const beside = <T extends string>(tabs: TabItem<T>[], at: number): T[] =>
  [tabs.at(at - 1), tabs[(at + 1) % tabs.length]].flatMap((t) => (t ? [t.value] : []))

/** A strip of tabs; `onAim` hears which ones somebody is about to open, so that a page can have their data ready: the one under the pointer or pressed, and those beside the one that the keyboard is on. */
export const Tabs = <T extends string>({ label, base, value, tabs, onChange, onAim }: TabsProps<T>) => {
  const list = useRef<HTMLDivElement>(null)
  useSlide(list, '.tab.is-active', MARK, value)
  useFade(value, () => document.getElementById(tabIds(base, value).panel))
  const counts = tabs.map((t) => t.count ?? 0).join()
  useEffect(
    function keepActiveTabInStrip() {
      const strip = list.current
      if (!strip) return undefined
      const seen = new ResizeObserver(() => {
        const active = strip.querySelector<HTMLElement>('[aria-selected="true"]')
        if (active) revealInline(strip, active)
      })
      seen.observe(strip)
      return () => seen.disconnect()
    },
    [value, counts],
  )
  const move = (e: KeyboardEvent<HTMLDivElement>) => {
    const at = tabs.findIndex((t) => t.value === value)
    const next =
      e.key === 'ArrowRight'
        ? (at + 1) % tabs.length
        : e.key === 'ArrowLeft'
          ? (at - 1 + tabs.length) % tabs.length
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? tabs.length - 1
              : -1
    const target = tabs[next]
    if (!target) return
    e.preventDefault()
    onChange(target.value)
    list.current?.querySelector<HTMLElement>(`#${CSS.escape(tabIds(base, target.value).tab)}`)?.focus()
  }
  return (
    <div className="tabs" role="tablist" aria-label={label} ref={list} onKeyDown={move}>
      {tabs.map((t, i) => {
        const ids = tabIds(base, t.value)
        const on = t.value === value
        return (
          <button
            key={t.value}
            type="button"
            role="tab"
            id={ids.tab}
            aria-selected={on}
            aria-controls={ids.panel}
            tabIndex={on ? 0 : -1}
            className={on ? 'tab is-active' : 'tab'}
            onClick={() => onChange(t.value)}
            onPointerEnter={() => onAim?.([t.value])}
            onPointerLeave={() => onAim?.([])}
            onPointerDown={() => onAim?.([t.value], true)}
            onFocus={(e) => {
              if (focusedByKeyboard(e.currentTarget)) onAim?.(beside(tabs, i))
            }}
          >
            {t.label}
            {t.count ? <span className="tab-count mono">{t.count}</span> : null}
          </button>
        )
      })}
    </div>
  )
}
