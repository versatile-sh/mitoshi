import { useCallback, useSyncExternalStore, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { count } from '../lib/format'
import { Segmented } from './Segmented'
import { Tabs, type TabItem, type TabsProps } from './Tabs'

/** A tab that can hold several views of the same thing; its own value is the view it opens on. */
export type TabSection<T extends string> = TabItem<T> & { views?: TabItem<T>[] }

const holds = <T extends string>(s: TabSection<T>, value: T): boolean =>
  s.value === value || (s.views ?? []).some((v) => v.value === value)

/** The tab a view belongs to, whose ids tie the strip to the panel on screen. */
export const sectionOf = <T extends string>(sections: readonly TabSection<T>[], value: T): T =>
  sections.find((s) => holds(s, value))?.value ?? value

const ends = new Map<string, HTMLElement>()
const watchers = new Set<() => void>()

const watchEnds = (changed: () => void): (() => void) => {
  watchers.add(changed)
  return () => void watchers.delete(changed)
}

const keepEnd = (base: string, el: HTMLElement | null): void => {
  if (el) ends.set(base, el)
  else ends.delete(base)
  for (const changed of watchers) changed()
}

/** Puts a control of the open tab at the end of the strip named `base`; without that strip it stays where it is. */
export const AtTabsEnd = ({ base, children }: { base: string; children: ReactNode }) => {
  const at = useSyncExternalStore(
    watchEnds,
    () => ends.get(base) ?? null,
    () => null,
  )
  return at ? createPortal(children, at) : children
}

export type SectionTabsProps<T extends string> = {
  label: string
  base: string
  value: T
  sections: TabSection<T>[]
  onChange: (v: T) => void
  onAim?: TabsProps<T>['onAim']
  tools?: ReactNode
  short?: boolean
}

/** The tabs of a page; at the end of the strip stand the `tools` that narrow the open tab and the switch between its views, in a row of their own when the tabs leave no room; `short` tools always stay in the strip and are icons on a phone. */
export const SectionTabs = <T extends string>({
  label,
  base,
  value,
  sections,
  onChange,
  onAim,
  tools,
  short = false,
}: SectionTabsProps<T>) => {
  const open = sections.find((s) => holds(s, value))
  const views = open?.views ?? []
  const end = useCallback((el: HTMLElement | null) => keepEnd(base, el), [base])
  const switches =
    open && views.length > 1 ? (
      <Segmented
        key={open.label}
        label={`${open.label}: view`}
        value={value}
        options={views.map((v) => ({
          value: v.value,
          label: v.count ? `${v.label} ${count(v.count)}` : v.label,
        }))}
        onChange={onChange}
      />
    ) : null
  return (
    <div className={short ? 'section-tabs is-short' : tools ? 'section-tabs has-tools' : 'section-tabs'}>
      <Tabs
        label={label}
        base={base}
        value={open?.value ?? value}
        tabs={sections}
        onChange={onChange}
        onAim={onAim}
      />
      <div className="section-tools">
        {short ? switches : null}
        {tools}
        {short ? null : switches}
        <span className="section-tabs-end" ref={end} />
      </div>
    </div>
  )
}
