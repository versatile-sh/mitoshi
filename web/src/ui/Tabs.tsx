import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { count } from '../lib/format'
import { focusedByKeyboard } from '../lib/keyboardFocus'
import { useFade } from './fade'
import { Icon } from './Icon'
import { PopoverAt } from './PopoverAt'
import { revealInline } from './reveal'
import { useSlide } from './slide'

/** The things of one kind that a tab shows one at a time, such as the dashboards of a person. */
export type TabList = { label: string; children: (close: () => void) => ReactNode }

/** One tab. The open one with a `list` opens it at a further press, and has a small box that says so. */
export type TabItem<T extends string> = {
  value: T
  label: string
  count?: number | undefined
  list?: TabList | undefined
}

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

/** A strip of tabs; `onAim` hears which ones somebody is about to open, so that a page can have their data ready: the one under the pointer or pressed, and those beside the one that the keyboard is on.
 * The arrow down, or a press, opens the `list` of the tab that is open. */
export const Tabs = <T extends string>({ label, base, value, tabs, onChange, onAim }: TabsProps<T>) => {
  const list = useRef<HTMLDivElement>(null)
  const [listed, setListed] = useState<T | null>(null)
  const behind = tabs.find((t) => t.value === value)?.list
  useSlide(list, '.tab.is-active', MARK, value)
  useFade(value, () => document.getElementById(tabIds(base, value).panel))
  const words = tabs.map((t) => `${t.label} ${t.count ?? 0}`).join()
  useEffect(
    function keepActiveTabInStrip() {
      const strip = list.current
      if (!strip) return undefined
      const seen = new ResizeObserver(() => {
        const active = strip.querySelector<HTMLElement>('[aria-selected="true"]')
        if (active)
          revealInline(strip, active, parseFloat(getComputedStyle(strip).scrollPaddingInlineEnd) || 0)
      })
      seen.observe(strip)
      return () => seen.disconnect()
    },
    [value, words],
  )
  const move = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') setListed(null)
    if (behind && e.key === 'ArrowDown') {
      e.preventDefault()
      setListed(value)
      return
    }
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
    <>
      <div className="tabs" role="tablist" aria-label={label} ref={list} onKeyDown={move}>
        {tabs.map((t, i) => {
          const ids = tabIds(base, t.value)
          const on = t.value === value
          const opens = on && t.list !== undefined
          return (
            <button
              key={t.value}
              type="button"
              role="tab"
              id={ids.tab}
              aria-selected={on}
              aria-controls={ids.panel}
              {...(opens ? { 'aria-haspopup': 'dialog', 'aria-expanded': listed === value } : {})}
              tabIndex={on ? 0 : -1}
              className={['tab', on ? 'is-active' : '', opens ? 'has-list' : ''].filter(Boolean).join(' ')}
              onClick={() => {
                if (opens) setListed(listed === value ? null : value)
                else onChange(t.value)
              }}
              onPointerEnter={() => {
                if (t.list) PopoverAt.preload()
                onAim?.([t.value])
              }}
              onPointerLeave={() => onAim?.([])}
              onPointerDown={() => onAim?.([t.value], true)}
              onFocus={(e) => {
                if (t.list) PopoverAt.preload()
                if (focusedByKeyboard(e.currentTarget)) onAim?.(beside(tabs, i))
              }}
            >
              {t.list ? <span className="tab-name">{t.label}</span> : t.label}
              {t.count ? <span className="tab-count mono">{count(t.count)}</span> : null}
              {opens ? (
                <span className="tab-more">
                  <Icon name="chevron-down" size={12} />
                </span>
              ) : null}
            </button>
          )
        })}
      </div>
      {behind ? (
        <PopoverAt
          open={listed === value}
          at={tabIds(base, value).tab}
          label={behind.label}
          onClose={() => setListed(null)}
        >
          {behind.children}
        </PopoverAt>
      ) : null}
    </>
  )
}
