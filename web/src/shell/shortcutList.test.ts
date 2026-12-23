import { describe, expect, it } from 'vite-plus/test'
import { navPages } from './nav'
import { shortcutGroups } from './shortcutList'
import { PAGE_KEYS } from './shortcuts'

const rowsOf = (title: string, mac = false) => shortcutGroups(mac).find((g) => g.title === title)?.rows ?? []

const keysOf = (mac: boolean): string[] => shortcutGroups(mac).flatMap((g) => g.rows.flatMap((r) => r.keys))

describe('the sheet of shortcuts', () => {
  it('names every page a key opens as the menu does', () => {
    const rows = rowsOf('Go to')
    expect(rows.map((r) => r.keys[1])).toEqual(Object.keys(PAGE_KEYS))
    const names = navPages.map((p) => p.label)
    for (const { text } of rows) expect(names).toContain(text)
  })

  it('names the keys as the keyboard of the reader does', () => {
    expect(keysOf(false)).toEqual(expect.arrayContaining(['Ctrl', 'Alt', 'F10']))
    expect(keysOf(true)).toEqual(expect.arrayContaining(['⌘', 'Option']))
    for (const key of ['Ctrl', 'Alt', 'F10']) expect(keysOf(true)).not.toContain(key)
  })

  it('tells two rows of a group apart by what they do', () => {
    for (const { title, rows } of shortcutGroups(false))
      expect(new Set(rows.map((r) => r.text)).size, title).toBe(rows.length)
  })
})
