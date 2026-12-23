import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../app/address.fixture'
import { panelParam, shareLink } from './panelLink'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the link to a panel', () => {
  it('keeps the page as it is on screen, with its filters and the time range', () => {
    openBrowser('/cost?by=job&range=7d')
    expect(shareLink('cost-by-day')).toBe('https://ci.example/cost?by=job&panel=cost-by-day&range=7d')
  })

  it('names the panel it leads to', () => {
    openBrowser('/cost?panel=cost-by-day&range=7d')
    expect(panelParam()).toBe('cost-by-day')
  })
})
