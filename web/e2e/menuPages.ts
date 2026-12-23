import { expect, type Page } from '@playwright/test'
import { href } from '../src/app/route'
import { navGroups, navRoute, type NavId, type NavViewId } from '../src/shell/nav'
import { goTo } from './open'

/** The pages of the menu that do not show the filter of the repository, each with its reason. A new page shows it or gives one. */
export const without: Readonly<Record<string, string>> = {
  local: 'a run on this machine belongs to no repository on GitHub',
  alerting: 'a rule and a destination hold for the whole workspace',
  settings: 'the settings are those of the server and of the reader',
}

/** A page of the menu: its entry, its view where the entry has several, and its address. */
export type MenuPage = { id: NavId | NavViewId; entry: string; view: string; place: string }

/** The pages of the menu that show the filter, in the order of the menu. */
export const filteredPages: readonly MenuPage[] = navGroups
  .flatMap(({ items }) => items)
  .flatMap(({ id, label, views }): MenuPage[] =>
    views
      ? views.map((v) => ({ id: v.id, entry: label, view: v.short, place: href(navRoute(v.id)) }))
      : [{ id, entry: label, view: '', place: href(navRoute(id)) }],
  )
  .filter(({ id }) => !Object.hasOwn(without, id))

const views = (page: Page) => page.locator('.page-views')

const shows = async (page: Page, { entry, view }: Partial<MenuPage>) => {
  if (entry) await expect(page.getByRole('heading', { level: 1 })).toHaveText(entry)
  if (view)
    await expect(views(page).locator('[aria-selected="true"], .segmented-item:has(:checked)')).toHaveText(
      view,
    )
  await expect(page.locator('main.is-opening')).toHaveCount(0)
}

/** Goes to a page of the menu by its address and waits until it is the one on screen; `query` is as in `at`. */
export const toPage = async (page: Page, to: MenuPage, query?: string) => {
  await goTo(page, to.place, query)
  await shows(page, to)
}

/** Goes to an entry of the menu with a click on it. */
export const toEntry = async (page: Page, entry: string) => {
  const menu = page.getByRole('navigation', { name: 'Primary' })
  await menu.getByRole('link', { name: new RegExp(`^${entry}`) }).click()
  await shows(page, { entry })
}

/** Goes to another view of the entry on screen with a click on its name. */
export const toView = async (page: Page, view: string) => {
  await views(page).getByText(view, { exact: true }).click()
  await shows(page, { view })
}
