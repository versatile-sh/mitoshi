import { describe, expect, it } from 'vite-plus/test'
import css from './alerting.css?raw'

const bodyOf = (selector: string): string => {
  const escaped = selector.replaceAll('.', String.raw`\.`)
  const found = new RegExp(String.raw`(?:^|\})\n${escaped} \{([^}]*)\}`).exec(css)
  expect(found, `${selector} has a rule of its own`).not.toBeNull()
  return found?.[1] ?? ''
}

describe('threshold sections', () => {
  it('pin their grid to one track the width of the panel, so a table or a YAML line never widens it', () => {
    for (const selector of ['.al-sections', '.al-section', '.al-yaml .collapse'])
      expect(bodyOf(selector)).toContain('grid-template-columns: minmax(0, 1fr)')
  })
})
