import { Segmented } from './Segmented'
import { Tabs, type TabItem } from './Tabs'

/** A tab that can hold several views of the same thing; its own value is the view it opens on. */
export type TabSection<T extends string> = TabItem<T> & { views?: TabItem<T>[] }

const holds = <T extends string>(s: TabSection<T>, value: T): boolean =>
  s.value === value || (s.views ?? []).some((v) => v.value === value)

/** The tab a view belongs to, whose ids tie the strip to the panel on screen. */
export const sectionOf = <T extends string>(sections: readonly TabSection<T>[], value: T): T =>
  sections.find((s) => holds(s, value))?.value ?? value

export type SectionTabsProps<T extends string> = {
  label: string
  base: string
  value: T
  sections: TabSection<T>[]
  onChange: (v: T) => void
}

/** The tabs of a page, with a switch at the end of the strip when the open tab holds more than one view. */
export const SectionTabs = <T extends string>({
  label,
  base,
  value,
  sections,
  onChange,
}: SectionTabsProps<T>) => {
  const open = sections.find((s) => holds(s, value))
  const views = open?.views ?? []
  return (
    <div className="section-tabs">
      <Tabs label={label} base={base} value={open?.value ?? value} tabs={sections} onChange={onChange} />
      {open && views.length > 1 ? (
        <Segmented
          label={`${open.label}: view`}
          value={value}
          options={views.map((v) => ({ value: v.value, label: v.count ? `${v.label} ${v.count}` : v.label }))}
          onChange={onChange}
        />
      ) : null}
    </div>
  )
}
