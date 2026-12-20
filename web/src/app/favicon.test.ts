import { describe, expect, it } from 'vite-plus/test'
import brand from '../../../docs/site/scripts/brand-assets.ts?raw'
import panel from '../../public/favicon.svg?raw'

const constant = (name: string): string => {
  const m = new RegExp(`const ${name} = '(#[0-9a-f]{6})'`).exec(brand)
  if (!m?.[1]) throw new Error(`brand-assets.ts has no ${name}`)
  return m[1]
}

describe('panel favicon', () => {
  it('draws the site icon: ink tile with violet bars', () => {
    expect(panel).toContain(`fill="${constant('ink')}"`)
    expect(panel).toContain(`fill="${constant('iconViolet')}"`)
  })

  it('never falls back to the old black-on-white mark', () => {
    expect(panel).not.toContain('fill="#ffffff"')
  })
})
