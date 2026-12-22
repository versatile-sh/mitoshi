import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import {
  fullReportFor,
  marksOf,
  Missing,
  OutcomeIcon,
  ResultBar,
  RowFlag,
  TermText,
  TestName,
  Took,
} from './parts'
import { e2eTest, totals } from './testData'
import { outcomes } from './types'

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const labels = (over: Parameters<typeof e2eTest>[0]): string[] => marksOf(e2eTest(over)).map((m) => m.label)

describe('marksOf', () => {
  it('says first if a failure is new, then that the test is broken', () => {
    expect(labels({ outcome: 'failed', failure: 'new', broken: true })).toEqual(['New', 'Broken'])
    expect(labels({ outcome: 'failed', failure: 'known' })).toEqual(['Known'])
    expect(labels({ outcome: 'failed', failure: 'unknown' })).toEqual(['No history'])
  })

  it('keeps the two signs of a flaky test apart, on any result', () => {
    expect(labels({ outcome: 'flaky', flaky_reasons: ['retry_in_run', 'mixed_on_commit'] })).toEqual([
      'On retry',
      'Mixed',
    ])
    expect(labels({ outcome: 'passed', flaky_reasons: ['mixed_on_commit'] })).toEqual(['Mixed'])
  })

  it('does not call a test that ran on several machines flaky', () => {
    expect(labels({ duplicate: true })).toEqual(['2+ machines'])
  })

  it('says last that a result is from an earlier attempt of the run', () => {
    expect(labels({ outcome: 'failed', failure: 'new', from_attempt: 1 })).toEqual(['New', 'From attempt 1'])
    expect(marksOf(e2eTest({ from_attempt: 2 }))[0]?.tip).toBe(
      'Its result is from attempt 2 of this run; this attempt has no newer one.',
    )
  })

  it('marks a pass that was expected to fail, and nothing on a plain pass', () => {
    expect(labels({ expected: 'failed', outcome: 'passed' })).toEqual(['Expected failure'])
    expect(labels({})).toEqual([])
  })
})

describe('OutcomeIcon', () => {
  it('names every outcome, so no state is colour alone', () => {
    const drawn = outcomes.map((o) => html(<OutcomeIcon outcome={o} />))
    for (const out of drawn) expect(out).toMatch(/role="img" aria-label="[A-Z][a-z ]+"/)
    const shapes = drawn.map((d) => d.slice(d.indexOf('<svg')))
    expect(new Set(shapes).size).toBe(outcomes.length)
  })
})

describe('ResultBar', () => {
  it('gives every count to a screen reader and shows the ones that matter', () => {
    const out = html(<ResultBar totals={totals({ tests: 12, passed: 9, failed: 2, skipped: 1 })} />)
    expect(out).toContain('2 failed, 1 skipped, 9 passed')
    expect(out).toContain('>2 failed<')
  })
})

describe('a fact the report does not carry', () => {
  it('reads n/a and tells how to get it', () => {
    const out = html(<Missing how="Upload the blob report." />)
    expect(out).toContain('n/a')
    expect(out).not.toMatch(/>0</)
  })

  it('is a time nothing measured, and a time of zero is still a time', () => {
    expect(html(<Took value={null} />)).toContain('n/a')
    expect(html(<Took value={0} />)).toBe('0ms')
  })

  it('names the reason and the way to a full report', () => {
    expect(fullReportFor({ framework: 'playwright', limited: true })).toMatch(/JUnit.*blob report/)
    expect(fullReportFor({ framework: 'cypress', limited: false })).toMatch(
      /Cypress did not.*cypress\.config\.js/,
    )
  })
})

describe('TestName', () => {
  const t = e2eTest({ title_path: ['Checkout', 'pays <b>now</b>'] })
  const line = (repo?: string): string =>
    html(<TestName test={t} to="#/x" meta="m" repo={repo} />)
      .replace(/^.*e2e-name-sub[^>]*>/s, '')
      .replace(/<[^>]+>/g, '')

  it('is one link for the whole row, with the title as text', () => {
    const out = html(<TestName test={t} to="#/x" meta="m" signs="New" />)
    expect(out.match(/<a /g)).toHaveLength(1)
    expect(out).toContain('row-link')
    expect(out).toContain('pays &lt;b&gt;now&lt;/b&gt;')
    expect(out).toContain('New · Checkout · chromium')
  })

  it('names its repository under it in a fleet list only', () => {
    expect(line('acme/shop')).toBe('acme/shop · Checkout · chromium')
    expect(line()).toBe('Checkout · chromium')
  })
})

describe('RowFlag', () => {
  it('is reached by keyboard and says what it means', () => {
    const out = html(
      <RowFlag icon="shield" tone="neutral" word="Quarantined">
        Set aside.
      </RowFlag>,
    )
    expect(out).toContain('tabindex="0"')
    expect(out).toContain('aria-label="Quarantined. Set aside."')
  })
})

describe('TermText', () => {
  it('turns colour codes into classes and markup into text', () => {
    const out = html(<TermText>{'\u001b[31mExpected\u001b[39m <img src=x onerror=alert(1)>'}</TermText>)
    expect(out).toContain('class="term-danger"')
    expect(out).toContain('&lt;img src=x onerror=alert(1)&gt;')
    expect(out).not.toContain('<img')
    expect(out).not.toContain('\u001b')
  })
})
