import { describe, expect, it } from 'vite-plus/test'
import { nameParts, shortName } from './longName'

describe('a long name of a repository', () => {
  it('is cut before a word near its end, so that the end tells it from its neighbours', () => {
    expect(nameParts('orders-api-platform-number-104')).toEqual(['orders-api-platform', '-number-104'])
    expect(nameParts('design-system-and-component-library-for-every-product-089')).toEqual([
      'design-system-and-component-library-for-every',
      '-product-089',
    ])
  })

  it('is cut anywhere when it has no words', () => {
    const name = 'a'.repeat(20) + 'b'.repeat(20)
    expect(nameParts(name).join('')).toBe(name)
    expect(nameParts(name)[1]).toHaveLength(14)
  })

  it('does not leave a last piece of a few letters alone', () => {
    expect(nameParts('company-website-frontend-app-v2')[1]).toBe('-app-v2')
  })

  it('is one piece when it is short', () => {
    expect(nameParts('web-shop')).toEqual(['web-shop', ''])
    expect(shortName('web-shop')).toBe('web-shop')
  })

  it('leaves out its middle in a line of text', () => {
    expect(shortName('orders-api-platform-number-104')).toBe('orders-api-…-number-104')
    expect(shortName('orders-api-platform-number-104')).not.toBe(shortName('orders-api-platform-number-105'))
  })
})
