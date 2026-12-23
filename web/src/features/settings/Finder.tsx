import { useCallback, useMemo, useState } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { prepare, readQuery, scoreOf } from '../../lib/match'
import { sessionOf } from '../../shell/session'
import { useViewport } from '../../shell/useViewport'
import { Palette, SearchTrigger, type PaletteItem } from '../../ui'
import { useSettingsQuery } from './api'
import { openSetting } from './settingAnchor'
import { placeOf, settingEntries, settingHref, type SettingEntry } from './settingIndex'
import { settingsTabInfo } from './tabs'

const LIMIT = 40

const PLACEHOLDER = 'Find a setting'

const itemOf = (entry: SettingEntry): PaletteItem => ({
  id: `${entry.tab}:${entry.id ?? ''}`,
  label: entry.label,
  detail: placeOf(entry),
  icon: settingsTabInfo(entry.tab).icon,
  to: settingHref(entry),
  onSelect: () => openSetting(entry),
})

/** The settings that answer a search, the best first; with nothing typed, the sections. */
export const findSettings = (entries: readonly SettingEntry[], text: string): SettingEntry[] => {
  const query = readQuery(text)
  if (query.words.length === 0) return entries.filter((e) => e.id === undefined)
  return entries
    .flatMap((entry) => {
      const found = { label: entry.label, detail: settingsTabInfo(entry.tab).label, about: entry.words }
      const score = scoreOf(query, prepare(found))
      return score === null ? [] : [{ entry, score }]
    })
    .toSorted((a, b) => a.score - b.score)
    .slice(0, LIMIT)
    .map((s) => s.entry)
}

const triggerId = 'find-a-setting'

/** The search over every setting; choosing one opens its section and shows its row. */
export const Finder = () => {
  const [shown, setShown] = useState(false)
  const { isAdmin, adminAi, mode } = sessionOf(useConfig())
  const { data } = useSettingsQuery()
  const wide = useViewport() !== 'narrow'
  const entries = useMemo(
    () => (shown ? settingEntries({ isAdmin, adminAi, isLocal: mode === 'local' }, data) : []),
    [shown, isAdmin, adminAi, mode, data],
  )
  const find = useCallback((text: string) => findSettings(entries, text).map(itemOf), [entries])
  return (
    <>
      <SearchTrigger
        id={triggerId}
        label={PLACEHOLDER}
        placeholder={PLACEHOLDER}
        aria-haspopup="dialog"
        aria-expanded={shown}
        onClick={() => setShown((was) => !was)}
      />
      <Palette
        open={shown}
        onClose={() => setShown(false)}
        label={PLACEHOLDER}
        placeholder="Name of a setting, or what it does"
        find={find}
        onGo={go}
        emptyText={(text) => `No setting is called “${text.trim()}”. Try another word for what it does.`}
        placement={wide ? { kind: 'anchored', to: `#${triggerId}`, side: 'bottom' } : { kind: 'sheet' }}
      />
    </>
  )
}
