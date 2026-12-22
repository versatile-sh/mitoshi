import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { FilterField } from '../../ui'
import { ListBar } from './ListBar'
import { ListRow } from './ListRow'

const at = vi.hoisted(() => ({ roomy: true }))

vi.mock('../../lib/media', async (original) => ({
  ...(await original<typeof import('../../lib/media')>()),
  useMedia: () => at.roomy,
}))

beforeEach(() => {
  at.roomy = true
})

const field = (key: string, value: string[] = []): FilterField => ({
  key,
  label: `The ${key}`,
  options: ['one', 'two'],
  value,
})

const draw = (filters: FilterField[], narrowed = false): string =>
  renderToStaticMarkup(
    <ListBar
      search={{ label: 'Search tests', q: undefined, onSearch: () => undefined }}
      filters={filters}
      onFilter={() => undefined}
      left="1 of 9 tests"
      narrowed={narrowed}
      onClear={() => undefined}
      more="More about the tests"
      menu={() => null}
    />,
  )

const chips = (html: string): number => [...html.matchAll(/class="chip-key">The /g)].length

describe('the bar over a list', () => {
  it('puts many filters behind one button and shows only the ones that are on', () => {
    const out = draw([field('result', ['one']), field('project'), field('spec'), field('tag')], true)
    expect(out).toContain('>Filters<')
    expect(chips(out)).toBe(1)
    expect(out).toContain('The result')
    expect(out).toContain('1 of 9 tests')
  })

  it('counts them in the button where a chip has no room', () => {
    at.roomy = false
    const out = draw([field('result', ['one']), field('project', ['two']), field('spec')], true)
    expect(out).toContain('>Filters 2<')
    expect(chips(out)).toBe(0)
  })

  it('folds nothing while a glance takes all of them, and offers no filter where there is none', () => {
    const two = draw([field('result'), field('project')])
    expect(chips(two)).toBe(2)
    expect(two).not.toContain('>Filters<')
    expect(draw([])).not.toContain('chip-key')
    expect(two).not.toContain('1 of 9 tests')
  })
})

const row = (to: string | null, end?: string) =>
  renderToStaticMarkup(
    <table>
      <tbody>
        <ListRow label="View" name="/cart" to={to} tip="/cart" {...(end ? { end } : {})} />
      </tbody>
    </table>,
  )

describe('a row of a list that opens beside itself', () => {
  it('has a chevron when it opens, and none when it does not', () => {
    expect(row('#/cart')).toContain('e2e-row-go')
    expect(row(null)).not.toContain('e2e-row-go')
  })

  it('keeps no room for a figure that it does not have', () => {
    expect(row('#/cart').match(/<td/g)).toHaveLength(1)
    expect(row('#/cart', '37%').match(/<td/g)).toHaveLength(2)
  })
})
