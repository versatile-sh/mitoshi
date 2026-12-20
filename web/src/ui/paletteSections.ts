import type { PaletteItem } from './Palette'

export type PaletteSection = { group: string; items: PaletteItem[] }

/** Cuts a ranked list into runs of the same group, in order; a group that the ranking interleaves with another comes back as several sections. */
export const paletteSections = (items: PaletteItem[]): PaletteSection[] =>
  items.reduce<PaletteSection[]>((acc, item) => {
    const last = acc[acc.length - 1]
    if (last && last.group === item.group) last.items.push(item)
    else acc.push({ group: item.group, items: [item] })
    return acc
  }, [])

/** A key for a section that no other section of the same list shares, even when the group repeats. */
export const paletteSectionKey = (section: PaletteSection): string =>
  `${section.group}:${section.items[0]?.id ?? ''}`
