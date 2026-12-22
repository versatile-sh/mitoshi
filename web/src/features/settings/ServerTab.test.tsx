import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { LocalSignIn, wholeNumberError } from './ServerTab'

describe('LocalSignIn', () => {
  it('says that a server on this machine asks for no account', () => {
    const out = renderToStaticMarkup(<LocalSignIn byLink={false} />)
    expect(out).toContain('no account and no password')
    expect(out).toContain('None')
  })

  describe('when the server may act on GitHub', () => {
    it('says that each browser opens one link once, and for how long', () => {
      const out = renderToStaticMarkup(<LocalSignIn byLink />)
      expect(out).toContain('no account and no password')
      expect(out).toContain('Once in each browser')
      expect(out).toContain('30 days')
    })
  })
})

describe('wholeNumberError', () => {
  it.each([
    ['15', ''],
    ['', 'Type a number from 1 to 3600.'],
    ['1.5', 'Only whole numbers.'],
    ['0', 'From 1 to 3600.'],
    ['3601', 'From 1 to 3600.'],
  ])('reads %j', (text, want) => {
    expect(wholeNumberError(text, 1, 3600)).toBe(want)
  })
})
