import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../app/address.fixture'
import { closeLarge, largeLink, openLarge, panelParam, shareLink } from './panelLink'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the link to a panel', () => {
  it('keeps the page as it is on screen, with its filters and the time range', () => {
    openBrowser('/cost?by=job&range=7d')
    expect(shareLink('cost-by-day')).toBe('https://ci.example/cost?by=job&panel=cost-by-day&range=7d')
    expect(largeLink('cost-by-day')).toBe('https://ci.example/cost?by=job&viewPanel=cost-by-day&range=7d')
  })

  it('names the panel it leads to', () => {
    openBrowser('/cost?panel=cost-by-day&range=7d')
    expect(panelParam()).toBe('cost-by-day')
  })
})

describe('a panel that is open large', () => {
  it('stands in the address of its page, which is as before once it is closed', () => {
    const browser = openBrowser('/cost?by=job&range=7d')
    openLarge('cost-by-day')
    expect(browser.bar()).toBe('/cost?by=job&viewPanel=cost-by-day&range=7d')
    closeLarge()
    expect(browser.bar()).toBe('/cost?by=job&range=7d')
  })
})
