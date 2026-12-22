import { describe, expect, it } from 'vite-plus/test'
import { placesOf } from './places'
import { e2eTest } from './testData'

const net = e2eTest({ framework: 'go', project: '', spec: 'ex.com/vtc/net' })
const plan = e2eTest({ framework: 'go', project: '', spec: 'ex.com/vtc/plan' })
const chrome = e2eTest({ framework: 'playwright', project: 'chrome' })

describe('placesOf', () => {
  it('names the tool of each test when the list has several', () => {
    const p = placesOf(['playwright', 'go'], [chrome, net])
    expect([p.text(chrome), p.text(net)]).toEqual(['Playwright · tests/cart.spec.ts · chrome', 'Go · net'])
    expect(p.whole(net)).toBe('Go · ex.com/vtc/net')
  })

  it('names the file whole, and the project when the tool has them', () => {
    expect(placesOf(['playwright'], [chrome]).text(chrome)).toBe('tests/cart.spec.ts · chrome')
  })

  it('names the package without what every package starts with', () => {
    const p = placesOf(['go'], [net, plan])
    expect([p.text(net), p.whole(net)]).toEqual(['net', 'ex.com/vtc/net'])
  })
})
