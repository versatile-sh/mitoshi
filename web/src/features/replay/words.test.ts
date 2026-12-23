import { describe, expect, it } from 'vite-plus/test'
import { count } from '../../lib/format'
import { homeOf, shortUrl } from './urls'
import { closedText, cutText, lackText, opensElsewhere } from './words'

describe('a part that a recording lacks', () => {
  it('names the option that adds it where the tool has one', () => {
    expect(lackText('pages', 'playwright')).toBe(
      'This recording has no pages. Set snapshots: true for the trace in the configuration of Playwright.',
    )
    expect(lackText('console', 'playwright')).toBe('This recording has no console messages.')
    expect(lackText('frames', 'cypress')).toBe('This recording has no pictures of the screen.')
  })

  it('says how much is there when the rest was cut', () => {
    expect(cutText('requests', 3000)).toBe(
      `Only the first ${count(3000)} requests are here: the recording holds more.`,
    )
  })
})

describe('a recording that will not open', () => {
  it('says why and what to do, with the words of the server only where they add something', () => {
    expect(closedText('unsupported', 'trace version 11 is not known')).toEqual({
      title: 'This recording cannot be read here',
      text: 'Trace version 11 is not known. Download it and open it on your machine.',
    })
    expect(closedText('expired', 'secret detail')?.text).not.toContain('secret')
  })

  it('leaves a failure that may pass to the button that tries again', () => {
    for (const code of ['not_ready', 'rate_limited', 'internal', '', 'constructor'])
      expect(closedText(code, ''), code).toBeNull()
  })

  it('is offered for a download when a person can still open it', () => {
    expect(['too_large', 'unsupported', 'damaged'].every(opensElsewhere)).toBe(true)
    expect(['expired', 'missing', 'disabled'].some(opensElsewhere)).toBe(false)
  })
})

describe('the address of a request', () => {
  it('is only its path at the home of the test, and has its host elsewhere', () => {
    const urls = [
      'http://shop.test/a',
      'http://shop.test/b?c=1',
      'https://cdn.test/x.js',
      'data:,x',
      'not a url',
    ]
    const home = homeOf(urls.map((url) => ({ url })))
    expect(home).toBe('http://shop.test')
    expect(urls.map((url) => shortUrl(url, home))).toEqual([
      '/a',
      '/b?c=1',
      'cdn.test/x.js',
      'data:,x',
      'not a url',
    ])
    expect(homeOf([])).toBe('')
  })
})
