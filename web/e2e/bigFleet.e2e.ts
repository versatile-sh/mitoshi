import { spawn, type ChildProcess } from 'node:child_process'
import { createHmac, randomUUID } from 'node:crypto'
import { existsSync } from 'node:fs'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { expect, test, type Page, type Request } from '@playwright/test'
import { seed } from './open'

const PROGRAM = path.resolve(process.env['MITOSHI_BIGFLEET'] ?? '../built/bigfleet')
const SECRET = 'a-secret-of-nobody-at-all'
const FEW = 9
const MANY = 1_000
const ELEMENTS = 20_000

/** The pages that are right for a thousand repositories, each with the most kilobytes of answers it may read there. A page joins once it is. */
const pages: Readonly<Record<string, number>> = {
  '/runs': 760,
  '/repos': 760,
  '/insights': 760,
  '/logs': 1_300,
}

type Company = { url: string; stop: () => Promise<void> }

type Row = { repo: string; run_id?: number; id: number }

const listening = (program: ChildProcess): Promise<string> =>
  new Promise((done, fail) => {
    let said = ''
    const hear = (chunk: Buffer) => {
      said += chunk.toString()
      const url = /listening on (http:\/\/[\d.:]+)/.exec(said)?.[1]
      if (url) done(url)
    }
    program.stdout?.on('data', hear)
    program.stderr?.on('data', hear)
    program.once('exit', (code) => fail(new Error(`the program ended with ${code}: ${said.slice(-600)}`)))
  })

const readJSON = async (url: string) => (await fetch(url)).json()

/** Starts the server of an invented company on a store that holds its last week, and waits until it answers for every repository. */
const startCompany = async (repos: number): Promise<Company> => {
  const dir = await mkdtemp(path.join(tmpdir(), 'bigfleet-'))
  const program = spawn(
    PROGRAM,
    ['--repos', `${repos}`, '--days', '7', '--history=false', '--pin', '--dir', dir],
    { stdio: ['ignore', 'pipe', 'pipe'], env: { ...process.env, MITOSHI_WEBHOOK_SECRET: SECRET } },
  )
  const url = await listening(program)
  await expect
    .poll(async () => (await readJSON(`${url}/api/fleet/runs?limit=1`)).repos, { timeout: 120_000 })
    .toBe(repos)
  return {
    url,
    stop: async () => {
      const ended = new Promise((done) => program.once('exit', done))
      program.kill()
      await ended
      await rm(dir, { recursive: true, force: true })
    },
  }
}

const pathOf = (r: Request) => new URL(r.url()).pathname

/** Listens to what a page asks of the server: every address with the size of its answer, until the page has asked nothing for a while, not even for a piece of its code. */
const listenTo = (page: Page) => {
  const sizes = new Map<string, number>()
  const open = new Set<Request>()
  let last = Date.now()
  const end = async (r: Request) => {
    if (!open.has(r)) return
    const body = await r
      .response()
      .then((response) => response?.body())
      .catch(() => undefined)
    const { pathname, search } = new URL(r.url())
    if (pathname.startsWith('/api/')) sizes.set(pathname + search, body?.length ?? 0)
    open.delete(r)
    last = Date.now()
  }
  page.on('request', (r) => {
    if (pathOf(r) === '/api/stream') return
    open.add(r)
    last = Date.now()
  })
  page.on('requestfinished', end)
  page.on('requestfailed', end)
  return {
    sizes,
    rest: () =>
      expect.poll(() => open.size === 0 && Date.now() - last > 1_500, { timeout: 45_000 }).toBe(true),
  }
}

/** Opens a page on its own and says what it cost: the different addresses it asked, the kilobytes of their answers and the elements it drew. */
const costOf = async (page: Page, url: string) => {
  const own = await page.context().newPage()
  await seed(own, 'dark')
  const heard = listenTo(own)
  await own.goto(url)
  await expect(own.getByRole('heading', { level: 1 }).first()).toBeAttached()
  await heard.rest()
  const elements = await own.locator('*').count()
  await own.close()
  const bytes = [...heard.sizes.values()].reduce((sum, n) => sum + n, 0)
  return { asked: [...heard.sizes.keys()].toSorted(), kilobytes: Math.round(bytes / 1024), elements }
}

const rows = (page: Page) => page.locator('#fleet-runs tbody tr')

const openRuns = async (page: Page, { url }: Company, query = '') => {
  await page.goto(`${url}/runs${query}`)
  await expect(rows(page).first()).toBeVisible({ timeout: 30_000 })
}

const toTheEnd = (page: Page) =>
  page.locator('#fleet-runs .cell-body').evaluate((box) => {
    box.scrollTo({ top: box.scrollHeight, behavior: 'instant' })
  })

/** Tells the server what GitHub tells it when a run begins. */
const beginRun = async ({ url }: Company, repo: string, title: string) => {
  const now = new Date().toISOString().replace(/\.\d+Z$/, 'Z')
  const body = JSON.stringify({
    action: 'in_progress',
    repository: { full_name: repo },
    workflow_run: {
      id: 99_000_000_001,
      run_number: 9_001,
      run_attempt: 1,
      workflow_id: 1,
      name: 'CI',
      display_title: title,
      event: 'push',
      status: 'in_progress',
      conclusion: null,
      head_branch: 'main',
      head_sha: 'a'.repeat(40),
      html_url: `https://github.com/${repo}/actions/runs/99000000001`,
      created_at: now,
      run_started_at: now,
      updated_at: now,
      actor: { login: 'ana' },
      repository: { full_name: repo },
    },
  })
  const signature = createHmac('sha256', SECRET).update(body).digest('hex')
  const answer = await fetch(`${url}/api/webhook`, {
    method: 'POST',
    body,
    headers: {
      'content-type': 'application/json',
      'x-github-event': 'workflow_run',
      'x-github-delivery': randomUUID(),
      'x-hub-signature-256': `sha256=${signature}`,
    },
  })
  expect(answer.status).toBe(202)
}

test.describe('a company with a thousand repositories', () => {
  test.describe.configure({ mode: 'default' })
  test.skip(
    !existsSync(PROGRAM) && !process.env['CI'],
    `build it first: go build -o built/bigfleet ./tools/bigfleet`,
  )

  let few: Company
  let many: Company

  test.beforeAll(async ({}, info) => {
    if (info.project.name !== '1440x900') return
    test.setTimeout(240_000)
    few = await startCompany(FEW)
    many = await startCompany(MANY)
  })

  test.afterAll(async () => {
    await few?.stop()
    await many?.stop()
  })

  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1440x900', 'one size is enough for a count')
    await seed(page, 'dark')
  })

  for (const [place, most] of Object.entries(pages))
    test(`${place} asks no more than with nine repositories, and has a bound`, async ({ page }, info) => {
      const small = await costOf(page, few.url + place)
      const large = await costOf(page, many.url + place)
      info.annotations.push({ type: 'cost', description: JSON.stringify({ small, large }) })
      expect(large.asked.length, large.asked.join('\n')).toBeLessThanOrEqual(small.asked.length + 1)
      expect(large.kilobytes, large.asked.join('\n')).toBeLessThanOrEqual(most)
      expect(large.elements).toBeLessThanOrEqual(ELEMENTS)
    })

  test('the list of runs grows as its reader scrolls, one request at a time, and says where it ends', async ({
    page,
  }) => {
    test.slow()
    await openRuns(page, many, '?range=7d')
    const asked: string[] = []
    page.on('request', (r) => {
      if (r.url().includes('/api/fleet/runs')) asked.push(new URL(r.url()).searchParams.get('limit') ?? '')
    })
    await expect(async () => {
      await toTheEnd(page)
      await expect(page.locator('.runs-end')).toContainText(/^The first 1,000 of [\d,]+ runs are shown\./, {
        timeout: 1_000,
      })
      expect(await rows(page).count()).toBeGreaterThanOrEqual(1_000)
    }).toPass({ timeout: 90_000 })
    expect(new Set(asked)).toEqual(new Set(['300', '1000']))
  })

  test('a filter offers a hundred values and finds the others when somebody types', async ({ page }) => {
    await openRuns(page, many)
    const all = (await readJSON(`${many.url}/api/fleet/options?limit=1000`)).branch
    const offered = (await readJSON(`${many.url}/api/fleet/options`)).branch.options
    const hidden: string = all.options.find((b: string) => !offered.includes(b))
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByRole('button', { name: /^Branch(?! type)/ }).click()
    await expect(page.getByText(/more, type to find one$/)).toBeVisible()
    expect(await page.getByRole('option').count()).toBeLessThanOrEqual(100)
    await page.getByRole('textbox', { name: 'Filter Branch' }).fill(hidden)
    await expect(page.getByRole('option', { name: hidden, exact: true })).toBeVisible()
  })

  test('a run that begins reaches the open list, and the list is asked for again a few times at most', async ({
    page,
  }) => {
    const heard = listenTo(page)
    await openRuns(page, many)
    await heard.rest()
    const [newest]: Row[] = (await readJSON(`${many.url}/api/fleet/runs?org=acme&limit=1`)).runs
    let asked = 0
    page.on('request', (r) => {
      if (r.url().includes('/api/fleet/runs')) asked++
    })
    await beginRun(many, newest?.repo ?? '', 'A change that has just begun')
    await expect(rows(page).first()).toContainText('A change that has just begun', { timeout: 20_000 })
    expect(asked).toBeLessThanOrEqual(3)
  })
})
