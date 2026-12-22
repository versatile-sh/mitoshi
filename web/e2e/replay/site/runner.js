/** A stand-in for the runner of a browser test: it fires the documented events of Cypress in their documented order around a real page, so that the recorder is tested without the app. */
;(() => {
  const PATIENCE = 700
  const listeners = new Map()
  const hooks = { beforeEach: [], afterEach: [], after: [] }
  const queue = []
  const failing = []
  let logs = 0
  let loaded = () => {}

  const pause = (ms) => new Promise((done) => setTimeout(done, ms))
  const frame = () => document.getElementById('app')
  const emit = (name, ...args) => (listeners.get(name) ?? []).forEach((run) => run(...args))

  const wrapped = (elements) => ({
    jquery: '3.7.1',
    length: elements.length,
    toArray: () => elements,
    ...elements,
  })

  const until = async (read) => {
    const end = Date.now() + PATIENCE
    for (;;) {
      const { value, fault } = read()
      if (!fault) return value
      if (Date.now() > end) throw new Error(`Timed out retrying after ${PATIENCE}ms: ${fault}`)
      await pause(40)
    }
  }

  const find = async ({ log }, selector, text) => {
    log({})
    const subject = await until(() => {
      const all = Array.from(frame().contentDocument.querySelectorAll(selector)).filter(
        (one) => !text || one.textContent.includes(text),
      )
      if (all.length > 0) return { value: wrapped(text ? all.slice(0, 1) : all) }
      return { fault: `Expected to find element: \`${selector}\`, but never found it.` }
    })
    log({ $el: subject })
    return subject
  }

  const press = async ({ log, subject }) => {
    subject[0].scrollIntoView({ block: 'nearest' })
    const { left, top, width, height } = subject[0].getBoundingClientRect()
    log({ $el: subject, coords: { left: left + width / 2, top: top + height / 2 } })
    subject[0].click()
    return subject
  }

  const checks = {
    'have.text': (subject, wanted) => [subject[0].textContent, `to have text **${wanted}**`, 'the text was'],
    'have.length': (subject, wanted) => [subject.length, `to have a length of **${wanted}**`, 'got'],
    'have.value': (subject, wanted) => [subject[0].value, `to have value **${wanted}**`, 'the value was'],
  }

  const commands = {
    get: find,
    contains: find,
    click: press,
    check: press,
    visit: async ({ log }, path) => {
      const ready = new Promise((done) => (loaded = done))
      log({})
      frame().src = path
      await ready
      return frame().contentWindow
    },
    type: async ({ log, subject }, text) => {
      log({ $el: subject })
      subject[0].focus()
      for (const letter of text) {
        subject[0].value += letter
        subject[0].dispatchEvent(new Event('input', { bubbles: true }))
      }
      return subject
    },
    should: async ({ log, subject }, chainer, wanted) => {
      const { localName, id } = subject[0]
      const message = () => {
        const [seen, text, but] = checks[chainer](subject, wanted)
        const said = `expected **<${localName}${id ? `#${id}` : ''}>** ${text}`
        return seen === wanted ? { said } : { said: `${said}, but ${but} **${seen}**`, fault: true }
      }
      try {
        await until(() => {
          const { said, fault } = message()
          return fault ? { fault: said.replaceAll('**', '') } : {}
        })
      } finally {
        log({ name: 'assert', message: message().said, $el: subject })
      }
      return subject
    },
    then: async ({ subject, nest }, ...args) => (await nest(() => args.at(-1)(subject))) ?? subject,
    wrap: async (_, value) => value,
    window: async () => frame().contentWindow,
    task: async (_, name, value) => {
      Cypress.sent.push([name, JSON.parse(JSON.stringify(value))])
      return null
    },
    greet: async ({ log }, person) => log({ message: person }),
  }

  const cy = { on: (name, run) => name === 'fail' && failing.push(run) }
  for (const name of Object.keys(commands)) {
    cy[name] = (...args) => {
      const one = { name, args }
      one.get = (field) => one[field]
      queue.push(one)
      return cy
    }
  }

  const nest = async (run) => {
    const later = queue.splice(0)
    const value = await run()
    queue.push(...later)
    return value
  }

  const logOf = (one) => {
    const attributes = {
      id: `log-${++logs}`,
      name: one.name,
      message: String(one.args[0] ?? ''),
      state: 'pending',
    }
    let added = false
    const log = (more) => {
      if (one.args.some((arg) => arg?.log === false)) return
      Object.assign(attributes, more)
      emit(added ? 'log:changed' : 'log:added', { ...attributes }, attributes)
      added = true
    }
    return { log, end: (more) => added && log(more) }
  }

  const drain = async (hook) => {
    let subject
    hook()
    while (queue.length > 0) {
      const one = queue.shift()
      const { log, end } = logOf(one)
      emit('command:start', one)
      try {
        const given = one.args.filter((arg) => arg?.log === undefined)
        subject = await commands[one.name]({ log, subject, nest }, ...given)
      } catch (error) {
        error.stack = `${error}\n    at Context.eval (webpack://shop/./cypress/e2e/checkout.cy.js:21:28)`
        end({ state: 'failed', error })
        queue.length = 0
        for (const run of failing) run(error)
        if (failing.length > 0) return
        throw error
      }
      end({ state: 'passed' })
      one.subject = subject
      emit('command:end', one)
    }
  }

  const Cypress = {
    version: '16.4.0',
    browser: { name: 'chrome', majorVersion: '145' },
    spec: { relative: 'cypress/e2e/checkout.cy.js' },
    testingType: 'e2e',
    config: (name) => ({ isInteractive: false })[name],
    on: (name, run) => listeners.set(name, [...(listeners.get(name) ?? []), run]),
    sent: [],
  }

  const attempt = async (body) => {
    const test = { state: 'passed' }
    try {
      for (const hook of [...hooks.beforeEach, body]) await drain(hook)
    } catch (error) {
      Object.assign(test, { state: 'failed', err: error })
    }
    for (const hook of hooks.afterEach) await drain(() => hook.call({ currentTest: test }))
    return test.state
  }

  Object.assign(globalThis, {
    Cypress,
    cy,
    /** Runs one test with its hooks, again while it fails and has retries left, and says how each attempt ended. */
    run: async (titlePath, body, retries = 0) => {
      const states = []
      for (let retry = 0; retry <= retries && states.at(-1) !== 'passed'; retry++) {
        Object.assign(Cypress, { currentTest: { title: titlePath.at(-1), titlePath }, currentRetry: retry })
        failing.length = 0
        emit('test:before:run', { currentRetry: retry })
        states.push(await attempt(body))
      }
      return states
    },
    /** The pages of the sample site call it first of all, as the app makes them do. */
    loading: (view) => {
      if (view.parent !== globalThis) return
      emit('window:before:load', view)
      view.addEventListener('load', () => setTimeout(loaded, 30))
    },
    ...Object.fromEntries(Object.entries(hooks).map(([name, list]) => [name, (hook) => list.push(hook)])),
  })
})()
