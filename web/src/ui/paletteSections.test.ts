import { describe, expect, it } from 'vite-plus/test'
import type { PaletteItem } from './Palette'
import { paletteSectionKey, paletteSections } from './paletteSections'

const item = (id: string, group: string): PaletteItem => ({
  id,
  group,
  label: id,
  icon: 'home',
  onSelect: () => {},
})

describe('paletteSections', () => {
  describe('with a ranking that interleaves two groups', () => {
    const sections = paletteSections([
      item('a', 'Pages'),
      item('b', 'Actions'),
      item('c', 'Pages'),
      item('d', 'Pages'),
      item('e', 'Actions'),
    ])

    it('cuts a new section at every change of group', () => {
      expect(sections.map((s) => [s.group, s.items.map((i) => i.id)])).toEqual([
        ['Pages', ['a']],
        ['Actions', ['b']],
        ['Pages', ['c', 'd']],
        ['Actions', ['e']],
      ])
    })

    it('gives every section a key of its own, so React never reuses a row of another section', () => {
      const keys = sections.map(paletteSectionKey)
      expect(new Set(keys).size).toBe(keys.length)
    })
  })

  describe('with an empty list', () => {
    it('has no section', () => {
      expect(paletteSections([])).toEqual([])
    })
  })
})
