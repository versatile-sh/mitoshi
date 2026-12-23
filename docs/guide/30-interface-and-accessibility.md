# Interface and accessibility

Two questions about the pages that your browser tests open: which controls of the interface did the tests use, and which accessibility problems do those pages have? Mitoshi answers both from files that the tests leave as artifacts of the run. There is nothing to install, no key and no other service.

- **Interface.** A script from this page notes every link, button and field that a test has in front of it, and which of them the test used. Mitoshi joins the files of all machines and shows the share in use, a map of each view, the views that no test opened, and what a change added without a test.
- **Accessibility.** If your tests check pages with [axe](https://github.com/dequelabs/axe-core) or [pa11y](https://github.com/pa11y/pa11y-ci), Mitoshi reads the JSON these tools write, joins the problems of all pages, and tells the new ones from those that the base branch already has.

Each works without the other. Mitoshi ships no part of axe or pa11y and is not affiliated with their authors.

## Collect the interface

1. Save the [collector](#the-collector) at the end of this page as `mitoshi-interface.js`. Playwright and Cypress use the same file.
2. Add the small file for your tool, below, in the same folder.
3. Upload the folder `mitoshi-interface` in the workflow.

In a TypeScript project give the files the ending `.ts`; their content stays the same.

The collector is silent when something fails: a test never fails because of it, and it opens no connection. To see that it works, run one test and look for the folder `mitoshi-interface`.

### Playwright

```js
// interface-fixture.js
// @ts-nocheck
import { test as base } from '@playwright/test'
import { appendFileSync, mkdirSync } from 'node:fs'
import { relative } from 'node:path'
import { env, pid } from 'node:process'
import { observe, record, rules } from './mitoshi-interface'

export { expect } from '@playwright/test'

export const interfaceCoverage = {
  context: async ({ context, baseURL }, use, info) => {
    const book = record()
    const { shard, rootDir } = info.config
    try {
      const hosts = rules.hosts.length > 0 || !baseURL ? rules.hosts : [new URL(baseURL).host]
      await context.exposeBinding('mitoshiInterface', (_, part) => book.add(part))
      await context.addInitScript(observe, { ...rules, hosts, trusted: true, channel: 'mitoshiInterface' })
    } catch {}
    await use(context)
    try {
      const looks = context.pages().map((page) => page.evaluate(() => globalThis.__mitoshiInterface?.()))
      await Promise.race([Promise.allSettled(looks), new Promise((done) => setTimeout(done, 1000))])
      const lines = book.lines({
        tool: 'playwright',
        spec: relative(rootDir, info.file),
        project: info.project.name,
        title: info.titlePath.slice(1),
        shard: shard ? [shard.current, shard.total] : undefined,
      })
      mkdirSync('mitoshi-interface', { recursive: true })
      appendFileSync(`mitoshi-interface/${env.GITHUB_RUN_ATTEMPT ?? 1}-${shard?.current ?? 0}-${pid}.jsonl`, lines)
    } catch {}
  },
}

export const test = base.extend(interfaceCoverage)
```

Import `test` and `expect` from this file in your tests instead of from `@playwright/test`. If you have fixtures of your own, take `base` from your file in the first line, and import `test` from this one.

A test that makes its own context with `browser.newContext()` is not observed.

### Cypress

```js
// cypress/support/e2e.js
// @ts-nocheck
import { observe, record, rules } from './mitoshi-interface'

const machine = Cypress.expose ? Cypress.expose('mitoshiInterface') : Cypress.env('mitoshiInterface')

if (machine && Cypress.testingType === 'e2e') {
  const baseUrl = Cypress.config('baseUrl')
  const hosts = rules.hosts.length > 0 || !baseUrl ? rules.hosts : [new URL(baseUrl).host]
  let book = record()
  let page

  Cypress.on('window:before:load', (win) => {
    try {
      page = win
      observe({ ...rules, hosts, trusted: false, send: (part) => book.add(part) }, win)
    } catch {}
  })

  beforeEach(() => {
    book = record()
  })

  afterEach(() => {
    let lines = ''
    try {
      page?.__mitoshiInterface?.()
      lines = book.lines({
        tool: 'cypress',
        spec: Cypress.spec.relative,
        project: Cypress.browser.name,
        title: Cypress.currentTest.titlePath,
        shard: machine.shards > 0 ? [machine.shard, machine.shards] : undefined,
      })
    } catch {}
    if (lines) cy.task('mitoshi:interface', lines, { log: false })
  })
}
```

```js
// cypress.config.js
const { defineConfig } = require('cypress')
const { appendFileSync, mkdirSync } = require('node:fs')
const { env, pid } = require('node:process')

const { GITHUB_RUN_ATTEMPT = 1, SHARD = 0, SHARDS = 0 } = env

module.exports = defineConfig({
  expose: { mitoshiInterface: { shard: Number(SHARD), shards: Number(SHARDS) } },
  e2e: {
    setupNodeEvents(on) {
      on('task', {
        'mitoshi:interface': (lines) => {
          try {
            mkdirSync('mitoshi-interface', { recursive: true })
            appendFileSync(`mitoshi-interface/${GITHUB_RUN_ATTEMPT}-${SHARD}-${pid}.jsonl`, lines)
          } catch {}
          return null
        },
      })
    },
  },
})
```

Put `expose` and the task into the configuration you have, for example the one that writes your [results](27-end-to-end-tests.md#cypress). Without `expose` the support file does nothing, so you can leave it out where you want no files. Set `SHARD` and `SHARDS` in a job that runs one part of the suite. Before Cypress 15.10 write `env` in place of `expose`.

Component tests and pages inside `cy.origin` are not observed.

### Upload

```yaml
- uses: actions/upload-artifact@v4
  if: ${{ !cancelled() }}
  with:
    name: interface-${{ matrix.shard }}
    path: mitoshi-interface
    if-no-files-found: ignore
    retention-days: 14
```

Mitoshi reads every artifact with `interface`, `a11y`, `accessib`, `axe` or `pa11y` in its name, and those that hold your [test reports](27-end-to-end-tests.md#which-artifacts-are-read). You can add the folder to the artifact of the report instead: both are read from one download.

### What only you know

The collector folds what changes from one test to the next: `/orders/1042` and `/orders/7` are one view, `/orders/:id`, and "Delete order 1042" is the button "Delete order #". What it cannot guess you write in `rules`, at the top of the file:

| Rule | Example | Meaning |
| --- | --- | --- |
| `views` | `['/shop/:product', '/reports?tab']` | Routes that hold a name, which would otherwise be one view for each name, and parameters that open another view. Every other parameter is left out |
| `names` | `{ '.result > button': 'Open a result' }` | A name for controls that are called after their data, or that change their name when they are used, such as "Pay" and "Paid" |
| `shared` | `'.product-header, .skip-link'` | Parts that several views have in common, besides the navigation and the header of the page. Their controls count once, and not again on each view |
| `skip` | `'#chat, .cookie-banner'` | A selector of what is not yours to test |
| `hosts` | `['shop.example', 'admin.example']` | The hosts of your application, when it has more than the one of the base URL. A page of any other host is not observed |

### What counts as used

A control is used when a test clicks or taps it, types or chooses something in it, or presses Enter or the space bar on it; on a list, a tab or a slider the arrow keys count too. Moving the pointer over a control, or reaching it with the Tab key, does not count. Assertions do not count either: a button that a test only looks at is not in use.

With Playwright an event that a script makes, such as `dispatchEvent('click')`, does not count. Cypress makes every event that way, so there a click that the page itself makes counts too.

### What it costs

Measured on the portal of Mitoshi with 60 of its own layout tests, Playwright 1.66 and headless Chromium. One look at a page of about 1,000 elements and 80 controls takes 3 to 5 ms, the first one 5 to 14 ms. A test took 12 looks on average, which is 37 ms in the page (usually 28 ms, the slowest 120 ms) and 10 ms at its end: about 3% of a test of 1.8 seconds. The files of these 60 tests were 354 KB before compression. A page is looked at before and after an action, before it goes away and at the end of the test; nothing runs on a timer.

### What is not seen

- An element without a role that a person cannot reach with the keyboard, such as a `div` with a click handler. That is an accessibility problem of its own.
- A message that comes and goes by itself, without an action before or after it.
- What is inside a frame of another origin, or a closed shadow root.
- More than 2,000 controls of one page.

## Check the accessibility

Mitoshi reads the result of the tool as it is. Run the tool on the pages that matter, in the state that matters: with the dialog open, with the form in error.

### axe with Playwright

Attach the result of [`@axe-core/playwright`](https://playwright.dev/docs/accessibility-testing) to the test. The blob report carries it, and Mitoshi knows which test it is from:

```js
import AxeBuilder from '@axe-core/playwright'
import { test } from './interface-fixture'

test('the cart can be used by everybody', async ({ page }, info) => {
  await page.goto('/cart')
  const results = await new AxeBuilder({ page }).analyze()
  await info.attach('axe', { body: JSON.stringify(results), contentType: 'application/json' })
})
```

This test does not fail when there are problems. The [limits](#limits) can, for new ones only.

### axe with Cypress

[`cypress-axe`](https://github.com/component-driven/cypress-axe) puts axe into the page. Save the whole result, which also tells that a page is clean:

```js
// cypress/support/e2e.js
import 'cypress-axe'

Cypress.Commands.add('saveAccessibility', () => {
  cy.injectAxe()
  cy.window()
    .then((win) => win.axe.run({ resultTypes: ['violations', 'incomplete'] }))
    .then((results) => cy.writeFile(`mitoshi-interface/axe-${Date.now()}.json`, results))
})
```

### pa11y-ci

```sh
npx pa11y-ci --json > mitoshi-interface/pa11y.json || true
```

`mitoshi-interface` must exist. pa11y ends with an error when it finds something; `|| true` leaves the decision to the [limits](#limits).

Other tools and wrappers work too when they save what `axe.run()` returns, a list of such results, or `{ "url": "…", "violations": […] }`, in a file with the ending `.json`.

## In a run

The Tests tab of a run has two more views beside those of your test tools.

**Interface** lists the views that the tests opened, the one that needs a test most first: the controls in use, the new ones and the accessibility problems. The views that no test opened, though a link leads there, stand below. The list **Controls** has one row for each control, with filters for its state, kind and place.

A view opens on its map, where each control stands in its place and is as large as the browser drew it. A filled box was used by a test, a dashed one was not, and a triangle marks an accessibility problem. The list beside the map has the same controls. Choose a box or a row to see which tests used the control. When none did, it names the tests that open the view and could use it.

- The map shows the page at the moment when a test had the most controls in front of it. What stood there at other times is the layer **Other states of the page**; each dialog, menu or popover is a layer of its own.
- Tests that run at several window sizes give a map for each size.
- With the keyboard the map is one stop. The arrow keys go from box to box, and Enter opens the control.

**Accessibility** lists the problems, the new ones first and then the worst. Each opens on what the tool said, the success criteria, and the views that have the element. **Rules** counts them by rule, **Fixed** has the problems of the base that are gone, and **To review** has what the tool leaves for a person to judge.

**Copy controls for AI** copies the controls without a test, and **Copy problems for AI** the problems with their rule and place, as a task for an agent. **CSV** saves the whole list.

## Over time

The view **Interface** of Tests in the menu shows the followed repositories over the time range. The overview counts the controls in use, the views that no test touches or opens, and the accessibility problems, all in the newest run of each workflow. Under the figures stand the views with the least coverage, the rules that come back, and a chart by day.

Three lists hold all of it, the ones that need work first:

- **Workflows**: the newest run of each workflow. A row opens that run.
- **Views**: a row opens the map of the view beside the list.
- **Accessibility**: the rules by the number of runs in which they found something. A row opens the rule beside the list, with how to fix it and the elements that have the problem.

The menu at the end of the tabs saves the views or the rules as CSV.

It counts runs on the default branch. When a day has several, the last one that lacks no part stands for it. Mitoshi stores the counts of a run when it reads the files, so they stay after the artifact expires ([which runs are read](27-end-to-end-tests.md#which-artifacts-are-read)).

## What a change did

A run is compared with the newest earlier run of the same workflow on its base branch that has such files: the branch that the pull request goes into, or the default branch. It is the rule of the [browser tests](27-end-to-end-tests.md#what-a-change-did).

| Word | Meaning |
| --- | --- |
| New control | The base does not have it on that view |
| Without a test | It is new and no test used it |
| Lost its test | A test used it in the base, and none does here |
| New problem | The base checked that view with that tool and did not find it |
| Known problem | The base has it too |
| Not compared | The base did not check that view, so nobody can tell |
| Fixed problem | The base has it; this run checked the view and did not find it |

Without such a run nothing is called new, and the page says why. A test that fails may stop before it uses a control, so a run with failed tests can show controls that seem to have lost their test. The page says that too.

## In the pull request

The page of a pull request shows next to its browser tests what the change did, for example "2 new controls without a test, 1 new accessibility problem". `mitoshi analyze --comment` writes the same into the comment that it keeps, with the names of the controls and problems. The workflow is the one of the [browser tests](27-end-to-end-tests.md#in-the-pull-request).

### Limits

Both are off by default. `mitoshi analyze` ends with exit code 3 when one is not met, which fails the job:

```sh
mitoshi analyze "$RUN_URL" --min-interface-coverage 60 --max-new-a11y 0
```

| Flag | The job fails when |
| --- | --- |
| `--min-interface-coverage 60` | The tests used less than 60% of the controls |
| `--max-new-a11y 0` | There are more new accessibility problems than this. Those on a view that the base did not check count as new; warnings, notices and what the tool leaves for a person to judge do not |

- **Missing data is never enough.** Without a file, or with a shard or an artifact missing, the command cannot tell, says so and ends with 3 too.
- **The first time** there is nothing to compare with: no earlier run on the base branch has a result. Then `--max-new-a11y` does not count, and the command says so.
- While other jobs of the run are still going the limits look at the files that are there. Start the command in a job that `needs` the ones with tests.

## How it is counted

- **The share** is the number of controls that at least one test used, divided by the number of controls that at least one test had in front of it. It says nothing about a view that no test opened; those are listed apart, when a link leads there.
- **A control** is known by its view, its role and its accessible name; a link by where it leads. Without a name the test id counts, and then its place in the page. Ten rows with the button "Open" are one control, not ten.
- **Header, navigation, side and foot** of the page: a control that stands there on several views counts once for the application. So does a tab, and what the rule `shared` names.
- **A dialog, menu or popover** is part of the view it opens on. Its controls count apart from those of the page below.
- **An accessibility problem** is one rule about one element. The same element on ten views is one problem on ten views.
- **Severity** is the word of the tool: critical, serious, moderate and minor from axe; error, warning and notice from pa11y. Mitoshi adds no score of its own.
- **To review.** axe leaves some elements for a person to judge, for example a text over a picture. They are listed apart and are in no number.

## Who can see what

A person with `read_runs` on the repository sees views, controls, rules and counts. What an accessibility tool said about an element also needs `export`, as with the text of errors ([access](07-auth-and-access.md)).

The collector never writes the value of a field. In the names of controls it replaces numbers, e-mail addresses and what the test typed (from three characters on). It keeps no cookie, header or full address, and of a query string only the parameters you name. Of the HTML that an accessibility tool quotes, Mitoshi keeps the role and the name of the element.

## API and agents

The routes are `GET /api/run/interface`, `/api/run/interface/view`, `/api/run/a11y`, `/api/pr/interface` and `/api/interface`; the lists take `format=csv` ([contract](../CONTRACT.md#the-interface-of-a-run)). Agents have `get_interface_coverage`, `get_accessibility_problems` and `list_interface_coverage` ([agents](15-agents.md)).

The file is a neutral format, [`mitoshi.interface/1`](../CONTRACT.md#the-interface-of-a-run): one JSON object a line, for each view that a test had open. Any other tool can write it.

## The collector

The same file for both tools. Change only `rules`.

```js
// mitoshi-interface.js
// @ts-nocheck

/**
 * What only you know, and all of it is optional.
 * views: routes that hold a name, such as '/shop/:product', and the parameters that open another view, such as '/reports?tab'.
 * names: a name for controls that are called after their data, such as { '.result > button': 'Open a result' }.
 * shared: a selector of parts that several views have in common, such as '.product-header'.
 * skip: a selector of what is not yours to test, such as '#chat'.
 * hosts: the hosts of your application, when it has more than the one of the base URL.
 */
export const rules = { views: [], names: {}, shared: '', skip: '', hosts: [] }

/** Runs inside the page: sends each control when it is first on the screen, and once more when an action reaches it. */
export function observe({ views, names, shared, skip, hosts, trusted, channel, send }, win = window) {
  const { document, location, performance } = win
  const mark = '__mitoshiInterface'
  const attempt = (run) => {
    try {
      return run()
    } catch {
      return undefined
    }
  }
  if (win[mark] || !/^(https?|file):$/.test(location.protocol)) return
  if (win.parent !== win && attempt(() => win.parent[mark])) return
  if (hosts.length > 0 && !hosts.includes(location.host)) return

  const controls = 'a[href],area[href],button,input,select,textarea,summary,[contenteditable],[tabindex],[role]'
  const roles = /^(button|link|textbox|searchbox|combobox|listbox|tree|checkbox|radio|switch|slider|spinbutton|tab|menuitem(checkbox|radio)?)$/
  const choices = /^(option|treeitem)$/
  const cells = /^(gridcell|columnheader|rowheader|row|separator|scrollbar)$/
  const inputs = { button: 'button', submit: 'button', reset: 'button', image: 'button', file: 'button', color: 'button', checkbox: 'checkbox', radio: 'radio', range: 'slider', number: 'spinbutton', search: 'searchbox', hidden: '' }
  const layers = 'dialog,[popover],[role=dialog],[role=alertdialog],[role=menu]'
  const landmarks = 'nav,aside,header,footer,[role=navigation],[role=complementary],[role=banner],[role=contentinfo]'
  const landmark = { nav: 'navigation', aside: 'complementary', header: 'banner', footer: 'contentinfo' }
  const rows = 'tr,li,article,[role=row],[role=listitem]'
  const testIds = ['data-testid', 'data-test-id', 'data-test', 'data-cy', 'data-qa']
  const variable = /^(\d+|[\da-f]{8}-[\da-f-]{27}|(?=.*\d)[\da-f]{7,}|(?=.*\d)[\w-]{16,}|\d{4}-\d\d-\d\d.*|.*@.*)$/i

  const attr = (el, name) => el.getAttribute(name) || ''
  const flat = (text) => text.replace(/\s+/g, ' ').replace(/ ([,.;:!?])/g, '$1').trim()
  const fold = (part) => (variable.test(part) ? ':id' : part.replace(/\d{3,}/g, ':id'))
  const parentOf = (el) => el.parentElement || el.getRootNode().host
  const closest = (el, selector) => {
    for (let n = el; n; n = n.getRootNode().host) {
      const hit = n.closest(selector)
      if (hit) return hit
    }
    return null
  }

  const viewOf = (address) => {
    const url = attempt(() => new URL(address, document.baseURI)) ?? {}
    if (url.protocol !== location.protocol || url.host !== location.host) return ''
    const page = url.protocol === 'file:' ? url.pathname.replace(/.*\//, '/') : url.pathname
    const [route, search = ''] = /^#!?\//.test(url.hash) ? url.hash.split('?') : [page, url.search.slice(1)]
    const before = route === page || /^\/(index\.html)?$/.test(page) ? '' : page
    const host = hosts.length > 1 ? url.host : ''
    const parts = (before + route).replace(/(%[\da-f]{2})+/gi, (text) => attempt(() => decodeURIComponent(text)) ?? text).split('/')
    const query = new URLSearchParams(search)
    for (const rule of views) {
      const [path, keep = ''] = rule.split('?')
      const wanted = path ? path.split('/') : parts.map(fold)
      if (path && (wanted.length !== parts.length || !wanted.every((n, i) => n[0] === ':' || n === parts[i]))) continue
      const kept = keep.split('&').filter((key) => query.get(key))
      return host + wanted.join('/') + kept.map((key, i) => `${i ? '&' : '?'}${key}=${fold(query.get(key))}`).join('')
    }
    return host + parts.map(fold).join('/')
  }

  const isShown = (el) =>
    el.checkVisibility ? el.checkVisibility({ visibilityProperty: true }) : el.getClientRects().length > 0

  const textOf = (node) => {
    let text = ''
    for (const n of (node.shadowRoot || node).childNodes) {
      if (n.nodeType === 3) text += n.data
      else if (n.nodeType === 1 && !/^(script|style|template|select|textarea)$/.test(n.localName) && !n.isContentEditable && attr(n, 'aria-hidden') !== 'true' && isShown(n))
        text += ` ${attr(n, 'aria-label') || attr(n, 'alt') || textOf(n)} `
    }
    return text
  }

  const roleOf = (el) => {
    const [own] = attr(el, 'role').trim().split(/\s+/)
    if (roles.test(own)) return own
    const tag = el.localName
    if (choices.test(own)) return ''
    if (tag === 'button' || tag === 'summary') return 'button'
    if (tag === 'a' || tag === 'area') return el.hasAttribute('href') ? 'link' : ''
    if (tag === 'select') return el.multiple || el.size > 1 ? 'listbox' : 'combobox'
    if (tag === 'input') return inputs[el.type] ?? (el.list ? 'combobox' : 'textbox')
    if (tag === 'textarea' || (el.isContentEditable && !el.parentElement?.isContentEditable)) return 'textbox'
    if (!el.hasAttribute('tabindex') || el.tabIndex < 0) return ''
    if (own) return cells.test(own) ? own : ''
    return el.scrollHeight > el.clientHeight || el.scrollWidth > el.clientWidth ? '' : 'generic'
  }

  const typed = new Map()
  const isText = (part) => part.length > 2 && /\p{L}/u.test(part)
  const plain = (text) => ` ${text.replace(/[^\p{L}\p{N}@]+/gu, ' ').trim()} `

  const withoutData = (name, el) => {
    for (const value of typed.values())
      if (isText(value)) name = name.replace(new RegExp(`(?<!\\w)${value.replace(/[^\w\s]/g, '\\$&')}(?!\\w)`, 'g'), '…')
    const row = closest(el, rows)
    const around = row && row !== el ? plain(flat(textOf(row)).replace(flat(textOf(el)), ' ')) : ''
    const words = name.split(' ')
    let said = ''
    for (let i = 0; around && i < words.length; i++)
      for (let j = i + 1; j <= words.length && j - i < words.length; j++) {
        const some = words.slice(i, j).join(' ')
        if (some.length > said.length && isText(some) && around.includes(plain(some))) said = some
      }
    return said ? name.replace(said, '…') : name
  }

  const nameOf = (el, role) => {
    const given = Object.keys(names).find((selector) => el.matches(selector))
    if (given) return names[given]
    const root = el.getRootNode()
    const labels = attr(el, 'aria-labelledby').split(/\s+/).map((id) => id && root.getElementById(id)).filter(Boolean)
    const hasText = !/^(textbox|searchbox|combobox|listbox|tree|spinbutton|slider|layer)$/.test(role)
    const name = flat(
      labels.map((n) => attr(n, 'aria-label') || textOf(n)).join(' ') ||
        attr(el, 'aria-label') ||
        Array.from(el.labels || [], textOf).join(' ') ||
        (el.localName === 'input' && role === 'button' ? el.value : '') ||
        attr(el, 'alt') ||
        (hasText ? textOf(el) : '') ||
        attr(el, 'title') ||
        attr(el, 'placeholder'),
    )
    return withoutData(name, el)
      .replace(/\S+@\S+/g, '…')
      .replace(/(?<!\S)(?=\S*\d)[\da-f-]{7,}(?!\S)/gi, '#')
      .replace(/\d+([.,:/-]\d+)*/g, '#')
      .slice(0, 80)
  }

  const placeOf = (el) => {
    const parts = []
    for (let n = el; n && parts.length < 4; n = n.parentElement) {
      if (n.id && !/[\d:«]|_r_/.test(n.id)) return [`#${n.id}`, ...parts].join(' > ')
      const same = Array.from(n.parentElement?.children || []).filter((c) => c.localName === n.localName)
      parts.unshift(n.localName + (same.length > 1 ? `:nth-of-type(${same.indexOf(n) + 1})` : ''))
    }
    return parts.join(' > ')
  }

  const holderOf = (el) => {
    const layer = closest(parentOf(el), layers)
    if (layer) return flat(`${attr(layer, 'role') || (layer.localName === 'dialog' ? 'dialog' : 'popover')} ${nameOf(layer, 'layer')}`)
    if (shared && closest(el, shared)) return 'shared'
    const area = closest(el, landmarks)
    if (!area || (/^(header|footer)$/.test(area.localName) && area.closest('main,article,section'))) return ''
    return attr(area, 'role') || landmark[area.localName]
  }

  const describe = (el) => {
    const role = roleOf(el)
    if (!role || !isShown(el) || closest(el, `[aria-hidden=true],[inert]${skip && `,${skip}`}`)) return null
    const to = role === 'link' && el.href && !el.hasAttribute('download') ? viewOf(el.href.baseVal ?? el.href) : ''
    const name = to.includes(':') ? '' : nameOf(el, role)
    const id = testIds.map((a) => attr(el, a)).find(Boolean)
    const one = { role }
    if (name) one.name = name
    if (to) one.to = to.slice(0, 200)
    if (id && !to && (!name || name.includes('…'))) one.test_id = id.replace(/\d+/g, '#').slice(0, 80)
    if (!name && !to && !id) one.at = placeOf(el)
    const holder = holderOf(el)
    if (holder) one.in = holder
    return one
  }

  let clips = new Map()
  const clipOf = (el) => {
    const { body, documentElement } = el.ownerDocument
    if (el === body || el === documentElement) return { left: -Infinity, top: -Infinity, right: Infinity, bottom: Infinity }
    if (clips.has(el)) return clips.get(el)
    const { overflow, position } = win.getComputedStyle(el)
    const outer = clipOf((position !== 'fixed' && parentOf(el)) || body)
    const own = overflow === 'visible' ? outer : el.getBoundingClientRect()
    const clip = { left: Math.max(own.left, outer.left), top: Math.max(own.top, outer.top), right: Math.min(own.right, outer.right), bottom: Math.min(own.bottom, outer.bottom) }
    clips.set(el, clip)
    return clip
  }

  const originOf = (w) => {
    if (w === win) return [win.scrollX, win.scrollY]
    const [x, y] = originOf(w.parent)
    const { left, top } = w.frameElement.getBoundingClientRect()
    return [x + left + w.frameElement.clientLeft, y + top + w.frameElement.clientTop]
  }

  const boxOf = (el) => {
    const label = el.labels?.[0]
    const isDrawn = el.offsetWidth > 3 && el.offsetHeight > 3 && (!el.checkVisibility || el.checkVisibility({ opacityProperty: true }))
    const { left, top, width, height } = (label && !isDrawn ? label : el).getBoundingClientRect()
    const [x, y, clip] = [left + width / 2, top + height / 2, clipOf(parentOf(el))]
    if (x < clip.left || x > clip.right || y < clip.top || y > clip.bottom) return undefined
    const [dx, dy] = originOf(el.ownerDocument.defaultView)
    return [left + dx, top + dy, width, height].map(Math.round)
  }

  const known = new Map()
  const last = { at: 0, took: 0 }

  const find = (root, all) => {
    for (const el of root.querySelectorAll('*')) {
      if (el.shadowRoot) find(el.shadowRoot, all)
      if (el.matches(controls)) all.push(el)
      const inner = el.localName === 'iframe' && attempt(() => el.contentDocument)
      if (!inner?.body) continue
      join(el.contentWindow)
      find(inner, all)
    }
    return all
  }

  const look = ({ used, address = location.href } = {}) => {
    if (!document.body) return
    const start = performance.now()
    clips = new Map()
    const view = viewOf(address)
    const viewport = [win.innerWidth, win.innerHeight]
    const found = new Map()
    for (const el of used ? [used] : find(document, []).slice(0, 2000)) {
      const one = attempt(() => describe(el))
      if (!one) continue
      const key = JSON.stringify([view, viewport, one])
      const same = found.get(key) ?? { ...one, count: 0, off: true }
      same.count++
      same.off &&= el.matches(':disabled') || attr(el, 'aria-disabled') === 'true'
      same.box ??= known.get(key)?.box ?? boxOf(el)
      same.used = Boolean(used || known.get(key)?.used)
      found.set(key, same)
    }
    const elements = [...found].filter(([key, one]) => {
      const old = known.get(key)
      known.set(key, one)
      return !old || JSON.stringify(old) !== JSON.stringify(one)
    })
    const { scrollWidth, scrollHeight } = document.documentElement
    const part = { view, viewport, size: [scrollWidth, scrollHeight], elements: elements.map(([, one]) => one) }
    if (elements.length > 0 || !known.has(view)) send ? send(part) : win[channel](part)
    known.set(view, {})
    if (!used) Object.assign(last, { at: start, took: performance.now() - start })
  }

  const quietly = (run) => (event) => attempt(() => run(event))

  const lookAgain = quietly(({ type }) => {
    if (performance.now() - last.at > (type === 'pointerdown' ? 2 : 10) * last.took) look()
  })

  const onAction = quietly((event) => {
    const { type, key } = event
    if (trusted && !event.isTrusted && !/^(input|change)$/.test(type)) return
    lookAgain(event)
    const el = event.composedPath().find((n) => n.nodeType === 1 && roleOf(n))
    if (!el) return
    if (/^(input|change)$/.test(type)) typed.set(el, String(el.value ?? ''))
    const keys = /^(link|button)$/.test(roleOf(el)) ? /^(Enter| )$/ : /^(Enter| |Arrow|Home|End|Page)/
    if (type !== 'keydown' || keys.test(key)) look({ used: el })
  })

  const join = quietly((w) => {
    for (const type of ['pointerdown', 'keydown', 'click', 'input', 'change']) w.addEventListener(type, onAction, true)
    w.document.addEventListener('load', onLoad, true)
  })
  const onLoad = ({ target }) => target.contentWindow && join(target.contentWindow)

  join(win)
  for (const type of ['beforeunload', 'pagehide']) win.addEventListener(type, lookAgain, true)
  if (win.navigation) win.navigation.addEventListener('navigate', lookAgain)
  else win.addEventListener('hashchange', quietly((event) => look({ address: event.oldURL })), true)
  win[mark] = quietly(() => look())
}

const written = new Map()

/** Joins what the pages of one test sent, one line for each view. A control that an earlier line has is left out, unless this test used it. */
export const record = () => {
  const pages = new Map()
  return {
    add({ view, viewport, size, elements }) {
      const id = JSON.stringify([view, viewport])
      const page = pages.get(id) ?? { view, viewport, size, elements: new Map() }
      pages.set(id, page)
      page.size = page.size.map((n, i) => Math.max(n, size[i]))
      for (const { count, off, box, used, ...one } of elements) {
        const old = page.elements.get(JSON.stringify(one)) ?? { count, off, box, used }
        page.elements.set(JSON.stringify(one), { ...one, count: Math.max(count, old.count), off: off && old.off, box: old.box ?? box, used: used || old.used })
      }
    },
    lines: (test) =>
      Array.from(pages, ([id, { elements, ...page }]) => {
        const old = written.get(id) ?? new Set()
        written.set(id, old)
        const news = [...elements].filter(([key, one]) => one.used || !old.has(key))
        for (const [key] of elements) old.add(key)
        const list = news.map(([, one]) => ({ ...one, count: one.count > 1 ? one.count : undefined, off: one.off || undefined, used: one.used || undefined }))
        return `${JSON.stringify({ format: 'mitoshi.interface/1', ...test, ...page, elements: list })}\n`
      }).join(''),
  }
}
```
