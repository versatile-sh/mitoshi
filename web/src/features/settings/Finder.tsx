import { useCallback, useMemo, useState } from 'react'
import { useConfig } from '../../app/config'
import { go } from '../../app/navigate'
import { readQuery } from '../../lib/match'
import { sessionOf } from '../../shell/session'
import { useViewport } from '../../shell/useViewport'
import { Palette, SearchTrigger, type PaletteItem } from '../../ui'
import { entryOf, ofOneKind } from '../search/entry'
import { explained, rank } from '../search/find'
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
export const findSettings = (settings: readonly SettingEntry[], text: string): PaletteItem[] => {
  const query = readQuery(text)
  if (query.words.length === 0) return settings.filter((s) => s.id === undefined).map(itemOf)
  const entries = settings.map((s) =>
    ofOneKind(entryOf({ ...itemOf(s), kind: 'Setting', fact: s.words, about: s.about })),
  )
  return rank(entries, query, LIMIT).map((entry) => explained(query, entry))
}

const triggerId = 'find-a-setting'

/** The search over every setting; choosing one opens its section and shows its row. */
export const Finder = () => {
  const [shown, setShown] = useState(false)
  const [near, setNear] = useState(false)
  const { isAdmin, adminAi, mode } = sessionOf(useConfig())
  const { data } = useSettingsQuery()
  const wide = useViewport() !== 'narrow'
  const entries = useMemo(
    () => (shown ? settingEntries({ isAdmin, adminAi, isLocal: mode === 'local' }, data) : []),
    [shown, isAdmin, adminAi, mode, data],
  )
  const find = useCallback((text: string) => findSettings(entries, text), [entries])
  return (
    <>
      <SearchTrigger
        id={triggerId}
        label={PLACEHOLDER}
        placeholder={PLACEHOLDER}
        aria-haspopup="dialog"
        aria-expanded={shown}
        onPointerEnter={() => setNear(true)}
        onFocus={() => setNear(true)}
        onClick={() => setShown((was) => !was)}
      />
      <Palette
        open={shown}
        warm={near}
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
