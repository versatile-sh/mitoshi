/** Records a browser test for Mitoshi as `mitoshi.replay/1`, with secrets masked before they are written. MIT, versatile.sh. How to use it: docs/REPLAY.md of Mitoshi. */
;(() => {
  const FORMAT = 'mitoshi.replay/1'
  const HIDDEN = '••••••••'
  const LIMITS = {
    total: 8_000_000,
    resources: 3_000_000,
    resource: 600_000,
    nodes: 60_000,
    depth: 380,
    text: 20_000,
    message: 4_000,
    events: 2_000,
    drawing: 2_000_000,
    time: 8_000,
    patience: 2_000,
  }
  const CARD = ['number', 'csc', 'exp', 'exp-month', 'exp-year', 'name'].map((part) => `cc-${part}`)
  const SECRET = [
    'input[type="password" i]',
    ...['current-password', 'new-password', 'one-time-code', ...CARD].map((kind) => `[autocomplete~="${kind}" i]`),
  ].join(',')
  const SECRET_NAME = /pass(word|wd|phrase)|pwd|secret|token|api.?key|auth(?!or)|session|signature|jwt|cookie|credential/i
  const DROPPED = new Set(['SCRIPT', 'NOSCRIPT', 'OBJECT', 'EMBED', 'BASE', 'TITLE', 'TEMPLATE'])
  const UNKEPT = /^(:.*|on.*|nonce|integrity|srcset|srcdoc|imagesrcset|ping|formaction|action|crossorigin|value|checked|selected)$/i
  const LOOKS = /^(class|id|style|type|role|dir|lang|width|height|size|rows|cols|colspan|rowspan|hidden|disabled|open|slot|viewbox|d|fill|stroke)$/i
  const PLAIN_FIELDS = new Set(['checkbox', 'radio', 'button', 'submit', 'reset', 'image'])
  const LABELLED = new Set(['a', 'button', 'label', 'option', 'summary'])
  const QUIET = new Set(['then', 'wrap', 'noop', 'end', 'as', 'spread', 'each'])
  const ASSERTS = new Set(['should', 'and', 'assert'])
  const TOLD = new Set(
    [
      'visit get find contains request intercept wait viewport scrollTo its log reload go screenshot fixture readFile writeFile task exec',
      'filter not eq children parent parents parentsUntil closest siblings next nextAll nextUntil prev prevAll prevUntil',
      'getCookie setCookie clearCookie getAllCookies clearLocalStorage clock tick origin location',
    ].flatMap((names) => names.split(' ')),
  )
  const ACTS = /^(type|clear|select|selectFile|invoke|trigger|click|dblclick|rightclick|check|uncheck|focus|blur|submit|scrollIntoView|scrollTo)$/
  const TYPED = /^(type|select|invoke)$/

  const now = Date.now

  const clip = (text, limit = LIMITS.message) => (text.length > limit ? `${text.slice(0, limit)}…` : text)

  const veil = (text) => clip(text, 64).replace(/\S/g, '•')

  const cleanUrl = (url) =>
    String(url)
      .replace(/^([a-z][a-z0-9+.-]*:\/\/)[^/?#@]*@/i, '$1')
      .replace(/([?&#;]([^=&#;]+)=)([^&#;]*)/g, (all, head, name, value) =>
        value && SECRET_NAME.test(name) ? head + HIDDEN : all,
      )

  const cleanCss = (css) =>
    css.replace(/url\((["']?)([^"')]+)\1\)/g, (all, quote, address) =>
      address.startsWith('data:') ? all : `url(${quote}${cleanUrl(address)}${quote})`,
    )

  const nameOf = (element) => {
    const mark = ['data-cy', 'data-test', 'data-testid', 'data-test-id'].find((name) => element.getAttribute?.(name))
    if (mark) return `[${mark}="${element.getAttribute(mark)}"]`
    const tag = String(element.localName ?? element.nodeName ?? '').toLowerCase()
    if (element.id) return `${tag}#${element.id}`
    const name = element.getAttribute?.('name')
    if (name) return `${tag}[name="${name}"]`
    return [tag, ...Array.from(element.classList ?? []).slice(0, 2)].join('.')
  }

  const show = (value, depth = 0) => {
    try {
      if (typeof value === 'string') return depth ? JSON.stringify(value) : value
      if (typeof value === 'function') return `ƒ ${value.name}`
      if (value === null || typeof value !== 'object') return String(value)
      if (typeof value.message === 'string' && 'stack' in value) {
        const stack = String(value.stack ?? '')
        return stack.includes(value.message) ? stack : [`${value.name}: ${value.message}`, stack].join('\n').trim()
      }
      if (value.nodeType) return nameOf(value)
      if (Array.isArray(value)) {
        if (depth > 2) return '[…]'
        const items = value.slice(0, 20).map((item) => show(item, depth + 1))
        return `[${[...items, ...(value.length > 20 ? ['…'] : [])].join(', ')}]`
      }
      if (depth > 2) return '{…}'
      const names = Object.keys(value).slice(0, 20)
      return `{${names.map((name) => `${name}: ${SECRET_NAME.test(name) ? HIDDEN : show(value[name], depth + 1)}`).join(', ')}}`
    } catch {
      return '?'
    }
  }

  const sentence = ([first, ...rest]) => {
    if (typeof first !== 'string' || !first.includes('%')) return [first, ...rest].map((value) => show(value)).join(' ')
    const head = first.replace(/%([sdifoOc%])/g, (all, kind) => {
      if (kind === '%') return '%'
      if (rest.length === 0) return all
      const value = rest.shift()
      return kind === 'c' ? '' : show(value)
    })
    return [head, ...rest.map((value) => show(value))].join(' ')
  }

  const callerOf = () => {
    const frames = (new Error().stack ?? '').split('\n').filter((line) => /:\d+:\d+\)?$/.test(line))
    const place = /((?:https?|file|webpack[\w-]*):\/\/[^\s()]+?):(\d+):\d+\)?$/.exec(frames[2] ?? '')
    return place ? `${cleanUrl(place[1])}:${place[2]}` : undefined
  }

  const kindOf = (initiator, url) => {
    const [, extension = ''] = /\.([a-z0-9]+)(?:[?#]|$)/i.exec(url) ?? []
    if (/^(fetch|xmlhttprequest|beacon)$/.test(initiator)) return 'fetch'
    if (/^(navigation|iframe|frame)$/.test(initiator)) return 'document'
    if (/^css$/i.test(extension)) return 'stylesheet'
    if (/^(woff2?|ttf|otf|eot)$/i.test(extension)) return 'font'
    if (/^m?js$/i.test(extension) || initiator === 'script') return 'script'
    if (/^(png|jpe?g|gif|webp|avif|svg|ico|bmp)$/i.test(extension) || /^(img|image|input)$/.test(initiator)) return 'image'
    if (/^(video|audio)$/.test(initiator)) return 'media'
    return 'other'
  }

  const span = (from, to) => (from > 0 && to >= from ? Math.round((to - from) * 10) / 10 : -1)

  const timingOf = (entry) => ({
    dns: span(entry.domainLookupStart, entry.domainLookupEnd),
    connect: span(entry.connectStart, entry.connectEnd),
    tls: span(entry.secureConnectionStart, entry.connectEnd),
    wait: span(entry.requestStart, entry.responseStart),
    receive: span(entry.responseStart, entry.responseEnd),
  })

  const sizesOf = (entry) =>
    entry.decodedBodySize > 0 || entry.transferSize > 0
      ? { sent: entry.transferSize, size: entry.decodedBodySize }
      : { sent: -1, size: -1 }

  /** Watches one window: its console, its network and its style sheets. `look()` describes the page as it is now, `news()` gives what happened since the last call. */
  const watch = (view, options = {}) => {
    const limits = { ...LIMITS, ...options.limits }
    const masks = [].concat(options.mask ?? []).join(',')
    const events = []
    const calls = []
    const untimed = []
    const own = new Map()
    const loaded = new Set()
    const asked = new Set()
    const held = []
    const pending = new Set()
    const pictures = new Map()
    const versions = new WeakMap()
    const sheets = new WeakMap()
    const seen = new WeakSet()
    const secrets = new WeakSet()
    const typed = new Set()
    const ask = view.fetch
    let told = 0
    let room = limits.resources
    let dropped = 0
    let arrived = false
    let dirty = true

    const push = (event) => {
      if (events.length < limits.events) events.push(event)
      else dropped++
    }

    const veiled = (text) => {
      for (const value of typed) text = text.replaceAll(value, '•••')
      return text
    }

    const remember = (value) => {
      if (value.length < 6 || value.length > 200 || typed.size >= 50) return
      if (/[^a-z]/i.test(value) || value.length > 12) typed.add(value)
    }

    const absolute = (url, base) => {
      try {
        const address = new URL(url, base)
        address.hash = ''
        return address.href
      } catch {
        return ''
      }
    }

    for (const level of ['debug', 'log', 'info', 'warn', 'error']) {
      const say = view.console?.[level]
      if (!say) continue
      view.console[level] = function (...args) {
        push({ type: 'console', at: now(), level, text: clip(sentence(args)), where: callerOf() })
        return say.apply(view.console, args)
      }
    }
    view.addEventListener('error', (event) => {
      const where = event.filename ? `${cleanUrl(event.filename)}:${event.lineno}` : undefined
      push({ type: 'console', at: now(), level: 'error', uncaught: true, text: clip(show(event.error ?? event.message)), where })
    })
    view.addEventListener('unhandledrejection', (event) => {
      push({ type: 'console', at: now(), level: 'error', uncaught: true, text: clip(show(event.reason)) })
    })

    const begin = (method, url) => {
      const call = { type: 'request', at: now(), kind: 'fetch', method: String(method).toUpperCase(), url: absolute(url, view.document.baseURI) }
      if (calls.length < limits.events) calls.push(call)
      else dropped++
      return call
    }
    const finish = (call, status, text, failure) => {
      Object.assign(call, { done: true, duration: now() - call.at, status, status_text: text, failure })
    }
    const iconOfTab = ({ initiatorType, name }) => {
      if (initiatorType !== 'other') return false
      const links = Array.from(view.document.querySelectorAll('link[rel~="icon" i]'), (link) => absolute(link.href))
      return [absolute('/favicon.ico', view.location.href), ...links].includes(name)
    }
    const timed = (entry) => {
      const navigation = entry.entryType === 'navigation'
      if (entry.responseEnd <= 0 || (navigation && arrived) || iconOfTab(entry)) return
      arrived ||= navigation
      loaded.add(entry.name)
      if (/^(fetch|xmlhttprequest)$/.test(entry.initiatorType)) {
        const mine = own.get(entry.name) ?? 0
        if (mine > 0) return void own.set(entry.name, mine - 1)
        const start = view.performance.timeOrigin + entry.startTime
        const off = (one) => Math.abs(one.at - start)
        const [call] = [...untimed, ...calls].filter((one) => one.url === entry.name && !one.timing).sort((a, b) => off(a) - off(b))
        if (call) return void Object.assign(call, { timing: timingOf(entry) }, sizesOf(entry))
      }
      push({
        type: 'request',
        at: Math.round(view.performance.timeOrigin + entry.startTime),
        duration: Math.round(entry.responseEnd - entry.startTime),
        method: 'GET',
        url: entry.name,
        kind: kindOf(entry.initiatorType, entry.name),
        status: entry.responseStatus || undefined,
        timing: timingOf(entry),
        ...sizesOf(entry),
      })
    }

    if (options.network !== false) {
      if (ask) {
        view.fetch = function (input, init) {
          const call = begin(init?.method ?? input?.method ?? 'GET', input?.url ?? String(input))
          return ask.apply(view, arguments).then(
            (response) => {
              finish(call, response.status, response.statusText)
              return response
            },
            (error) => {
              finish(call, 0, undefined, clip(show(error?.message ?? error), 200))
              throw error
            },
          )
        }
      }
      const http = view.XMLHttpRequest?.prototype
      if (http) {
        const { open, send } = http
        const opened = new WeakMap()
        http.open = function (method, url, ...rest) {
          opened.set(this, [method, url])
          return open.call(this, method, url, ...rest)
        }
        http.send = function (...args) {
          const call = begin(...(opened.get(this) ?? ['GET', '']))
          this.addEventListener('loadend', () => {
            finish(call, this.status, this.statusText, this.status ? undefined : 'The request failed or was cancelled')
          })
          return send.apply(this, args)
        }
      }
    }
    if (view.PerformanceObserver) {
      const observer = new view.PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          if (options.network !== false) timed(entry)
          else loaded.add(entry.name)
        }
      })
      for (const type of ['navigation', 'resource']) observer.observe({ type, buffered: true })
    }

    const rules = view.CSSStyleSheet?.prototype ?? {}
    for (const name of ['insertRule', 'deleteRule', 'replace', 'replaceSync']) {
      const run = rules[name]
      if (!run) continue
      rules[name] = function (...args) {
        versions.set(this, (versions.get(this) ?? 0) + 1)
        dirty = true
        return run.apply(this, args)
      }
    }

    const observer = view.MutationObserver ? new view.MutationObserver(() => (dirty = true)) : undefined
    const see = (root) => {
      if (seen.has(root)) return
      seen.add(root)
      observer?.observe(root, { subtree: true, childList: true, attributes: true, characterData: true })
      for (const name of ['input', 'change', 'scroll', 'toggle']) root.addEventListener(name, () => (dirty = true), { capture: true, passive: true })
    }

    const keep = (url, line) => {
      const size = (line.text ?? line.data).length
      if (size > limits.resource * 2 || size > room) return
      room -= size
      held.push({ type: 'resource', url: cleanUrl(url), ...line })
    }

    const drawn = (source, width, height) => {
      const scale = Math.min(1, Math.sqrt(limits.drawing / Math.max(width * height, 1)))
      if (!(width > 0 && height > 0)) return ''
      try {
        const canvas = view.document.createElement('canvas')
        canvas.width = Math.max(1, Math.round(width * scale))
        canvas.height = Math.max(1, Math.round(height * scale))
        canvas.getContext('2d').drawImage(source, 0, 0, canvas.width, canvas.height)
        return canvas.toDataURL('image/webp', 0.8).split(',')[1] ?? ''
      } catch {
        return ''
      }
    }

    const read = (blob) =>
      new Promise((done) => {
        const reader = new view.FileReader()
        reader.onload = () => done(String(reader.result).split(',')[1] ?? '')
        reader.onerror = () => done('')
        reader.readAsDataURL(blob)
      })

    const fetched = async (url) => {
      const local = url.startsWith('blob:')
      if (!ask || (!local && new URL(url).origin !== view.location.origin)) return ''
      own.set(url, (own.get(url) ?? 0) + 1)
      try {
        const answer = await ask.call(view, url, local ? undefined : { cache: 'only-if-cached', mode: 'same-origin' })
        return answer.ok ? await read(await answer.blob()) : ''
      } catch {
        return ''
      }
    }

    const want = (url, image) => {
      if (!url || url.startsWith('data:') || asked.has(url) || asked.size >= limits.events) return
      asked.add(url)
      const taking = fetched(url)
        .then((data) => data || (image ? drawn(image, image.naturalWidth, image.naturalHeight) : ''))
        .then((data) => {
          if (data) keep(url, { data })
          else asked.delete(url)
        })
        .catch(() => {})
        .finally(() => pending.delete(taking))
      pending.add(taking)
    }

    const wantedBy = (css, base) => {
      for (const [, , address] of css.matchAll(/url\(\s*(["']?)([^"')]+)\1\s*\)/g)) {
        const url = absolute(address, base)
        if (loaded.has(url)) want(url)
      }
    }

    const cssOf = (sheet, base) => {
      const mark = `${versions.get(sheet) ?? 0}:${sheet.ownerNode?.textContent?.length ?? 0}`
      const known = sheets.get(sheet)
      if (known?.mark === mark && known.count === sheet.cssRules.length) return known.text
      const list = Array.from(sheet.cssRules)
      const text = list.map((rule) => rule.cssText).join('\n')
      const clean = cleanCss(text)
      sheets.set(sheet, { mark, count: list.length, text: clean })
      for (const { styleSheet } of list) if (styleSheet?.href) linked(styleSheet)
      wantedBy(text, base)
      return clean
    }

    const linked = (sheet) => {
      try {
        const known = sheets.get(sheet)?.text
        asked.add(sheet.href)
        const text = cssOf(sheet, sheet.href)
        if (text !== known) keep(sheet.href, { text })
      } catch {
        return
      }
    }

    const matches = (element, selector) => {
      try {
        return selector !== '' && element.matches(selector)
      } catch {
        return false
      }
    }

    const pictureOf = (element, width, height) => {
      const data = drawn(element, width, height)
      if (!data) return undefined
      let url = pictures.get(data)
      if (!url) {
        url = `mitoshi:picture/${pictures.size + 1}`
        pictures.set(data, url)
        keep(url, { data })
      }
      return url
    }

    const secretOf = (element) => {
      if (matches(element, SECRET)) secrets.add(element)
      return secrets.has(element)
    }

    const look = ({ target, point } = {}) => {
      const document = view.document
      const targets = new Set([].concat(target ?? []))
      const nodes = []
      let left = limits.nodes
      let cut = false

      const styled = (sheet, base) => {
        try {
          return cssOf(sheet, base)
        } catch {
          return ''
        }
      }

      const adopted = (root, base) =>
        Array.from(root.adoptedStyleSheets ?? [], (sheet) => nodes.push(['TEMPLATE', { ':style_sheet': styled(sheet, base) }]))

      const state = (element, attributes, masked) => {
        const tag = element.nodeName
        const type = String(element.type ?? '').toLowerCase()
        if (tag === 'INPUT' || tag === 'TEXTAREA') {
          if (type === 'checkbox' || type === 'radio') attributes[':checked'] = String(element.checked)
          if (PLAIN_FIELDS.has(type)) {
            if (element.value && element.hasAttribute('value')) attributes.value = masked ? veil(element.value) : element.value
          } else if (type !== 'hidden' && type !== 'file') {
            const hidden = element.value && (masked || secretOf(element))
            if (hidden) remember(element.value)
            attributes[':value'] = hidden ? HIDDEN : clip(element.value, limits.text)
          }
        }
        if (tag === 'OPTION') attributes[':selected'] = String(element.selected)
        if ((tag === 'PROGRESS' || tag === 'METER') && element.hasAttribute('value')) attributes.value = String(element.value)
        if (tag === 'DIALOG' && element.open) attributes[':dialog_open'] = matches(element, ':modal') ? 'modal' : 'open'
        if (element.popover && matches(element, ':popover-open')) attributes[':popover_open'] = 'true'
        const scroller = element === element.ownerDocument.documentElement ? element.ownerDocument.scrollingElement : element
        if (scroller?.scrollTop > 0) attributes[':scroll_top'] = String(Math.round(scroller.scrollTop))
        if (scroller?.scrollLeft > 0) attributes[':scroll_left'] = String(Math.round(scroller.scrollLeft))
        if (targets.has(element)) attributes[':target'] = ''
      }

      const media = (element, attributes, masked, base) => {
        const tag = element.localName
        if (masked) return
        if (tag === 'img' && element.currentSrc) {
          const data = element.currentSrc.startsWith('data:')
          attributes[':current_src'] = data ? clip(element.currentSrc, limits.resource) : cleanUrl(element.currentSrc)
          if (element.complete && element.naturalWidth > 0) want(absolute(element.currentSrc, base), element)
        }
        if (tag === 'canvas') attributes[':picture'] = pictureOf(element, element.width, element.height)
        if (tag === 'video' && element.readyState > 1) attributes[':picture'] = pictureOf(element, element.videoWidth, element.videoHeight)
        for (const address of [tag === 'image' && element.href?.baseVal, element.poster, tag === 'input' && element.src]) {
          if (address) want(absolute(address, base))
        }
      }

      const kept = (element, name, value, base) => {
        if (name === 'style') {
          if (!value.includes('url(')) return value
          wantedBy(value, base)
          return cleanCss(value)
        }
        if (!/^(xlink:)?href$/.test(name) || value.startsWith('#')) return value
        return element.localName === 'a' || element.localName === 'area' ? '#' : cleanUrl(absolute(value, base))
      }

      const described = (element, masked, base) => {
        const attributes = {}
        for (const { name, value } of Array.from(element.attributes)) {
          if (UNKEPT.test(name) || value.length > limits.resource || (masked && !LOOKS.test(name))) continue
          if (name === 'src' && element.localName !== 'input') continue
          attributes[name] = kept(element, name, value, base)
        }
        state(element, attributes, masked)
        media(element, attributes, masked, base)
        return attributes
      }

      const link = (element) => {
        const { sheet } = element
        if (!sheet?.href || !matches(element, '[rel~="stylesheet" i]')) return undefined
        linked(sheet)
        const media = sheet.disabled ? 'not all' : sheet.media.mediaText
        return nodes.push(['LINK', { rel: 'stylesheet', href: cleanUrl(sheet.href), ...(media ? { media } : {}) }])
      }

      const style = (element, base) => {
        const { sheet } = element
        const text = sheet ? styled(sheet, base) : ''
        const media = sheet?.disabled ? 'not all' : element.getAttribute('media')
        return nodes.push(['STYLE', media ? { media } : 0, ...(text ? [text] : [])])
      }

      const framed = (element, depth) => {
        try {
          const inner = element.contentDocument
          return inner?.documentElement ? { address: cleanUrl(inner.baseURI), id: rooted(inner, depth + 1) } : undefined
        } catch {
          return undefined
        }
      }

      const children = (parent, depth, masked, base) => {
        const kids = []
        for (const kid of parent.childNodes) {
          if (kid.nodeType === 3 && kid.nodeValue) kids.push(masked ? veil(kid.nodeValue) : veiled(clip(kid.nodeValue, limits.text)))
          else if (kid.nodeType === 1) {
            const id = walk(kid, depth + 1, masked, base)
            if (id) kids.push(id)
          }
        }
        return kids
      }

      const walk = (element, depth, inherited, base) => {
        const tag = element.nodeName
        if (DROPPED.has(tag.toUpperCase())) return undefined
        if (tag === 'META') {
          return matches(element, '[name="color-scheme" i]') ? nodes.push(['META', { name: 'color-scheme', content: element.content }]) : undefined
        }
        if (left-- <= 0 || depth > limits.depth) {
          cut = true
          return undefined
        }
        if (tag === 'LINK') return link(element)
        if (tag.toUpperCase() === 'STYLE') return style(element, base)
        const masked = inherited || matches(element, masks)
        const attributes = described(element, masked, base)
        const kids = []
        if (element.shadowRoot) {
          see(element.shadowRoot)
          const inside = children(element.shadowRoot, depth + 1, masked, base)
          kids.push(nodes.push(['TEMPLATE', { ':shadow_root': 'open' }, ...inside, ...adopted(element.shadowRoot, base)]))
        }
        if (tag === 'IFRAME' || tag === 'FRAME') {
          const inner = masked ? undefined : framed(element, depth)
          if (inner?.id) {
            attributes[':address'] = inner.address
            kids.push(inner.id)
          }
        } else if (tag !== 'TEXTAREA' && tag !== 'CANVAS') {
          kids.push(...children(element, depth, masked, base))
        }
        if (element === element.ownerDocument.documentElement) kids.push(...adopted(element.ownerDocument, base))
        return nodes.push([tag, Object.keys(attributes).length > 0 ? attributes : 0, ...kids])
      }

      const rooted = (inner, depth) => {
        see(inner)
        return walk(inner.documentElement, depth, false, inner.baseURI)
      }

      observer?.takeRecords()
      dirty = false
      const root = document?.documentElement ? rooted(document, 0) : undefined
      return {
        at: now(),
        url: cleanUrl(document.baseURI),
        width: view.innerWidth,
        height: view.innerHeight,
        dark: Boolean(view.matchMedia?.('(prefers-color-scheme: dark)').matches),
        quirks: document.compatMode === 'BackCompat',
        ...point,
        nodes,
        root,
        cut,
      }
    }

    const news = (last = false) => {
      const ready = calls.filter((call) => last || (call.done && (call.timing || now() - call.at - call.duration > limits.patience)))
      for (const call of ready) calls.splice(calls.indexOf(call), 1)
      untimed.push(...ready.filter((call) => !call.timing))
      untimed.splice(0, untimed.length - limits.events)
      const requests = ready.map(({ done, ...call }) => ({ ...call, duration: call.duration ?? now() - call.at }))
      const lost = dropped > 0 ? [{ type: 'cut', part: 'console' }] : []
      dropped = 0
      const said = [...events.splice(0), ...requests].map((event) => {
        const { text, url, failure } = event
        return {
          ...event,
          ...(text === undefined ? {} : { text: veiled(text) }),
          ...(url === undefined ? {} : { url: veiled(cleanUrl(url)) }),
          ...(failure === undefined ? {} : { failure: veiled(failure) }),
        }
      })
      const fresh = held.slice(told)
      told = held.length
      return [...said, ...fresh, ...lost]
    }

    const mine = view.document
    const live = () => {
      try {
        return view.document === mine
      } catch {
        return false
      }
    }

    return {
      live,
      look,
      news,
      again: () => {
        news(true)
        told = 0
      },
      changed: () => dirty || (observer?.takeRecords().length ?? 0) > 0,
      settled: async () => {
        while (pending.size > 0) await Promise.all(pending)
      },
      hide: (element) => {
        secrets.add(element)
        dirty = true
      },
      remember,
      veiled,
      secret: (element) => secretOf(element) || (masks !== '' && Boolean(element.closest?.(masks))),
    }
  }

  /** Collects the lines of one attempt of a test. Steps are opened and ended, pages come from `look()`, everything else from `news()`; `text()` is the file. */
  const record = (about = {}) => {
    const { limits: given, started = now(), ...head } = about
    const limits = { ...LIMITS, ...given }
    const lines = []
    const table = new Map()
    const open = new Set()
    const cuts = new Set()
    let size = 0
    let steps = 0
    let count = 0

    const since = (at) => Math.max(0, Math.round((at ?? now()) - started))

    const write = (line, share) => {
      const text = `${JSON.stringify(line)}\n`
      if (size + text.length > limits.total * share) return false
      size += text.length
      lines.push(text)
      return true
    }

    const cut = (part) => {
      if (cuts.has(part)) return
      cuts.add(part)
      write({ type: 'cut', part }, 2)
    }

    const faultOf = (error) => clip(show(error?.message ?? error), 8_000)

    const add = (events) => {
      for (const event of events ?? []) {
        const { type, at, ...rest } = event
        if (type === 'cut') cut(event.part)
        else if (type === 'resource') write(event, 0.8)
        else if (!write({ type, at: since(at), ...rest }, 1.1)) cut(type === 'request' ? 'requests' : 'console')
      }
    }

    const page = (step, when, seen, vital = false) => {
      if (!seen?.root) return true
      if (seen.cut) cut('pages')
      const from = count + 1
      const fresh = []
      const added = []
      const ids = [0]
      for (const [tag, attributes, ...kids] of seen.nodes) {
        const node = [tag, attributes, ...kids.map((kid) => (typeof kid === 'number' ? ids[kid] : kid))]
        const key = JSON.stringify(node)
        let id = table.get(key)
        if (id === undefined) {
          id = ++count
          table.set(key, id)
          added.push(key)
          fresh.push(node)
        }
        ids.push(id)
      }
      const { nodes, root, cut: partial, at, ...rest } = seen
      if (write({ type: 'page', step, when, at: since(at), ...rest, from, root: ids[root], nodes: fresh }, vital ? 1.1 : 0.8)) return true
      for (const key of added) table.delete(key)
      count = from - 1
      cut('pages')
      return false
    }

    const step = ({ parent, at, ...said }) => {
      const id = ++steps
      const line = { type: 'step', id, parent: parent?.id, at: since(at), ...said }
      let refused
      const one = {
        id,
        line,
        page: (when, seen) => {
          if (!page(id, when, seen)) refused = [when, seen]
        },
        end: (error, ended) => {
          if (!open.delete(one)) return
          if (error !== undefined && refused) page(id, ...refused, true)
          write(line, 1.2)
          write({ type: 'end', id, at: since(ended), error: error === undefined ? undefined : faultOf(error) }, 1.2)
        },
      }
      open.add(one)
      return one
    }

    write({ type: 'replay', format: FORMAT, started_at: new Date(started).toISOString(), ...head }, 2)
    return {
      add,
      cut,
      step,
      page: (when, seen) => void page(0, when, seen),
      picture: (data, about = {}) => {
        if (!write({ type: 'picture', at: since(about.at), width: about.width, height: about.height, data }, 0.8)) cut('frames')
      },
      source: (file, text) => void write({ type: 'source', file, text: clip(text, limits.resource) }, 0.9),
      error: (error) => void write({ type: 'error', text: faultOf(error) }, 1.2),
      size: () => size,
      text: () => {
        for (const { line } of open) write(line, 1.2)
        open.clear()
        return `${lines.join('')}${JSON.stringify({ type: 'done', at: since() })}\n`
      },
    }
  }

  const placeIn = (stack, spec) => {
    const places = String(stack ?? '')
      .split('\n')
      .map((line) => /(?:webpack(?:-internal)?:\/\/[^/]*\/)?(?:\.\/)?([^\s():]+\.[cm]?[jt]sx?):(\d+):(\d+)\)?$/.exec(line.trim()))
      .filter(Boolean)
      .map(([, file, line, column]) => ({ file, line: Number(line), column: Number(column) }))
    return places.find(({ file }) => spec && file.endsWith(spec)) ?? places.find(({ file }) => !file.includes('node_modules') && !file.startsWith('/'))
  }

  /** Records the end-to-end tests of Cypress from its documented events. Call it once in the support file; the task `mitoshi:replay` of the configuration writes the file. */
  const cypress = (options = {}) => {
    const { Cypress, cy, beforeEach, afterEach, after } = globalThis
    if (Cypress.config('isInteractive') && !options.interactive) return
    const limits = { ...LIMITS, ...options.limits }
    let tape
    let about
    let eye
    let current
    let last
    let touched = false
    let spent = 0

    const start = () => {
      const { browser = {}, version } = Cypress
      tape = record({ limits, tool: 'cypress', version, browser: [browser.name, browser.majorVersion].filter(Boolean).join(' ') })
      about = undefined
      current = undefined
      last = undefined
      touched = false
      spent = 0
      eye?.again()
    }

    const guard =
      (run) =>
      (...args) => {
        try {
          run(...args)
        } catch (error) {
          tape?.cut('pages')
          if (options.debug) throw error
        }
      }

    const get = (command, name) => command?.get?.(name) ?? command?.attributes?.[name]

    const elementsOf = (subject) =>
      Array.from(subject?.jquery ? subject.toArray() : [subject])
        .filter((one) => one?.nodeType === 1)
        .slice(0, 20)

    const tell = (all) => {
      if (tape && eye && touched) tape.add(eye.news(all))
    }

    const look = (target) => {
      if (!eye?.live()) return undefined
      touched = true
      const marked = target?.length > 0
      if (last && !marked && !last.marked && !eye.changed()) return last.page
      if (spent > limits.time) {
        tape.cut('pages')
        return undefined
      }
      const from = now()
      const page = eye.look({ target })
      spent += now() - from
      last = { page, marked }
      return page
    }

    const argument = (value) => {
      if (typeof value === 'number') return String(value)
      if (typeof value === 'string') return clip(cleanUrl(value), 200)
      if (Object.prototype.toString.call(value) === '[object RegExp]') return clip(String(value), 200)
      if (value?.jquery || value?.nodeType) return elementsOf(value).slice(0, 1).map(nameOf).join('')
      if (typeof value?.url === 'string') return [value.method, clip(cleanUrl(value.url), 200)].filter(Boolean).join(' ')
      return ''
    }

    const said = (command) => {
      const name = String(get(command, 'name') ?? 'command')
      const args = Array.from(get(command, 'args') ?? [])
      const quiet = QUIET.has(name) || args.some((arg) => arg?.log === false) || String(args[0]).startsWith('mitoshi:')
      if (quiet) return { kind: 'action', name, quiet }
      if (ASSERTS.has(name)) return { kind: 'assert', name, chainer: argument(args[0]), wanted: args.slice(1).map((arg) => (typeof arg === 'number' ? arg : argument(arg))).filter((arg) => arg !== '') }
      if (ACTS.test(name)) return { kind: 'action', name, value: argument(args[0]) || undefined }
      const pair = /^(contains|viewport|scrollTo)$/.test(name) || (/^(request|intercept)$/.test(name) && /^[A-Z]+$/.test(args[0]))
      const words = TOLD.has(name) ? args.slice(0, pair ? 2 : 1).map(argument) : []
      return { kind: 'action', name, target: words.filter(Boolean).join(' ') }
    }

    const described = (element) => {
      const text = LABELLED.has(element.localName) && !eye?.secret(element) ? String(element.textContent).trim().replace(/\s+/g, ' ') : ''
      return text && text.length <= 40 ? `${nameOf(element)} "${text}"` : nameOf(element)
    }

    const phrase = ({ words, elements }) => {
      const { kind, name, target, value, chainer, wanted = [] } = words
      const hidden = elements.some((element) => eye?.secret(element))
      const quoted = (text) => JSON.stringify(hidden ? HIDDEN : text)
      const line = { kind, name, target: target || (elements.length > 0 ? described(elements[0]) : undefined) }
      if (chainer) return { ...line, name: [name, chainer, ...wanted.map(quoted)].join(' ') }
      if (value === undefined || !TYPED.test(name)) return line
      if (hidden) eye.remember(value)
      return { ...line, name: `${name} ${hidden || elements.length > 0 || name !== 'type' ? quoted(value) : JSON.stringify(HIDDEN)}` }
    }

    const clean = (error) => {
      const text = String(error?.message ?? error ?? 'Failed')
      return eye ? eye.veiled(text) : text
    }

    const finish = (error) => {
      if (!current) return
      const one = current
      const failed = error !== undefined
      current = undefined
      if (one.words.quiet && ACTS.test(one.words.name)) for (const element of one.elements) eye?.hide(element)
      if (one.words.quiet && (!failed || one.told)) return
      const step = tape.step({ ...phrase(one), ...one.place, at: one.at })
      step.page('before', one.before)
      step.page('after', one.seen ?? look(one.elements))
      step.end(failed ? clean(error) : undefined)
    }

    const attach = guard((view) => {
      tell(true)
      eye = watch(view, { ...options, limits })
      last = undefined
      touched = Boolean(about)
    })

    Cypress.on('test:before:run', guard(start))
    Cypress.on('window:before:load', attach)

    Cypress.on(
      'command:start',
      guard((command) => {
        const title = Cypress.currentTest?.titlePath ?? []
        const retry = Cypress.currentRetry ?? 0
        const key = JSON.stringify([title, retry])
        if (!tape || (about && about.key !== key)) start()
        about = { key, title, retry }
        finish()
        const words = said(command)
        current = { command, words, at: now(), elements: [], before: words.quiet ? undefined : look() }
      }),
    )

    Cypress.on(
      'command:end',
      guard((command) => {
        if (current?.command !== command) return
        if (current.elements.length === 0) current.elements = elementsOf(get(command, 'subject'))
        finish()
        tell(false)
      }),
    )

    const asserted = (attributes, elements) => {
      const failed = attributes.state === 'failed'
      const seen = (current ?? tape).asserts ?? new Set()
      if (attributes.state === 'pending' || seen.has(attributes.id)) return
      Object.assign(current ?? tape, { asserts: seen.add(attributes.id) })
      if (failed && current) current.told = true
      const hidden = elements.some((element) => eye?.secret(element))
      const text = String(attributes.message ?? '').replace(/\*\*([^*]*)\*\*/g, (all, value) => (hidden && !value.startsWith('<') ? HIDDEN : value))
      const step = tape.step({ kind: 'assert', name: 'expect', target: clean(clip(text, 300)) })
      step.page('after', look(elements))
      step.end(failed ? clean(attributes.err ?? attributes.error) : undefined)
    }

    const logged = guard((attributes) => {
      if (!tape || !attributes || attributes.event) return
      const elements = elementsOf(attributes.$el)
      if (attributes.name === 'assert' && !ASSERTS.has(current?.words.name)) return asserted(attributes, elements)
      if (!current) return
      if (elements.length > 0) {
        const first = current.elements.length === 0
        current.elements = elements
        if (first && current.words.value !== undefined) current.before = look(elements)
      }
      const { coords } = attributes
      if (current.before && coords?.left >= 0 && coords.top >= 0) current.before = { ...current.before, x: coords.left, y: coords.top }
      if (attributes.state === 'failed') current.seen ??= look(current.elements)
    })
    Cypress.on('log:added', logged)
    Cypress.on('log:changed', logged)

    const save = (test) => {
      const kept = tape
      if (!kept || kept.saved || !about) return
      const failed = test?.state === 'failed' || Boolean(test?.err)
      if (options.keep !== 'all' && !failed && !(about.retry > 0)) return
      kept.saved = true
      if (failed) {
        const error = test.err ?? 'Failed'
        if (current) current.place = placeIn(error.stack, Cypress.spec?.relative)
        guard(finish)(error)
        kept.error(clean(error))
      }
      const watched = touched ? eye : undefined
      const { title, retry } = about
      const spec = Cypress.spec?.relative
      cy.on('fail', (error) => {
        if (!String(error?.message).includes('mitoshi:replay')) throw error
      })
      cy.wrap(null, { log: false }).then({ timeout: 10_000 }, () => watched?.settled().then(() => null))
      cy.wrap(null, { log: false }).then(() => {
        if (watched) kept.add(watched.news(true))
        const text = kept.text()
        for (let from = 0; from < text.length; from += 1_000_000) {
          const piece = text.slice(from, from + 1_000_000)
          cy.task('mitoshi:replay', { spec, title, retry, from, text: piece, last: from + piece.length >= text.length }, { log: false })
        }
      })
    }

    if (Cypress.testingType === 'component') {
      beforeEach(() => {
        cy.window({ log: false }).then((view) => {
          if (!eye?.live()) attach(view)
        })
      })
    }
    afterEach(function () {
      save(this.currentTest)
    })
    after(() => {
      if (current) save({ state: 'failed' })
    })
  }

  let eye
  const MitoshiReplay = {
    format: FORMAT,
    watch,
    record,
    cypress,
    start: (options) => void (eye ??= watch(globalThis, options)),
    look: (options) => {
      eye ??= watch(globalThis)
      return { page: eye.look(options), news: eye.news() }
    },
    rest: async () => {
      await eye?.settled()
      return eye?.news(true) ?? []
    },
  }
  globalThis.MitoshiReplay ??= MitoshiReplay
  if (typeof module === 'object' && module) module.exports = MitoshiReplay
})()
