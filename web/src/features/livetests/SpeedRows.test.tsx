import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import demoProfile from '../../../public/demo/tests/profile.json'
import { speedLists } from '../../app/route'
import { rankOf } from '../e2e/heads.fixture'
import { speedKey } from './derive'
import { PackageRows, SpeedRows, type TestsBySpeed } from './SpeedRows'
import { readProfile } from './types'

vi.stubGlobal('location', { pathname: '/tests/speed', search: '' })

const profile = readProfile(demoProfile)
const lists = speedLists.filter((l): l is TestsBySpeed => l !== 'packages')

const draw = (list: TestsBySpeed, open?: string): string =>
  renderToStaticMarkup(
    <SpeedRows
      rows={profile[list]}
      list={list}
      label="Tests"
      fleet
      to={(r) => `/tests/speed?open=${encodeURIComponent(speedKey(r))}`}
      open={open}
      note={{ count: String(profile[list].length), about: 'About the list.' }}
    />,
  )

describe('SpeedRows', () => {
  it('has the figure that orders each list at its end, at every width', () => {
    expect(Object.fromEntries(lists.map((l) => [l, rankOf(draw(l))]))).toEqual({
      slowest: 'Slowest 5%',
      variable: 'Spread',
      regressions: 'Slower by',
      failing: 'Failed',
    })
  })

  it('says a change in percent of the time before, and by how many seconds', () => {
    const out = draw('regressions')
    expect(out).toContain('TestSchedulerFanout')
    expect(out).toMatch(/\+6\d%/)
    expect(out).not.toMatch(/\+\d{4}%/)
  })

  it('marks the row that is open, and every row opens its own test', () => {
    const [first, second] = profile.slowest
    if (!first || !second) throw new Error('the sample has no two tests')
    const out = draw('slowest', speedKey(second))
    expect(out.match(/<tr class="is-open"/g)).toHaveLength(1)
    expect(out.match(/<a [^>]*row-link/g)).toHaveLength(profile.slowest.length)
  })
})

describe('PackageRows', () => {
  it('has the share that orders it at its end', () => {
    const out = renderToStaticMarkup(
      <PackageRows packages={profile.packages} label="Packages" fleet note={{}} />,
    )
    expect(rankOf(out)).toBe('Share')
  })

  it('are facts and open nothing', () => {
    const out = renderToStaticMarkup(
      <PackageRows packages={profile.packages} label="Packages" fleet note={{}} />,
    )
    expect(out).toContain('internal/plan')
    expect(out).not.toContain('<a ')
  })
})
