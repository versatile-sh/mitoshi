import { describe, expect, it } from 'vite-plus/test'
import { columnsOf } from './columns'
import { prSummary } from './testData'
import type { PrSummary } from './types'

const checks = prSummary().checks

const failing: Partial<PrSummary> = {
  checks: {
    ...checks,
    total: 3,
    failure: 1,
    state: 'failure',
    required_failing: ['a job with a long name '.repeat(9)],
  },
}

const rem = (prs: PrSummary[], column: string, org = 'o'): number =>
  Number.parseFloat(String(Object.entries(columnsOf(prs, org)).find(([name]) => name === column)?.[1]))

const short = prSummary({ repo: 'o/a', title: 'Fix it', branch: 'fix', state: 'merged' })
const long = prSummary({
  ...short,
  title: 'Bump the group of actions from 5.6.0 to 5.6.1 in every directory '.repeat(3),
})

describe('columnsOf', () => {
  it('gives the title what the longest one of the list takes', () => {
    expect(rem([short, long], '--pr-title')).toBe(rem([long], '--pr-title'))
    expect(rem([long], '--pr-title')).toBeGreaterThan(rem([short], '--pr-title'))
  })

  it('counts the branch under the title too', () => {
    const branch = 'dependabot/github_actions/examples/workflows/actions/cache/restore-6.1.0'
    expect(rem([{ ...short, branch }], '--pr-title')).toBeGreaterThan((branch.length * 7.2) / 16)
  })

  it('asks for a narrow state column when every pull request is merged', () => {
    expect(rem([short, long], '--pr-state')).toBeLessThan(6)
  })

  it('asks for room for every failed check', () => {
    expect(rem([prSummary({ ...short, state: 'open', ...failing })], '--pr-state')).toBeGreaterThan(50)
  })

  it('leaves room for the owner and its picture outside the organization of the page', () => {
    expect(rem([short], '--pr-repo', 'elsewhere')).toBeGreaterThan(rem([short], '--pr-repo') + 1.5)
  })

  it('asks for nothing without pull requests', () => {
    expect(rem([], '--pr-title')).toBe(0)
  })
})
