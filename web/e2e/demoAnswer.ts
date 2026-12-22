import { readFile } from 'node:fs/promises'
import type { Page } from '@playwright/test'

const PUBLIC = new URL('../public/', import.meta.url)

/** Answers the matching demo files with a changed copy, read from the disk: a request made for it could still be open when the test ends. */
export const demoAnswer = async <T>(page: Page, files: string, edit: (body: T) => unknown) => {
  await page.route(`**/demo/${files}`, async (route) => {
    const { pathname } = new URL(route.request().url())
    const body = JSON.parse(await readFile(new URL(`.${pathname}`, PUBLIC), 'utf8')) as T
    await route.fulfill({ json: edit(body) })
  })
}
