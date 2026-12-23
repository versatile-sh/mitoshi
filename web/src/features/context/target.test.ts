import { describe, expect, it } from 'vite-plus/test'
import { href, runHref } from '../../app/route'
import { byKeyboard, CONTEXT_RUN, findThing, inRun, isOn, ofAttempt, thingAt, type Spot } from './target'

const run = { repo: 'acme/shop', id: 512, attempt: 2 }

describe('thingAt', () => {
  it('reads a run from its address, on whichever tab the link opens it', () => {
    expect(thingAt(runHref(run))).toEqual({ kind: 'run', run, href: '/run/acme/shop/512/2' })
    expect(thingAt(runHref(run, { tab: 'failures' }))).toMatchObject({ kind: 'run', run })
  })

  it('reads the job, the step and the log line inside a run', () => {
    expect(thingAt(runHref(run, { tab: 'jobs', job: 7 }))).toMatchObject({ kind: 'job', run, job: 7 })
    expect(thingAt(runHref(run, { job: 7, step: 3 }))).toMatchObject({ kind: 'step', run, job: 7, step: 3 })
    expect(thingAt(runHref(run, { tab: 'jobs', job: 7, step: 3, line: 90 }))).toMatchObject({
      kind: 'line',
      job: 7,
      step: 3,
      line: 90,
    })
    expect(thingAt(runHref(run, { job: 7, line: 90 }))).toMatchObject({ kind: 'line', step: null, line: 90 })
  })

  it('reads a test of a run and a test of a repository', () => {
    expect(thingAt(runHref(run, { tab: 'tests', tests: { test: 'ab12' } }))).toMatchObject({
      kind: 'test',
      repo: 'acme/shop',
      test: 'ab12',
      run,
    })
    expect(thingAt(href({ name: 'e2e', repo: 'acme/shop', test: 'ab12' }))).toMatchObject({
      kind: 'test',
      repo: 'acme/shop',
      test: 'ab12',
      run: null,
    })
  })

  it('reads a pull request and one of its files, a workflow and a repository with its tab', () => {
    expect(thingAt('/pr/acme/shop/41')).toMatchObject({ kind: 'pr', repo: 'acme/shop', number: 41 })
    expect(thingAt('/pr/acme/shop/41?tab=files&file=web%2Fsrc%2Fmain.ts')).toMatchObject({
      kind: 'file',
      number: 41,
      file: 'web/src/main.ts',
    })
    expect(
      thingAt(
        href({ name: 'repo', repo: 'acme/shop', tab: 'workflows', workflow: '.github/workflows/ci.yml' }),
      ),
    ).toMatchObject({ kind: 'workflow', workflow: '.github/workflows/ci.yml' })
    expect(thingAt('/r/acme/shop')).toMatchObject({ kind: 'repo', repo: 'acme/shop', tab: 'overview' })
    expect(thingAt('/r/acme/shop/runs')).toMatchObject({ kind: 'repo', tab: 'runs' })
  })

  it('reads the only repository a page is narrowed to, and keeps the filter in its link', () => {
    for (const to of ['/tests/flaky?var-repo=acme/shop', '/tuning?tab=storage&var-repo=acme/shop'])
      expect(thingAt(to)).toEqual({ kind: 'repo', repo: 'acme/shop', tab: 'overview', href: to })
    expect(thingAt('/queue?var-repo=acme/shop&var-repo=acme/api')).toMatchObject({ kind: 'page' })
  })

  it('takes every other address of the app as a page', () => {
    expect(thingAt('/runs?status=failed')).toEqual({ kind: 'page', href: '/runs?status=failed' })
    expect(thingAt('/')).toMatchObject({ kind: 'page' })
  })

  it('completes an address that names only a job of the run on screen', () => {
    const here = '/run/acme/shop/512/2?tab=canvas'
    expect(thingAt(inRun({ job: 7 }), here)).toEqual({
      kind: 'job',
      run: { repo: 'acme/shop', id: 512, attempt: 2 },
      job: 7,
      href: runHref({ repo: 'acme/shop', id: 512, attempt: 2 }, { tab: 'jobs', job: 7 }),
    })
    expect(thingAt(inRun({ job: 7, step: 3 }), here)).toMatchObject({ kind: 'step', job: 7, step: 3 })
    expect(thingAt(inRun({ job: 7, step: 3, line: 90 }), here)).toMatchObject({ kind: 'line', line: 90 })
  })

  it('takes a job of a run that is not the one on screen when its address names the run', () => {
    expect(thingAt(inRun({ job: 7, step: 3 }, run), '/pr/acme/shop/41')).toMatchObject({
      kind: 'step',
      run,
      job: 7,
      step: 3,
    })
    expect(inRun({ job: 7 }, run)).toBe(runHref(run, { tab: 'jobs', job: 7 }))
  })

  it('has nothing for the part of a run on another page', () => {
    expect(thingAt(inRun({ job: 7 }), '/runs')).toBeNull()
    expect(thingAt(inRun({ job: 7 }))).toBeNull()
  })

  it('has nothing for an address that leaves the app or leads nowhere', () => {
    for (const address of [
      '',
      '#',
      '#content',
      'https://github.com/acme/shop',
      '/api/runs',
      '/nowhere/at/all',
    ])
      expect(thingAt(address)).toBeNull()
  })
})

describe('ofAttempt', () => {
  const latest = { ...run, attempt: 0 }
  const line = thingAt(inRun({ job: 7, step: 3, line: 90 }, latest))
  const whole = thingAt(runHref(latest))

  it('names the attempt a job, a step or a line belongs to, so that its link never leads to another one', () => {
    expect(line && ofAttempt(line, 2)).toEqual(thingAt(inRun({ job: 7, step: 3, line: 90 }, run)))
  })

  it('keeps the address while nobody knows the attempt, and where it names one', () => {
    const named = thingAt(inRun({ job: 7 }, run))
    expect(line && ofAttempt(line)).toEqual(line)
    expect(named && ofAttempt(named, 5)).toEqual(named)
  })

  it('leaves a run that is followed at its latest attempt', () => {
    expect(whole && ofAttempt(whole, 2)).toEqual(whole)
  })
})

type Fake = Pick<Spot<unknown>, 'localName' | 'classList' | 'getAttribute'> & {
  name: string
  children: Fake[]
  parentElement: Fake | null
  querySelectorAll: (selector: string) => Fake[]
}
type Attributes = Record<string, string>

const el = (localName: string, attributes: Attributes = {}, children: Fake[] = []): Fake => {
  const classes = (attributes['class'] ?? '').split(' ')
  const all = (of: Fake): Fake[] => of.children.flatMap((c) => [c, ...all(c)])
  const node: Fake = {
    name: attributes['id'] ?? localName,
    localName,
    parentElement: null,
    children,
    classList: { contains: (name) => classes.includes(name) },
    getAttribute: (name) => attributes[name] ?? null,
    querySelectorAll: (selector) =>
      all(node).filter(
        (c) => c.localName === 'a' && (selector === 'a' || c.classList.contains(selector.slice(2))),
      ),
  }
  for (const child of children) child.parentElement = node
  return node
}

const shown = (from: Fake) => {
  const hit = findThing(from)
  return hit && { kind: hit.thing.kind, at: hit.at.name, mark: hit.mark.name }
}

const rowLink = (id: string, to: string) => el('a', { id, class: 'route-link row-link', href: to })

describe('findThing', () => {
  it('takes the link that holds the element and marks it', () => {
    const icon = el('svg')
    el('p', {}, [el('a', { id: 'crumb', href: '/r/acme/shop' }, [icon])])
    expect(shown(icon)).toEqual({ kind: 'repo', at: 'crumb', mark: 'crumb' })
  })

  it('marks the whole row for the link that covers it', () => {
    const link = rowLink('title', '/run/acme/shop/512/2')
    el('tr', { id: 'row' }, [el('td', {}, [link])])
    expect(shown(link)).toEqual({ kind: 'run', at: 'title', mark: 'row' })
  })

  it('takes the link of the row for a control that is raised above it', () => {
    const star = el('button')
    el('li', { id: 'row' }, [el('span', {}, [star]), rowLink('name', '/r/acme/shop')])
    expect(shown(star)).toEqual({ kind: 'repo', at: 'name', mark: 'row' })
  })

  it('never takes the link of a row inside the one that was pressed', () => {
    const heading = el('button')
    el('li', { id: 'group' }, [
      heading,
      el('ul', {}, [el('li', { id: 'member' }, [rowLink('first', '/run/acme/shop/1/1')])]),
    ])
    expect(shown(heading)).toBeNull()
  })

  it('takes the only link to a thing of a row that has none of its own, and marks that link', () => {
    const text = el('span')
    el('li', { id: 'row' }, [
      text,
      el('a', { id: 'rule', href: '/alerting/rules?open=7' }),
      el('a', { id: 'run', href: '/run/acme/shop/512/2' }),
    ])
    expect(shown(text)).toEqual({ kind: 'run', at: 'run', mark: 'run' })
  })

  it('takes none of several links to things, and none of an article', () => {
    const [line, answer] = [el('span'), el('span')]
    el('li', {}, [line, el('a', { href: '/run/acme/shop/512/2' }), el('a', { href: '/r/acme/shop' })])
    el('article', {}, [answer, el('a', { href: '/run/acme/shop/512/2' })])
    expect(shown(line)).toBeNull()
    expect(shown(answer)).toBeNull()
  })

  it('takes a second link in a row for what it leads to', () => {
    const branch = el('a', { id: 'repo', href: '/r/acme/shop' })
    el('tr', { id: 'row' }, [rowLink('title', '/run/acme/shop/512/2'), branch])
    expect(shown(branch)).toEqual({ kind: 'repo', at: 'repo', mark: 'repo' })
  })

  it('leaves out what every page has in common, which a link takes along when someone reaches for it', () => {
    const link = el('a', { href: '/runs?status=failed&range=7d&demo&var-repo=acme/web' })
    expect(findThing(link)?.thing).toEqual({ kind: 'page', href: '/runs?status=failed' })
  })

  it('takes the words of a link that says a filter itself, not what it mixed them with', () => {
    const said = '/queue?var-repo=acme/shop'
    const link = el('a', { href: `${said}&range=7d`, 'data-context': said })
    expect(findThing(link)?.thing.href).toBe(said)
  })

  it('takes a row that is no link from its attribute, and nothing from an empty one', () => {
    const label = el('span')
    el('button', { id: 'job', 'data-context': '/run/acme/shop/512/2?tab=jobs&job=7' }, [label])
    expect(shown(label)).toEqual({ kind: 'job', at: 'job', mark: 'job' })
    const quiet = el('span')
    el('li', {}, [el('div', { 'data-context': '' }, [quiet]), rowLink('name', '/r/acme/shop')])
    expect(shown(quiet)).toBeNull()
  })

  it('reads a job without its run from the run around it, on a page that is not the one of that run', () => {
    const label = el('span')
    el('div', { [CONTEXT_RUN]: runHref(run) }, [
      el('button', { id: 'job', 'data-context': inRun({ job: 7 }) }, [label]),
    ])
    for (const here of ['/pr/acme/shop/41', '/run/acme/shop/9/1'])
      expect(findThing(label, here)?.thing).toMatchObject({ kind: 'job', run, job: 7 })
  })

  it('takes the name of a page for what the page is about, whatever is open in it', () => {
    const [name, words] = [el('h1'), el('span')]
    el('span', { id: 'crumb', 'aria-current': 'page' }, [words])
    const about = (here: string) => findThing(name, here)?.thing
    expect(about('/run/acme/shop/512/2?tab=jobs&job=7')).toEqual({
      kind: 'run',
      run,
      href: '/run/acme/shop/512/2',
    })
    expect(about('/pr/acme/shop/41?tab=files')).toMatchObject({ kind: 'pr', href: '/pr/acme/shop/41' })
    expect(about('/r/acme/shop/runs')).toMatchObject({ kind: 'repo', tab: 'overview' })
    expect(about(href({ name: 'e2e', repo: 'acme/shop', test: 'ab12' }))).toMatchObject({ kind: 'test' })
    expect(findThing(words, '/pr/acme/shop/41')?.mark.name).toBe('crumb')
  })

  it('leaves the browser its menu on the name of a page that only lists things', () => {
    for (const here of ['/', '/runs?status=failed', '/tests/flaky', '/settings/display'])
      expect(findThing(el('h1'), here)).toBeNull()
  })

  it('leaves the browser its menu in fields, on links that leave the app and on the page', () => {
    const search = el('input', { type: 'search' })
    const editor = el('span')
    const out = el('a', { href: 'https://github.com/acme/shop' })
    const text = el('p')
    el('li', {}, [
      search,
      el('div', { contenteditable: 'true' }, [editor]),
      out,
      rowLink('n', '/r/acme/shop'),
    ])
    el('main', {}, [text])
    for (const at of [search, editor, out, text]) expect(shown(at)).toBeNull()
  })

  it('does not count a checkbox as a field', () => {
    const box = el('input', { type: 'checkbox' })
    el('li', { id: 'row' }, [box, rowLink('name', '/r/acme/shop')])
    expect(shown(box)).toEqual({ kind: 'repo', at: 'name', mark: 'row' })
  })
})

describe('isOn', () => {
  const boxes = [
    { left: 10, top: 10, right: 50, bottom: 20 },
    { left: 10, top: 20, right: 30, bottom: 30 },
  ]

  it('tells a point on the selected text from one beside it', () => {
    expect(isOn(boxes, 40, 15)).toBe(true)
    expect(isOn(boxes, 40, 25)).toBe(false)
    expect(isOn([], 40, 15)).toBe(false)
  })
})

describe('byKeyboard', () => {
  it('is true only when no pointer asked for the menu', () => {
    expect(byKeyboard({ button: 0, ctrlKey: false, pointerType: 'mouse' })).toBe(true)
    expect(byKeyboard({ button: 0, ctrlKey: false })).toBe(true)
    expect(byKeyboard({ button: 2, ctrlKey: false, pointerType: 'mouse' })).toBe(false)
    expect(byKeyboard({ button: 0, ctrlKey: true, pointerType: 'mouse' })).toBe(false)
    expect(byKeyboard({ button: 0, ctrlKey: false, pointerType: 'touch' })).toBe(false)
  })
})
