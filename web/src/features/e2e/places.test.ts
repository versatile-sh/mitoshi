import { describe, expect, it } from 'vite-plus/test'
import { placesOf } from './places'
import { e2eTest } from './testData'

const net = e2eTest({ framework: 'go', project: '', spec: 'ex.com/vtc/net' })
const plan = e2eTest({ framework: 'go', project: '', spec: 'ex.com/vtc/plan' })
const chrome = e2eTest({ framework: 'playwright', project: 'chrome' })

describe('placesOf', () => {
  it('names the tool of each test when the list has several', () => {
    const p = placesOf(['playwright', 'go'], [chrome, net])
    expect(p.head).toBe('Stack')
    expect([p.text(chrome), p.text(net)]).toEqual(['Playwright · chrome', 'Go'])
    expect(p.whole(net)).toBe('Go · ex.com/vtc/net')
  })

  it('names the project when the tool has them', () => {
    const p = placesOf(['playwright'], [chrome])
    expect([p.head, p.text(chrome)]).toEqual(['Project', 'chrome'])
  })

  it('names the package without what every package starts with', () => {
    const p = placesOf(['go'], [net, plan])
    expect([p.head, p.text(net), p.whole(net)]).toEqual(['Package', 'net', 'ex.com/vtc/net'])
  })
})
