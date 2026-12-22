import { mkdir } from 'node:fs/promises'
import { argv, env } from 'node:process'
import { recordTest } from './replay.mjs'

const args = ['--headless=new', '--no-sandbox', '--window-size=1000,700']
const binary = env.CHROMIUM

const tools = {
  async selenium() {
    const { Builder, By } = await import('selenium-webdriver')
    const { Options } = await import('selenium-webdriver/chrome.js')
    const options = new Options().addArguments(...args)
    if (binary) options.setChromeBinaryPath(binary)
    const driver = await new Builder().forBrowser('chrome').setChromeOptions(options).build()
    return {
      run: (body) => driver.executeScript(body),
      go: (url) => driver.get(url),
      type: (selector, text) => driver.findElement(By.css(selector)).sendKeys(text),
      click: (selector) => driver.findElement(By.css(selector)).click(),
      close: () => driver.quit(),
    }
  },
  async webdriverio() {
    const { remote } = await import('webdriverio')
    const browser = await remote({
      logLevel: 'error',
      waitforTimeout: 1000,
      capabilities: { browserName: 'chrome', 'goog:chromeOptions': { args, binary } },
    })
    return {
      run: (body) => browser.execute(body),
      go: (url) => browser.url(url),
      type: (selector, text) => browser.$(selector).setValue(text),
      click: (selector) => browser.$(selector).click(),
      close: () => browser.deleteSession(),
    }
  },
  async puppeteer() {
    const { launch } = await import('puppeteer-core')
    const browser = await launch({ args, ...(binary ? { executablePath: binary } : { channel: 'chrome' }) })
    const page = await browser.newPage()
    return {
      run: (body) => page.evaluate(`(() => { ${body} })()`),
      go: (url) => page.goto(url),
      type: (selector, text) => page.type(selector, text),
      click: (selector) => page.click(selector),
      close: () => browser.close(),
    }
  },
}

for (const tool of argv.slice(2)) {
  const { run, go, type, click, close } = await tools[tool]()
  try {
    const replay = recordTest(run, { tool, browser: 'chrome', mask: ['.sums'] })
    await replay.step('open', '', () => go('http://127.0.0.1:4173/cart'))
    await replay.step('type', '[name=code]', () => type('[name=code]', '7391'))
    await replay.step('click', '[value="4242"]', () => click('[value="4242"]'))
    await replay.step('click', '[type=submit]', () => click('[type=submit]'))
    const failure = await replay.step('click', '#receipt', () => click('#receipt')).catch((error) => error)
    if (!failure) throw new Error('the page has no receipt, so this step has to fail')
    await mkdir('results', { recursive: true })
    await replay.save(`results/${tool}.replay.ndjson`)
  } finally {
    await close()
  }
}
