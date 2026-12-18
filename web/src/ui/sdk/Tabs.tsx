import { Tabs as Root, TabsIndicator, TabsList, TabsTab } from '@ui-sdk/react/tabs'
import { tabIds, type TabItem, type TabsProps } from '../Tabs'

export { tabIds, type TabItem, type TabsProps }

export const Tabs = <T extends string>({ label, base, value, tabs, onChange }: TabsProps<T>) => (
  <Root
    value={value}
    onValueChange={(next) => {
      const hit = tabs.find((t) => t.value === next)
      if (hit) onChange(hit.value)
    }}
  >
    <TabsList aria-label={label}>
      {tabs.map((t) => {
        const ids = tabIds(base, t.value)
        return (
          <TabsTab key={t.value} value={t.value} id={ids.tab} aria-controls={ids.panel}>
            {t.label}
            {t.count ? <span data-slot="tab-count">{t.count}</span> : null}
          </TabsTab>
        )
      })}
      <TabsIndicator />
    </TabsList>
  </Root>
)
