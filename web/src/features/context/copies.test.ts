import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../../app/address.fixture'
import { href, runHref } from '../../app/route'
import type { Failure } from '../diagnosis/types'
import { logHref } from './addresses'
import { aJob, aStep, aTest, aView, key } from './context.fixture'
import { copyOf, testName, type Reads } from './copies'
import type { Held } from './held'
import type { CopyKind } from './items'
import { thingAt } from './target'

const refused = () => Promise.reject(new Error('offline'))

const offline: Reads = { view: refused, causes: refused, failures: refused, log: refused, test: refused }

const copied = async (
  what: CopyKind,
  address: string,
  { held = {}, read = {}, line = '' }: { held?: Held; read?: Partial<Reads>; line?: string } = {},
): Promise<string> => {
  const thing = thingAt(address)
  if (!thing) throw new Error(`nothing at ${address}`)
  return copyOf(what, { thing, held, line }, { ...offline, ...read })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

const failure = (more: Partial<Failure>): Failure => ({
  id: 'f',
  job_id: 7,
  kind: 'test',
  title: 't',
  message: 'expected 1 to be 2',
  excerpt: null,
  hint: '',
  ...more,
})

describe('copyOf', () => {
  it('copies a link that keeps the settings of the page', async () => {
    openBrowser('/runs?status=failed&demo')
    expect(await copied('link', runHref(key))).toBe(`https://ci.example${runHref(key)}?demo`)
  })

  it('copies a line as it was read', async () => {
    expect(await copied('line', logHref(key, 7, { line: 3 }), { line: 'ok  cart 0.2s' })).toBe(
      'ok  cart 0.2s',
    )
  })

  it('copies the name of a repository and of a test', async () => {
    expect(await copied('name', href({ name: 'repo', repo: 'acme/web', tab: 'overview' }))).toBe('acme/web')
    const test = href({ name: 'e2e', repo: 'acme/web', test: 'abc' })
    expect(await copied('name', test, { held: { test: aTest } })).toBe('cart › adds a price')
    expect(await copied('name', test, { read: { test: async () => aTest } })).toBe('cart › adds a price')
  })
})

describe('the failing lines of a job', () => {
  const address = runHref(key, { tab: 'jobs', job: 7 })

  it('are what the diagnosis kept of every failure of that job', async () => {
    const failures = [
      failure({ excerpt: ['--- FAIL: TestCart', 'cart_test.go:9: got 1'] }),
      failure({ job_id: 1, job_ids: [1, 7] }),
      failure({ job_id: 9, message: 'of another job' }),
    ]
    expect(await copied('failing', address, { read: { failures: async () => failures } })).toBe(
      '--- FAIL: TestCart\ncart_test.go:9: got 1\n\nexpected 1 to be 2',
    )
  })

  it('come from the log when nothing was diagnosed', async () => {
    const log = 'building\n##[error]Process completed with exit code 1.\ndone'
    expect(await copied('failing', address, { read: { log: async () => log } })).toBe(
      'Process completed with exit code 1.',
    )
  })

  it('give a short reason when there are none', async () => {
    await expect(copied('failing', address, { read: { log: async () => 'all good' } })).rejects.toThrow(
      'No failing lines found',
    )
    await expect(copied('failing', address)).rejects.toThrow('The log of this job is not available')
  })
})

describe('the command of a step', () => {
  const address = logHref(key, 7, { step: 2 })
  const steps = [aStep(1, 'Checkout'), aStep(2, 'Unit tests')]
  const held = { view: aView([aJob(7, { step_views: steps })]) }
  const lines = [
    '##[group]Run actions/checkout@v5',
    'with:',
    '##[endgroup]',
    '##[group]Run pnpm test',
    'pnpm test',
    'shell: /usr/bin/bash -e {0}',
    '##[endgroup]',
  ]
  const read = { log: async () => lines.join('\n') }

  it('is read from the log of its job', async () => {
    expect(await copied('command', address, { held, read })).toBe('pnpm test')
  })

  it('gives a short reason for a step that runs an action', async () => {
    await expect(copied('command', logHref(key, 7, { step: 1 }), { held, read })).rejects.toThrow(
      'This step runs an action',
    )
  })

  it('gives a short reason when the log cannot be read', async () => {
    await expect(copied('command', address, { held })).rejects.toThrow('The log of this job is not available')
  })
})

describe('the command of a test', () => {
  const address = href({ name: 'e2e', repo: 'acme/web', test: 'abc' })

  it('runs only that test', async () => {
    expect(await copied('command', address, { held: { test: aTest } })).toBe(
      "npx vitest run src/cart.test.ts -t 'cart adds a price$'",
    )
  })

  it('gives a short reason for a tool without one', async () => {
    const test = { ...aTest, framework: 'junit' as const }
    await expect(copied('command', address, { read: { test: async () => test } })).rejects.toThrow(
      'No command runs this test alone',
    )
  })
})

describe('the results for an assistant', () => {
  it('start with what failed, as the button of the page does', async () => {
    const said = await copied('results', runHref(key), {
      read: { view: async () => aView(), failures: async () => [failure({ id: 'root' })] },
    })
    expect(said).toMatch(/^\{\s*"failures": \[\s*\{\s*"id": "root"/)
  })

  it('carry the analysis of the run, and say when its failed tests could not be read', async () => {
    const said: unknown = JSON.parse(
      await copied('results', runHref(key), { read: { view: async () => aView() } }),
    )
    expect(said).toMatchObject({ run: { repo: 'acme/web', id: 42 } })
    expect(said).toHaveProperty('tests.error')
  })
})

describe('testName', () => {
  it('falls back to the file of a test without titles', () => {
    expect(testName({ title_path: [], spec: 'cart.cy.ts' })).toBe('cart.cy.ts')
  })
})
