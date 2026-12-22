import { useEffect, useRef, type KeyboardEvent } from 'react'
import { Carry, regionOf } from './Carry'
import { revealInline } from './reveal'
import { useSlide } from './slide'

export type TabItem<T extends string> = { value: T; label: string; count?: number | undefined }

export type TabsProps<T extends string> = {
  label: string
  base: string
  value: T
  tabs: TabItem<T>[]
  onChange: (v: T) => void
}

export const tabIds = (base: string, value: string) => ({
  tab: `${base}-tab-${value}`,
  panel: `${base}-panel-${value}`,
})

const MARK = ['::after'] as const

export const Tabs = <T extends string>({ label, base, value, tabs, onChange }: TabsProps<T>) => {
  const list = useRef<HTMLDivElement>(null)
  useSlide(list, '.tab.is-active', MARK, value)
  const counts = tabs.map((t) => t.count ?? 0).join()
  useEffect(
    function keepActiveTabInStrip() {
      const active = list.current?.querySelector<HTMLElement>('[aria-selected="true"]')
      if (list.current && active) revealInline(list.current, active)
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
      <Carry
        on={value}
        order={tabs.map((t) => t.value)}
        from={list}
        region={(strip) =>
          document.getElementById(tabIds(base, value).panel)?.parentElement ?? regionOf(strip)
        }
      />
      {tabs.map((t) => {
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
          >
            {t.label}
            {t.count ? <span className="tab-count mono">{t.count}</span> : null}
          </button>
        )
      })}
    </div>
  )
}
