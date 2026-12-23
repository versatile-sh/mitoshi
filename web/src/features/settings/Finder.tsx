import { useState } from 'react'
import { place } from '../../app/address'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { rank } from '../../shell/palette'
import { sessionOf } from '../../shell/session'
import { useViewport } from '../../shell/useViewport'
import { Palette, SearchTrigger, type PaletteItem } from '../../ui'
import { useSettingsQuery } from './api'
import { settingId, showSetting } from './settingAnchor'
import { placeOf, settingEntries, settingHref, type SettingEntry } from './settingIndex'
import { settingsTabInfo } from './tabs'

const LIMIT = 40

const PLACEHOLDER = 'Find a setting'

const open = (entry: SettingEntry): void => {
  const to = settingHref(entry)
  const row = entry.id && place() === to ? document.getElementById(settingId(entry.id)) : null
  if (row) showSetting(row)
  else go(to)
}

const itemOf = (entry: SettingEntry, group: string): PaletteItem => ({
  id: `${entry.tab}:${entry.id ?? ''}`,
  group,
  label: entry.label,
  detail: placeOf(entry),
  icon: settingsTabInfo(entry.tab).icon,
  onSelect: () => open(entry),
})

/** The settings that answer a search, the best first; with nothing typed, the sections. */
export const findSettings = (entries: readonly SettingEntry[], query: string): SettingEntry[] =>
  query.trim() === ''
    ? entries.filter((e) => e.id === undefined)
    : entries
        .flatMap((entry) => {
          const score = rank(query, entry.label, `${settingsTabInfo(entry.tab).label} ${entry.words}`)
          return score === null ? [] : [{ entry, score }]
        })
        .toSorted((a, b) => a.score - b.score)
        .slice(0, LIMIT)
        .map((s) => s.entry)

const triggerId = 'find-a-setting'

/** The search over every setting; choosing one opens its section and shows its row. */
export const Finder = () => {
  const [shown, setShown] = useState(false)
  const [query, setQuery] = useState('')
  const { isAdmin, adminAi, mode } = sessionOf(useConfig())
  const { data } = useSettingsQuery()
  const wide = useViewport() !== 'narrow'
  const entries = shown ? settingEntries({ isAdmin, adminAi, isLocal: mode === 'local' }, data) : []
  return (
    <>
      <SearchTrigger
        id={triggerId}
        label={PLACEHOLDER}
        placeholder={PLACEHOLDER}
        aria-haspopup="dialog"
        aria-expanded={shown}
        onClick={() => {
          setQuery('')
          setShown((was) => !was)
        }}
      />
      <Palette
        open={shown}
        onClose={() => setShown(false)}
        label={PLACEHOLDER}
        placeholder="Name of a setting, or what it does"
        query={query}
        onQuery={setQuery}
        items={findSettings(entries, query).map((e) =>
          itemOf(e, query.trim() === '' ? 'Sections' : 'Settings'),
        )}
        emptyText="No setting has that name. Try another word for what it does."
        placement={wide ? { kind: 'anchored', to: `#${triggerId}`, side: 'bottom' } : { kind: 'sheet' }}
      />
    </>
  )
}
