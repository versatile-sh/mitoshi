import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test, type Page } from '@playwright/test'

type Control = {
  role: string
  name?: string
  to?: string
  test_id?: string
  at?: string
  in?: string
  box?: number[]
  count?: number
  off?: boolean
  used?: boolean
}
type View = { view: string; viewport: number[]; size: number[]; elements: Control[] }
type Rules = {
  views?: string[]
  names?: Record<string, string>
  shared?: string
  skip?: string
  hosts?: string[]
}
type Part = Omit<View, 'elements'> & { elements: Control[] }
type Collector = {
  observe: (options: object) => void
  record: () => { add: (part: Part) => void; lines: (test: object) => string }
}

const guide = readFileSync(
  join(import.meta.dirname, '../../docs/guide/28-interface-and-accessibility.md'),
  'utf8',
)
const code = /```js\n(\/\/ mitoshi-interface\.js\n[\s\S]*?)```/.exec(guide)?.[1] ?? ''
const load = () =>
  import(`data:text/javascript,${encodeURIComponent(code)}#${Math.random()}`) as Promise<Collector>

const HOST = 'https://shop.test'

/** Opens `html` as a page of the shop, lets `act` use it, and returns what the collector of the guide writes about it. */
const collect = async (
  page: Page,
  html: string,
  act: () => Promise<unknown>,
  rules: Rules = {},
  path = '/',
) => {
  const { observe, record } = await load()
  const book = record()
  await page.context().exposeBinding('send', (_, part: Part) => book.add(part))
  await page.addInitScript(observe, {
    views: [],
    names: {},
    shared: '',
    skip: '',
    hosts: ['shop.test'],
    ...rules,
    trusted: true,
    channel: 'send',
  })
  await page.route(`${HOST}/**`, (route) =>
    route.fulfill({ contentType: 'text/html', body: `<!doctype html><title>Shop</title>${html}` }),
  )
  await page.goto(HOST + path)
  await act()
  await page.evaluate(() => (globalThis as { __mitoshiInterface?: () => void }).__mitoshiInterface?.())
  const lines = book.lines({ tool: 'playwright', spec: 'a.spec.ts', project: '', title: ['a'] })
  return lines
    .split('\n')
    .filter(Boolean)
    .map((line) => JSON.parse(line) as View)
}

const nothing = () => Promise.resolve()
const named = (views: View[]) =>
  views.flatMap((v) => v.elements).map((e) => [e.role, e.name ?? e.to ?? e.test_id ?? e.at])
const used = (views: View[]) =>
  views
    .flatMap((v) => v.elements)
    .filter((e) => e.used)
    .map((e) => e.name ?? e.to)

test.describe('the collector of the guide', () => {
  test.beforeEach(({}, info) => {
    test.skip(info.project.name !== '1280x720', 'it draws nothing, so one size is enough')
  })

  test('names a control by its role and accessible name, then by its test id, then by its place', async ({
    page,
  }) => {
    const views = await collect(
      page,
      `<button aria-label="Close the cart">x</button><button><svg aria-hidden="true"></svg> Pay  now </button>
       <span id="a">Delivery</span><span id="b">address</span><input aria-labelledby="a b"><label>Post code <input></label>
       <input placeholder="Voucher"><input type="submit" value="Send"><input type="checkbox" title="Gift"><input type="hidden">
       <a href="/orders"><img alt="Orders"></a><a href="/orders/1042?tab=items">Order 1042</a><a href="https://else.test/">Out</a><a>No link</a>
       <button data-testid="heart"></button><div id="tools"><button></button><button></button></div>
       <select aria-label="Size"><option>Small</option></select><div role="listbox" aria-label="Colours" tabindex="0"><div role="option" tabindex="0">Red</div></div>
       <div role="button" tabindex="0">Zoom</div><div tabindex="0">A tip</div><div tabindex="-1">Not reachable</div><div contenteditable="true" aria-label="Note"></div>
       <summary>More</summary><button hidden>Hidden</button><div aria-hidden="true"><button>Behind</button></div><div inert><button>Asleep</button></div>`,
      nothing,
    )
    expect(named(views)).toEqual([
      ['button', 'Close the cart'],
      ['button', 'Pay now'],
      ['textbox', 'Delivery address'],
      ['textbox', 'Post code'],
      ['textbox', 'Voucher'],
      ['button', 'Send'],
      ['checkbox', 'Gift'],
      ['link', 'Orders'],
      ['link', '/orders/:id'],
      ['link', 'Out'],
      ['button', 'heart'],
      ['button', '#tools > button:nth-of-type(1)'],
      ['button', '#tools > button:nth-of-type(2)'],
      ['combobox', 'Size'],
      ['listbox', 'Colours'],
      ['button', 'Zoom'],
      ['generic', 'A tip'],
      ['textbox', 'Note'],
      ['button', 'More'],
    ])
  })

  test('calls a control in use only when the test acts on it', async ({ page }) => {
    const views = await collect(
      page,
      `<button>Clicked</button><button>Hovered</button><button>Focused</button><button>Entered</button><button id="s">Scripted</button>
       <input aria-label="Filled"><select aria-label="Chosen"><option>A<option>B</select><input type="checkbox" aria-label="Checked"><a href="#x">Followed</a>
       <div role="tab" tabindex="0">Arrowed</div>`,
      async () => {
        await page.getByText('Clicked').click()
        await page.getByText('Hovered').hover()
        await page.getByText('Focused').focus()
        await page.keyboard.press('Tab')
        await page.keyboard.press('Enter')
        await page.evaluate(() => document.getElementById('s')?.click())
        await page.getByLabel('Filled').fill('x')
        await page.getByLabel('Chosen').selectOption('B')
        await page.getByLabel('Checked').check()
        await page.getByText('Followed').click()
        await page.getByText('Arrowed').press('ArrowRight')
      },
    )
    expect(used(views)).toEqual(['Clicked', 'Entered', 'Filled', 'Chosen', 'Checked', 'Followed', 'Arrowed'])
  })

  test('sees what is there only while a dialog is open', async ({ page }) => {
    const views = await collect(
      page,
      `<button onclick="d.showModal()">Edit</button><nav><a href="/help">Help</a></nav>
       <dialog id="d" aria-label="Edit the order"><button onclick="d.close()">Cancel</button><button onclick="d.remove()">Save</button></dialog>`,
      async () => {
        await page.getByText('Edit', { exact: true }).click()
        await page.getByText('Save').click()
      },
    )
    expect(views).toHaveLength(1)
    expect(views[0]?.elements.map((e) => [e.name, e.in, e.used])).toEqual([
      ['Edit', undefined, true],
      ['Help', 'navigation', undefined],
      ['Cancel', 'dialog Edit the order', undefined],
      ['Save', 'dialog Edit the order', true],
    ])
  })

  test('looks into open shadow roots and frames of the same origin, and puts their controls where they are', async ({
    page,
  }) => {
    const views = await collect(
      page,
      `<body style="margin:0"><x-card></x-card>
       <iframe style="position:absolute;left:100px;top:300px;border:0" srcdoc="<body style='margin:0'><button style='position:absolute;left:10px;top:20px;width:80px;height:30px;box-sizing:border-box'>In a frame</button>"></iframe>
       <script>customElements.define('x-card', class extends HTMLElement { constructor() { super(); this.attachShadow({ mode: 'open' }).innerHTML = '<button style="position:absolute;left:40px;top:50px;width:90px;height:20px;box-sizing:border-box">In a shadow</button>' } })</script>`,
      async () => {
        await page.frameLocator('iframe').getByText('In a frame').click()
        await page.getByText('In a shadow').click()
      },
    )
    expect(views.flatMap((v) => v.elements).map((e) => [e.name, e.box, e.used])).toEqual([
      ['In a shadow', [40, 50, 90, 20], true],
      ['In a frame', [110, 320, 80, 30], true],
    ])
  })

  test('gives the place on the whole page, and none to what a panel scrolls away', async ({ page }) => {
    const [view] = await collect(
      page,
      `<body style="margin:0;height:3000px"><style>button{position:absolute;left:5px;width:60px;height:20px;box-sizing:border-box}</style><button style="top:2000px">Low</button>
       <div style="position:absolute;top:100px;width:200px;height:50px;overflow:auto"><button style="top:10px">Seen</button><button style="top:400px">Away</button></div>`,
      () => page.getByText('Low').click(),
    )
    expect(view?.size).toEqual([expect.any(Number), 3000])
    expect(view?.elements.map((e) => [e.name, e.box])).toEqual([
      ['Low', [5, 2000, 60, 20]],
      ['Seen', [5, 110, 60, 20]],
      ['Away', undefined],
    ])
  })

  test('counts rows once and leaves out what is only in the data', async ({ page }) => {
    const row = (name: string, n: number) =>
      `<tr><td>${name}, order ${n}</td><td>ana${n}@shop.test</td><td><button>Delete ${name}</button><button>Pay ${n * 1000}.50</button><button>Archive ${n}</button><button disabled>Send</button></td></tr>`
    const [view] = await collect(
      page,
      `<table>${row('Blue shirt', 7)}${row('Red cap', 318)}${row('Green sock', 1042)}</table>`,
      nothing,
    )
    expect(view?.elements.map((e) => [e.name, e.count, e.off])).toEqual([
      ['Delete …', 3, undefined],
      ['Pay #', 3, undefined],
      ['Archive #', 3, undefined],
      ['Send', 3, true],
    ])
  })

  test('never writes what a test typed', async ({ page }) => {
    const views = await collect(
      page,
      `<label>Name <input id="n" value="from the server"></label><label>Password <input type="password" id="p"></label><button id="hi">Hello</button>
       <script>n.oninput = () => { hi.textContent = 'Hello ' + n.value; hi.title = p.value }</script>`,
      async () => {
        await page.getByLabel('Password').fill('correct horse')
        await page.getByLabel('Name').fill('Ana Silva')
        await page.locator('#hi').click()
      },
    )
    expect(JSON.stringify(views)).not.toMatch(/Ana|Silva|correct|horse|from the server/)
    expect(named(views)).toContainEqual(['button', 'Hello …'])
  })

  test('takes a view for an address without what changes in it', async ({ page }) => {
    const go = (path: string) => page.evaluate((to) => history.pushState({}, '', to), path)
    const views = await collect(
      page,
      '<button>Open</button>',
      async () => {
        for (const path of [
          '/orders/7?page=2',
          '/shop/blue-shirt',
          '/reports?tab=cost&token=abc',
          '/#/run/42?x=1',
          '/%E0%A4%A/x',
        ]) {
          await go(path)
          await page.getByText('Open').click()
        }
      },
      { views: ['/shop/:product', '/reports?tab'] },
      '/orders/1042',
    )
    expect(views.map((v) => v.view)).toEqual([
      '/orders/:id',
      '/shop/:product',
      '/reports?tab=cost',
      '#/run/:id',
      '/%E0%A4%A/x',
    ])
  })

  test('keeps to the hosts of the application', async ({ page }) => {
    const both = { hosts: ['shop.test', 'admin.test:8443'], views: ['/shop/:product'] }
    await page.route('https://admin.test:8443/**', (route) =>
      route.fulfill({ contentType: 'text/html', body: '<button>Admin</button>' }),
    )
    await page.route('https://bank.test/**', (route) =>
      route.fulfill({ contentType: 'text/html', body: '<button>Bank</button>' }),
    )
    const views = await collect(
      page,
      '<button>Shop</button>',
      async () => {
        await page.goto('https://bank.test/')
        await page.goto('https://admin.test:8443/shop/blue')
      },
      both,
      '/shop/red',
    )
    expect(views.map((v) => [v.view, v.elements[0]?.name])).toEqual([
      ['shop.test/shop/:product', 'Shop'],
      ['admin.test:8443/shop/:product', 'Admin'],
    ])
  })

  test('takes the names of a person, and leaves out what that person skips', async ({ page }) => {
    const views = await collect(
      page,
      '<div class="result"><button>Blue shirt</button></div><div id="chat"><button>Talk to us</button></div>',
      nothing,
      {
        names: { '.result > button': 'Open a result' },
        skip: '#chat',
      },
    )
    expect(named(views)).toEqual([['button', 'Open a result']])
  })

  test('says which part of a page several views share', async ({ page }) => {
    const views = await collect(
      page,
      '<main><div class="product-head"><button>Buy</button></div><button>Write a review</button></main>',
      nothing,
      { shared: '.product-head' },
    )
    expect(views.flatMap((v) => v.elements).map((e) => [e.name, e.in])).toEqual([
      ['Buy', 'shared'],
      ['Write a review', undefined],
    ])
  })

  test('is silent when it fails', async ({ page }) => {
    const errors: Error[] = []
    page.on('pageerror', (e) => errors.push(e))
    const views = await collect(
      page,
      '<a href="http://[">Broken link</a><button>Pay</button><script>Element.prototype.getBoundingClientRect = () => { throw new Error("no") }</script>',
      () =>
        page
          .getByText('Pay')
          .click({ force: true, position: { x: 1, y: 1 } })
          .catch(() => undefined),
      { names: { ':::': 'not a selector' } },
    )
    expect(errors).toEqual([])
    expect(views.flatMap((v) => v.elements)).toEqual([])
  })
})
