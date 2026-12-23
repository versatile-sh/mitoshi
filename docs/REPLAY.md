# Replays

A replay is one attempt of a browser test, step by step: the page before and after each step, pictures of the screen, the console, the network and the source, on one time line. This page describes the model `mitoshi.replay/1`, the files it is read from, and the script that writes such a file for any browser suite. How to use a replay is in [Test results](guide/27-end-to-end-tests.md#replay-a-test).

## What is read

| File | Written by |
| --- | --- |
| A trace, `trace.zip`, in a blob report or as a file of the artifact | Playwright 1.49 to 1.66, which are the versions 7 to 10 of its trace format |
| A recording, `*.replay.ndjson` | The recorder of Mitoshi: [Cypress](guide/27-end-to-end-tests.md#record-the-steps-of-a-cypress-test), or [any other suite](#record-any-other-suite) |

A trace of another version is not guessed at: the answer names the version, and the file stays a download. Nothing of either file is run, and no viewer of another tool is served.

`internal/replay` reads both over byte ranges. A file of up to 32 MB is fetched once into the private cache of the server. A larger one is read in place when nothing around it is compressed, so a trace of 200 MB costs its events and the few files of the page that is shown. Upload with `compression-level: 0` to have that: a trace is compressed already. A trace inside a compressed artifact has to be fetched whole, once.

## The model

`GET /api/run/e2e/replay` answers with everything but the pages, pictures and source files themselves. Times are in milliseconds from the first step. A number that points into a list counts from 1, and 0 or no field means none.

| Field | Holds |
| --- | --- |
| `format`, `tool`, `version`, `browser` | `mitoshi.replay/1`, and what recorded the test |
| `started_at`, `duration_ms` | The start as a date, left out when it is not known, and the length of the time line |
| `failed` | The step that failed, the innermost one |
| `steps` | `parent`, `kind` (`action`, `assert`, `group`, `hook`), `name`, `target`, `start_ms`, `end_ms`, `open` when it never ended, `error`, `before` and `after` (pages), `near` when the pages are those of the step before it, `point` of a click, `source` (places, the nearest first), `log` |
| `pages` | `at_ms`, `url`, `width` and `height` of the window |
| `frames` | Pictures of the screen: `at_ms`, `width`, `height` |
| `console` | `at_ms`, `level`, `text`, `where`; `uncaught` for an error that no code handled, `test` for a line the test itself printed |
| `requests` | `at_ms`, `duration_ms`, `method`, `url`, `kind`, `status` (0 without an answer), `failure`, `sent_bytes`, `size_bytes`, and `timing` with `dns`, `connect`, `tls`, `send`, `wait`, `receive`; -1 is not known |
| `files` | Source files, with `held` when their text is there |
| `errors` | The errors of the test, in full |
| `missing`, `cut` | The parts the file does not have, and those that are not complete: `steps`, `pages`, `frames`, `console`, `requests`, `source` |

`/api/run/e2e/replay/page`, `/frame` and `/source` take one number, `n`, and give one page, picture or file.

## How a page is shown

A page is a document that somebody else wrote, often in a pull request. It is taken apart and written again:

- Only elements and attributes that show something stay. Scripts, handlers, links, forms that can be sent, plug-ins, `<base>` and `<meta>` do not.
- Styles, pictures and fonts come from the replay alone and are inside the document. Every other address is replaced, also in style sheets, so a page cannot ask for anything.
- It is served with a policy of its own that allows inline styles and inline pictures and nothing else, with `sandbox`, and only into a frame of Mitoshi. The frame has an opaque origin: no script, no cookie, no storage, no access to the portal.

A page of more than 32 MB, 400,000 elements or 400 levels is refused. An inner frame of the page is shown inside it, up to five deep.

## Record any other suite

`mitoshi-replay.js` is one script without a dependency. In a page it watches the document, the console and the network; in Node.js it writes the file. Any tool that can run code in the page can use it: WebdriverIO, Selenium, Puppeteer. Save it from your server, `https://mitoshi.example.com/replay/mitoshi-replay.js`, next to this helper:

```js
// replay.mjs
import { readFile, writeFile } from 'node:fs/promises'
import './mitoshi-replay.js'

const script = await readFile(new URL('./mitoshi-replay.js', import.meta.url), 'utf8')

export function recordTest(run, { mask, ...about }) {
  const tape = globalThis.MitoshiReplay.record(about)

  async function inPage(call) {
    const ready = await run('return Boolean(globalThis.MitoshiReplay)')
    if (!ready) await run(`${script}; MitoshiReplay.start(${JSON.stringify({ mask })})`)
    return run(`return MitoshiReplay.${call}`)
  }

  async function look(target) {
    const element = target ? `document.querySelector(${JSON.stringify(target)})` : 'null'
    const { page, news } = await inPage(`look({ target: ${element} })`)
    tape.add(news)
    return page
  }

  return {
    async step(name, target, act) {
      const step = tape.step({ kind: 'action', name, target })
      step.page('before', await look(target))
      try {
        const result = await act()
        step.page('after', await look(target))
        step.end()
        return result
      } catch (error) {
        step.page('after', await look(target))
        step.end(error)
        throw error
      }
    },
    async save(file) {
      tape.add(await inPage('rest()'))
      await writeFile(file, tape.text())
    },
  }
}
```

`run` is how your tool runs the body of a function in the page:

| Tool | `run` |
| --- | --- |
| WebdriverIO | `(body) => browser.execute(body)` |
| Selenium | `(body) => driver.executeScript(body)` |
| Puppeteer | ``(body) => page.evaluate(`(() => { ${body} })()`)`` |

```js
const replay = recordTest((body) => driver.executeScript(body), { tool: 'selenium', browser: 'chrome', mask: ['.iban'] })
await replay.step('click', '#pay', () => driver.findElement(By.css('#pay')).click())
await replay.save('results/pay.replay.ndjson')
```

Then name the file in the JUnit report of the test, as `[[ATTACHMENT|results/pay.replay.ndjson]]` in its `system-out`, and upload both. With Mocha the `attachments` option of `mocha-junit-reporter` writes that line; with other reporters print it from the test.

The script starts in a page at its first step, so the console lines before that are not there. A tool that can run code before the page loads, such as `evaluateOnNewDocument` of Puppeteer, records them too: give it the script followed by `MitoshiReplay.start()`. What is masked, and what a recording lacks, is the same as for [Cypress](guide/27-end-to-end-tests.md#record-the-steps-of-a-cypress-test).

## The file

One JSON object per line. The first line has the format; the others can come in any order. `at` is in milliseconds from `started_at`.

```json
{"type":"replay","format":"mitoshi.replay/1","started_at":"2026-12-22T10:00:00Z","tool":"selenium","version":"5.0","browser":"chrome 144"}
{"type":"step","id":1,"at":120,"kind":"action","name":"click","target":"#pay","file":"test/pay.test.js","line":14}
{"type":"page","step":1,"when":"before","at":118,"url":"https://shop.example/cart","width":1280,"height":720,"from":1,"root":4,"nodes":[["BUTTON",{"id":"pay",":target":""},"Pay"],["P",0,"Total 46.50"],["BODY",0,2,1],["HTML",{"lang":"en"},3]]}
{"type":"console","at":131,"level":"error","text":"TypeError: total is undefined","where":"https://shop.example/shop.js:41","uncaught":true}
{"type":"request","at":124,"duration":80,"method":"POST","url":"https://shop.example/api/payments","kind":"fetch","status":503}
{"type":"end","id":1,"at":210,"error":"The status never changed"}
{"type":"done","at":212}
```

| Line | Holds |
| --- | --- |
| `step`, `end` | A step opens with `id`, `kind`, `name` and, when known, `parent`, `target`, `file`, `line`, `column`. `end` closes it; with `error` it failed. A step without an end is shown as not finished |
| `page` | The document at a step, `when` it was `before` or `after`: `url`, `width`, `height`, `dark`, `quirks`, the point `x`, `y` of a click, and the tree |
| `resource` | A style sheet or picture of the pages: `url` with `text`, or with `data` in base64 |
| `picture` | A picture of the screen, `data` in base64, `width`, `height` |
| `source` | A source file: `file`, `text` |
| `console`, `request`, `error` | As in the model; `error` has the `text` of an error of the test. The icon that a browser loads for its tab is not a request of the page and is left out |
| `cut` | A `part` that the recorder left out for its size |
| `done` | The end of the recording. Without it the last steps count as lost |

**The tree.** A node is `[tag, attributes, ...children]`, with 0 for no attributes. A child that is a string is text; a number is the id of a node. Ids count through the whole file: the first node of `nodes` has the id `from`, and a node can use only ids before its own. So a part of the page that did not change is written once, and a step on a page of 2,000 elements costs a few hundred bytes. `root` is the id of the `HTML` node.

Attributes with a colon tell what is not in the markup: `:value`, `:checked`, `:selected`, `:scroll_top`, `:scroll_left`, `:target` (what the step acted on), `:current_src`, `:dialog_open`, `:popover_open`, `:shadow_root`, `:style_sheet`, `:address` (of an inner frame) and `:picture` (of a canvas or a video, a `resource`).

An unknown type of line is left out, so a later recorder can say more. Another number after `mitoshi.replay/` is another format, and the answer names it.

## Limits

| Part | At most |
| --- | --- |
| A trace or a recording | 512 MB, of which 512 MB of events unpacked; a recording 256 MB |
| Steps, requests, console lines, source files | 10,000, 3,000, 3,000 and 200 |
| Pages and pictures of the screen | 100,000 and 20,000 |
| One page | 32 MB, 16 MB of pictures and fonts in it, 6 MB for each |
| One source file | 2 MB |
| Text of an error, of a console line | 8 KB, 4 KB |

What is over a limit is left out and named in `cut`; a page or file over it is refused. A server keeps up to four replays open, each for three minutes after its last use, and reads two at a time.
