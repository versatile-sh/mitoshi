import { readFile } from 'node:fs/promises'
import { expect, test, type Download, type Page } from '@playwright/test'
import { open, seed, themes } from './open'
import { RUN } from './pages'

/** The sample repository whose runs ended in every way a chart of results tells apart. */
const TRENDS = '#/r/versatile-sh/web-shop/trends'

/** The room around the charts of a picture, on both sides, and how many pixels of it make one of the page. */
const EDGES = 40
const DENSITY = 2

const panel = (page: Page, name: string) =>
  page.locator('#content .cell').filter({ has: page.getByRole('heading', { name, exact: true }) })

const pick = async (page: Page, name: string, entry: string) => {
  await page.getByRole('button', { name: `Menu of ${name}`, exact: true }).click()
  await page.getByRole('menuitem', { name: entry, exact: true }).click()
}

const saved = async (page: Page, name: string, entry: string): Promise<{ file: Download; body: Buffer }> => {
  const arrives = page.waitForEvent('download')
  await pick(page, name, entry)
  const file = await arrives
  return { file, body: await readFile(await file.path()) }
}

test.describe('the charts of a panel', () => {
  test.beforeEach(async ({ page }, info) => {
    test.skip(info.project.name !== '1440x900', 'one size is enough for a behaviour check')
    await seed(page, 'light')
  })

  test('are a table on request, with a row per interval', async ({ page }) => {
    await open(page, TRENDS)
    await pick(page, 'Runs by result', 'Show as table')
    const table = page.getByRole('dialog', { name: 'Runs by result as a table' }).getByRole('table')
    await expect(table.getByRole('columnheader')).toHaveText([
      'From',
      'To',
      'Failed',
      'Cancelled or skipped',
      'Passed',
      'Running',
    ])
    expect(await table.locator('tbody tr').count()).toBeGreaterThan(10)
    await expect(table.locator('tbody')).not.toContainText('NaN')
  })

  test('are saved as CSV with plain numbers and times in UTC', async ({ page }) => {
    await open(page, TRENDS)
    const { file, body } = await saved(page, 'Run duration', 'Download CSV')
    expect(file.suggestedFilename()).toMatch(/^mitoshi-run-duration-[\dT-]+Z\.csv$/)
    const [head, ...rows] = body.toString().trimEnd().split('\r\n')
    expect(head).toBe('From (UTC),To (UTC),Median (s),p95 (s)')
    expect(rows.length).toBeGreaterThan(10)
    for (const row of rows) expect(row).toMatch(/^[\d-]+T[\d:.]+Z,[\d-]+T[\d:.]+Z(,[\d.]*){2}$/)
    expect(rows.some((row) => /,\d+(\.\d+)?,/.test(row))).toBe(true)
  })

  for (const theme of themes)
    test(`are saved as a drawing in the ${theme} theme that needs no other file`, async ({ page }) => {
      await seed(page, theme)
      await open(page, TRENDS)
      const { file, body } = await saved(page, 'Runs by result', 'Download picture (SVG)')
      expect(file.suggestedFilename()).toMatch(/\.svg$/)
      const svg = body.toString()
      const paper = await panel(page, 'Runs by result').evaluate((el) => getComputedStyle(el).backgroundColor)
      expect(svg).toContain(`fill="${paper}"`)
      expect(svg).toContain('>Runs by result</text>')
      expect(svg).toContain('>Failed</text>')
      expect(svg).not.toMatch(/var\(|<style|<script|href|url\(/)
      const shapes = await page.evaluate((text) => {
        const doc = new DOMParser().parseFromString(text, 'image/svg+xml')
        return {
          broken: doc.querySelectorAll('parsererror').length,
          paths: doc.querySelectorAll('path').length,
        }
      }, svg)
      expect(shapes.broken).toBe(0)
      expect(shapes.paths).toBeGreaterThanOrEqual(4)
    })

  test('are saved as a picture of twice the size, and nothing leaves the browser for it', async ({
    page,
  }) => {
    await open(page, TRENDS)
    const box = await panel(page, 'Runs by result').locator('[data-chart]').boundingBox()
    const asked: string[] = []
    page.on('request', (r) => {
      if (/^https?:/.test(r.url())) asked.push(new URL(r.url()).pathname)
    })
    const { file, body } = await saved(page, 'Runs by result', 'Download picture (PNG)')
    expect(file.suggestedFilename()).toMatch(/\.png$/)
    expect(body.subarray(1, 4).toString()).toBe('PNG')
    expect(body.readUInt32BE(16)).toBe(Math.round(((box?.width ?? 0) + EDGES) * DENSITY))
    expect(asked.filter((path) => !/^\/assets\/[^/]+\.(js|css)$/.test(path))).toEqual([])
  })

  test('are saved in the same way when a feature draws them itself', async ({ page }) => {
    await open(page, `#/run/${RUN}?tab=jobs`)
    const menu = page.getByRole('button', { name: /^Panel menu: / }).last()
    const files = async (entry: string): Promise<string> => {
      const arrives = page.waitForEvent('download')
      await menu.click()
      await page.getByRole('menuitem', { name: entry }).click()
      return (await readFile(await (await arrives).path())).toString()
    }
    expect(await files('Download CSV')).toMatch(/^Time \(UTC\),CPU \(%\),Memory \(%\)/)
    const svg = await files('Download picture (SVG)')
    expect(svg).toContain('>90% saturation line</text>')
    expect(svg).toMatch(/<line [^>]*stroke-dasharray="3 2"/)
  })

  test('are not offered by the menu of a panel that has none', async ({ page }) => {
    await open(page, '#/?tab=health')
    await page.getByRole('button', { name: 'Menu of Health by repository', exact: true }).click()
    await expect(page.getByRole('menuitem', { name: 'Maximise' })).toBeVisible()
    await expect(page.getByRole('menuitem', { name: /table|picture|CSV/ })).toHaveCount(0)
  })

  test('give the room of a series that is switched off to the others', async ({ page }) => {
    await open(page, TRENDS)
    const runs = panel(page, 'Runs by result')
    const passed = runs.getByRole('button', { name: /^Passed/ })
    const bars = runs.locator('.ch-layer')
    await expect(passed).toHaveAttribute('aria-pressed', 'true')
    await passed.click()
    await expect(passed).toHaveAttribute('aria-pressed', 'false')
    await expect(bars.and(page.locator('.is-off'))).toHaveCount(1)
    await passed.click()
    await expect(bars.and(page.locator('.is-off'))).toHaveCount(0)
  })

  test('show the same moment together, and the keyboard reads it', async ({ page }) => {
    await open(page, TRENDS)
    const duration = panel(page, 'Run duration')
    const failures = panel(page, 'Failure rate')
    await duration.locator('.chart-plot').focus()
    await page.keyboard.press('End')
    await expect(duration.locator('.ch-tip')).toBeVisible()
    await expect(failures.locator('.chart-band')).toHaveCount(1)
    await expect(failures.locator('.ch-tip')).toHaveCount(0)
    await expect(duration.locator('[aria-live]').first()).not.toBeEmpty()
    await page.keyboard.press('Escape')
    await expect(page.locator('.ch-tip, .ch-cross, .chart-band')).toHaveCount(0)
  })
})
