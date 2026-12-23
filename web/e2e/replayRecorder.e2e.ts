import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises'
import { env } from 'node:process'
import { expect, test, type Page } from '@playwright/test'
import { serveSite } from './replay/serve'

type Line = Record<string, unknown> & { type: string }
type Part = { spec: string; title: string[]; retry: number; text: string; last: boolean }
type Step = { page: (when: string, seen?: object) => void; end: (error?: unknown) => void }
type Recorder = {
  cypress: (options?: object) => void
  start: (options?: object) => void
  look: (options?: object) => { page: object; news: object[] }
  rest: () => Promise<object[]>
  record: (about?: object) => {
    add: (news: object[]) => void
    step: (about: object) => Step
    source: (file: string, text: string) => void
    text: () => string
  }
}
type Chain = Record<string, (...args: unknown[]) => Chain>

declare const MitoshiReplay: Recorder
declare const tellTimes: () => void
declare const Cypress: { sent: [string, Part][]; currentRetry: number }
declare const cy: Chain

type Helper = {
  recordTest: (
    run: (body: string) => Promise<unknown>,
    about: object,
  ) => {
    step: (name: string, target: string | undefined, act: () => Promise<unknown>) => Promise<unknown>
    save: (file: string) => Promise<void>
  }
}

const RECORDER = new URL('../public/replay/mitoshi-replay.js', import.meta.url)
const DOCUMENT = new URL('../../docs/REPLAY.md', import.meta.url)
const KEEP = env['KEEP_RECORDINGS']
const TITLE = ['Checkout', 'pays with a saved card']

const linesOf = (text: string): Line[] =>
  text
    .split('\n')
    .filter(Boolean)
    .map((line) => JSON.parse(line) as Line)

const stepsOf = (lines: Line[]): string[] => {
  const ends = new Map(lines.filter((l) => l.type === 'end').map((l) => [l['id'], l['error']]))
  return lines
    .filter((l) => l.type === 'step')
    .map((l) => [l['kind'], l['name'], l['target'], ends.get(l['id']) ? '!' : ''].filter(Boolean).join(' '))
}

const askedIn = (lines: Line[]): string[] =>
  lines
    .filter((l) => l.type === 'request')
    .map((l) => `${String(l['method'])} ${new URL(String(l['url'])).pathname}`)
    .sort()

const repeated = (list: string[]) => list.filter((one, i) => list.indexOf(one) !== i)

const keep = async (name: string, text: string) => {
  if (!KEEP) return
  await mkdir(KEEP, { recursive: true })
  await writeFile(`${KEEP}/${name}`, text.replace(/127\.0\.0\.1:\d+/g, '127.0.0.1:4173'))
}

const restOf = (page: Page) => page.evaluate(async () => (await MitoshiReplay.rest()) as Line[])

const attemptsOf = async (page: Page): Promise<Part[]> => {
  const files: Part[] = []
  let text = ''
  for (const [task, part] of await page.evaluate(() => Cypress.sent)) {
    expect(task).toBe('mitoshi:replay')
    text += part.text
    if (!part.last) continue
    files.push({ ...part, text })
    text = ''
  }
  return files
}

/** Makes the browser tell the times of its requests `ms` later, as it does on a busy machine. */
const tellTimesLate = (ms: number) => {
  globalThis.PerformanceObserver = class extends PerformanceObserver {
    constructor(tell: PerformanceObserverCallback) {
      super((list, observer) => void setTimeout(() => tell(list, observer), ms))
    }
  }
}

/** Holds what the browser tells of its requests until the page calls `tellTimes`. */
const holdTimes = () => {
  const held: (() => void)[] = []
  globalThis.PerformanceObserver = class extends PerformanceObserver {
    constructor(tell: PerformanceObserverCallback) {
      super((list, observer) => void held.push(() => tell(list, observer)))
    }
  }
  const tellTimes = () => {
    for (const tell of held.splice(0)) tell()
  }
  Object.assign(globalThis, { tellTimes })
}

/** Makes the browser tell of the icon it loads for its tab, as a Chrome with windows does: the address of the page's own icon and the usual one. */
const tellOfTheIcon = () => {
  const icon = (entry: PerformanceEntry, name: string) => ({
    ...(entry.toJSON() as object),
    name,
    initiatorType: 'other',
    transferSize: 0,
  })
  globalThis.PerformanceObserver = class extends PerformanceObserver {
    constructor(tell: PerformanceObserverCallback) {
      super((list, observer) => {
        const told = list.getEntries().flatMap((entry) => {
          const usual = new URL('/favicon.ico', entry.name).href
          return entry.name.endsWith('/leaf.svg')
            ? [entry, icon(entry, entry.name), icon(entry, usual)]
            : [entry]
        })
        tell({ getEntries: () => told } as unknown as PerformanceObserverEntryList, observer)
      })
    }
  }
}

const runTest = async (page: Page, url: string, body: () => void, options?: object, retries = 0) => {
  await page.goto(`${url}/runner`)
  if (options) await page.evaluate((given) => MitoshiReplay.cypress(given), options)
  return page.evaluate<string[]>(`run(${JSON.stringify(TITLE)}, ${body.toString()}, ${retries})`)
}

const checkout = () => {
  cy['visit']!('/cart')
  cy['get']!('#items li')['should']!('have.length', 2)
  cy['get']!('[value="4242"]')['check']!()
  cy['get']!('[name=code]')['type']!('737-hunter2')
  cy['get']!('[name=note]')['type']!('Ring twice')
  cy['greet']!('someone@example.org')
  cy['contains']!('button', 'Pay')['click']!()
  cy['get']!('#status')['should']!('have.text', 'Payment accepted')
}

test.describe('the recorder of a browser test', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'the recorder does not depend on the size of the window')
  })

  test('writes one file for each attempt of a failed test', async ({ page }) => {
    const site = await serveSite()
    expect(await runTest(page, site.url, checkout, {}, 1)).toEqual(['failed', 'failed'])
    const files = await attemptsOf(page)
    await keep('cypress.replay.ndjson', files[0]?.text ?? '')
    expect(files.map(({ spec, title, retry }) => [spec, title, retry])).toEqual([
      ['cypress/e2e/checkout.cy.js', TITLE, 0],
      ['cypress/e2e/checkout.cy.js', TITLE, 1],
    ])
    for (const { text } of files) {
      const lines = linesOf(text)
      expect(stepsOf(lines)).toEqual([
        'action visit /cart',
        'action get #items li',
        'assert should have.length 2 li',
        'action get [value="4242"]',
        'action check input[name="card"]',
        'action get [name=code]',
        'action type "••••••••" input[name="code"]',
        'action get [name=note]',
        'action type "Ring twice" input[name="note"]',
        'action greet',
        'action contains button Pay',
        'action click button "Pay"',
        'action get #status',
        'assert should have.text "Payment accepted" p#status !',
      ])
      expect(lines[0]).toMatchObject({
        type: 'replay',
        format: 'mitoshi.replay/1',
        tool: 'cypress',
        version: '16.4.0',
      })
      expect(lines.at(-1)?.type).toBe('done')
      const place = { file: 'cypress/e2e/checkout.cy.js', line: 21 }
      expect(lines.findLast((l) => l.type === 'step')).toMatchObject(place)
      for (const secret of ['737', 'hunter2', 'someone@example.org']) expect(text).not.toContain(secret)
      expect(lines.filter((l) => l.type === 'console').map((l) => l['text'])).toContain(
        'Payment pay_1042 sent',
      )
      const asked = askedIn(lines)
      const some = ['GET /api/cart', 'GET /api/offers', 'GET /cart', 'GET /shop.css', 'POST /api/payments']
      expect(asked).toEqual(expect.arrayContaining(some))
      expect(repeated(asked)).toEqual([])
      const cart = lines.find((l) => l.type === 'request' && String(l['url']).endsWith('/api/cart'))
      expect(cart).toMatchObject({ status: 200, size: 169, timing: { tls: -1 } })
    }
    site.close()
  })

  test('waits for the times of a request that come late', async ({ page }) => {
    const site = await serveSite()
    await page.addInitScript(tellTimesLate, 400)
    await runTest(page, site.url, checkout, {})
    const [file] = await attemptsOf(page)
    const lines = linesOf(file?.text ?? '')
    expect(askedIn(lines)).toEqual(expect.arrayContaining(['GET /api/cart', 'GET /api/offers']))
    expect(repeated(askedIn(lines))).toEqual([])
    const cart = lines.find((l) => l.type === 'request' && String(l['url']).endsWith('/api/cart'))
    expect(cart).toMatchObject({ status: 200, size: 169 })
    site.close()
  })

  test('takes the late times of a request it has told of for no other request', async ({ page }) => {
    const site = await serveSite()
    await page.addInitScript(holdTimes)
    await page.addInitScript({ content: `${await readFile(RECORDER, 'utf8')};MitoshiReplay.start()` })
    await page.goto(`${site.url}/cart`)
    await expect(page.locator('#items li')).toHaveCount(2)
    const first = askedIn(await restOf(page))
    await page.evaluate(() => tellTimes())
    const then = askedIn(await restOf(page))
    expect(first).toContain('GET /api/cart')
    expect(then).toContain('GET /shop.css')
    expect(repeated([...first, ...then])).toEqual([])
    site.close()
  })

  test('leaves out the icon that the browser loads for its tab', async ({ page }) => {
    const site = await serveSite()
    await page.addInitScript(tellOfTheIcon)
    await page.addInitScript({ content: `${await readFile(RECORDER, 'utf8')};MitoshiReplay.start()` })
    await page.goto(`${site.url}/cart`)
    await expect(page.locator('#items li')).toHaveCount(2)
    const asked = askedIn(await restOf(page))
    expect(asked.filter((one) => /leaf|favicon/.test(one))).toEqual(['GET /leaf.svg'])
    site.close()
  })

  test('leaves the page and the server as they are', async ({ page }) => {
    const visit = () => {
      cy['visit']!('/gallery')
      cy['get']!('#photo')
      cy['visit']!('/deep/notes')
      cy['get']!('#note')['should']!('have.text', 'A note from the server')
      cy['get']!('#old')['should']!('have.text', 'A note from the server')
    }
    const asked: string[][] = []
    for (const options of [undefined, { keep: 'all' }]) {
      const site = await serveSite()
      expect(await runTest(page, site.url, visit, options)).toEqual(['passed'])
      asked.push(site.asked.filter((one) => one !== 'GET /favicon.ico').sort())
      site.close()
    }
    expect(asked[1]).toEqual(asked[0])
    const [file] = await attemptsOf(page)
    expect(linesOf(file?.text ?? '').filter((l) => l.type === 'resource').length).toBeGreaterThan(2)
  })

  test('keeps a test that passed only when it was tried again', async ({ page }) => {
    const site = await serveSite()
    await runTest(page, site.url, () => cy['visit']!('/cart'), {})
    expect(await attemptsOf(page)).toEqual([])
    const late = () => {
      cy['visit']!('/cart')
      cy['get']!('#items li')['should']!('have.length', Cypress.currentRetry + 1)
    }
    expect(await runTest(page, site.url, late, {}, 2)).toEqual(['failed', 'passed'])
    expect((await attemptsOf(page)).map((f) => f.retry)).toEqual([0, 1])
    site.close()
  })

  test('says what it left out and stays under its size', async ({ page }) => {
    const site = await serveSite()
    await runTest(page, site.url, checkout, { limits: { total: 20_000 } })
    const [file] = await attemptsOf(page)
    const lines = linesOf(file?.text ?? '')
    expect(file?.text.length).toBeLessThan(26_000)
    expect(lines.filter((l) => l.type === 'cut').map((l) => l['part'])).toContain('pages')
    expect(stepsOf(lines)).toHaveLength(14)
    expect(lines.at(-1)?.type).toBe('done')
    site.close()
  })

  test('hides what the configuration names, and a field that a silent command filled', async ({ page }) => {
    const site = await serveSite()
    const fill = () => {
      cy['visit']!('/gallery')
      cy['get']!('#name', { log: false })['type']!('Ada Lovelace 1815', { log: false })
      cy['get']!('#agree')['check']!()
      cy['get']!('#missing')
    }
    await runTest(page, site.url, fill, { mask: ['#rows', 'status-card'] })
    const [file] = await attemptsOf(page)
    const text = file?.text ?? ''
    for (const secret of ['Lovelace', '1815', 'Row 40', 'Slotted text', 'abc123'])
      expect(text).not.toContain(secret)
    expect(text).toContain('••• ••')
    const steps = [
      'action visit /gallery',
      'action get #agree',
      'action check input#agree',
      'action get #missing !',
    ]
    expect(stepsOf(linesOf(text))).toEqual(steps)
    site.close()
  })

  test('works as a plain script in the page', async ({ page }) => {
    const site = await serveSite()
    const script = await readFile(RECORDER, 'utf8')
    await import(RECORDER.href)
    const { record } = (globalThis as unknown as { MitoshiReplay: Recorder }).MitoshiReplay
    const tape = record({ tool: 'webdriverio', version: '9.20.0', browser: 'chrome' })
    await page.addInitScript({ content: `${script};MitoshiReplay.start({ mask: ['.price'] })` })
    const look = async (target?: string) => {
      const { page: seen, news } = await page.evaluate(
        (selector) => MitoshiReplay.look({ target: selector && document.querySelector(selector) }),
        target,
      )
      tape.add(news)
      return seen
    }
    const step = async (name: string, target: string | undefined, act: () => Promise<unknown>) => {
      const one = tape.step({ kind: 'action', name, target })
      if (target) one.page('before', await look(target))
      const error = await act().then(
        () => undefined,
        (e: unknown) => e,
      )
      one.page('after', await look(target))
      one.end(error)
    }
    const confirm = () => (document.getElementById('dialog') as HTMLDialogElement).showModal()
    await step('navigateTo /gallery', undefined, () => page.goto(`${site.url}/gallery`))
    await step('click', '#row-40', () => page.click('#row-40'))
    await step('setValue', '#secret', () => page.fill('#secret', 'hunter2-secret'))
    await step('setValue', '#story', () => page.fill('#story', 'new </textarea> story'))
    await step('click', '#agree', () => page.check('#agree'))
    await step('execute', '#yes', () => page.evaluate(confirm))
    await step('click', '#end', () => page.click('#end', { timeout: 400 }))
    tape.add(await page.evaluate(() => MitoshiReplay.rest()))
    tape.source(
      'test/gallery.test.js',
      "it('shows the gallery', async () => {\n  await browser.url('/gallery')\n})\n",
    )
    const text = tape.text()
    await keep('gallery.replay.ndjson', text)
    for (const secret of ['hunter2', 'abc123']) expect(text).not.toContain(secret)
    const lines = linesOf(text)
    expect(stepsOf(lines).at(-1)).toBe('action click #end !')
    const uncaught = lines.filter((l) => l.type === 'console' && l['uncaught'])
    expect(uncaught.map((l) => String(l['text']).split('\n')[0])).toEqual(['TypeError: late failure'])
    expect(text.length).toBeLessThan(80_000)
    site.close()
  })

  test('works from any suite with the helper of the document', async ({ page }, info) => {
    const site = await serveSite()
    const [, helper = ''] =
      /```js\n(\/\/ replay\.mjs\n[\s\S]*?)```/.exec(await readFile(DOCUMENT, 'utf8')) ?? []
    await writeFile(info.outputPath('replay.mjs'), helper)
    await copyFile(RECORDER, info.outputPath('mitoshi-replay.js'))
    const { recordTest } = (await import(info.outputPath('replay.mjs'))) as Helper
    const about = { tool: 'puppeteer', browser: 'chrome', mask: ['.sums'] }
    const replay = recordTest((body) => page.evaluate(`(() => { ${body} })()`), about)
    await replay.step('goto /cart', undefined, () => page.goto(`${site.url}/cart`))
    await replay.step('fill', '[name=code]', () => page.fill('[name=code]', '737-hunter2'))
    const missing = replay.step('click', '#nothing', () => page.click('#nothing', { timeout: 200 }))
    await expect(missing).rejects.toThrow('Timeout')
    const file = info.outputPath('cart.replay.ndjson')
    await replay.save(file)
    const text = await readFile(file, 'utf8')
    const lines = linesOf(text)
    expect(stepsOf(lines)).toEqual([
      'action goto /cart',
      'action fill [name=code]',
      'action click #nothing !',
    ])
    expect(lines.filter((l) => l.type === 'page')).toHaveLength(6)
    expect(lines.at(-1)?.type).toBe('done')
    for (const secret of ['hunter2', '46.50']) expect(text).not.toContain(secret)
    site.close()
  })
})
