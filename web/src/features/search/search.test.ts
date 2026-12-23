import { describe, expect, it } from 'vite-plus/test'
import { prSummary } from '../prs/testData'
import { closeHelp, readHelp } from '../help/helpStore'
import { entryOf } from './entry'
import { searchOf, type Source } from './search'
import { known, run, source } from './testData'

const ids = (over: Partial<Source>, text: string) => searchOf(source(over))(text).map((i) => i.id)

const found = (over: Partial<Source>, text: string) =>
  ids(over, text).filter((id) => !id.startsWith('further:'))

const groups = (over: Partial<Source>) => searchOf(source(over))('').map((i) => [i.group, i.id] as const)

const runs = [
  run({ id: 1, number: 690, title: 'Bump the runner', branch: 'main', actor: 'dev' }),
  run({ id: 2, number: 69, title: 'Fix the flaky cache', branch: 'fix/cache', actor: 'maria' }),
  run({ id: 3, number: 70, workflow: 'release', title: 'Cut v2', branch: 'main' }),
  run({ id: 4, number: 69, repo: 'acme/api', title: 'Another repository' }),
]

const act = (label: string, n: number) =>
  entryOf({ id: `act:${label}:${n}`, label, detail: `ci #${n}`, icon: 'refresh', kind: 'Action' })

const row = (over: Partial<Source>, text: string) => searchOf(source(over))(text)[0]

const impossible = (n: number) =>
  entryOf({
    id: `act:off:${n}`,
    label: 'Run failed jobs again',
    detail: `ci #${n} · switched off`,
    icon: 'refresh',
    kind: 'Action',
    disabled: true,
  })

describe('the search, once something is typed', () => {
  it('has the closest name on top from the first letter on', () => {
    expect(found({}, 'r')[0]).toBe('page:repos')
    expect(found({}, 'ru')[0]).toBe('page:runs')
    expect(found({}, 'runs')[0]).toBe('page:runs')
    expect(found({}, 'web')[0]).toBe('repo:acme/web')
  })

  it('gives a result the same row whatever is typed, so that it stays where it is', () => {
    const search = searchOf(source({ known: known({ runs }) }))
    const [a, b] = ['fla', 'flaky'].map((text) => search(text).find((i) => i.id === 'run:acme/web#2'))
    expect(a).toBeDefined()
    expect(a).toBe(b)
  })

  it('finds a page, a tab, a setting and a section of Settings', () => {
    expect(found({}, 'failures')).toContain('page:failures')
    expect(found({}, 'breakdown')).toContain('tab:/?tab=breakdown')
    expect(found({}, 'time zone')[0]).toBe('setting:display:timezone')
    expect(found({}, 'integrations')[0]).toBe('setting:integrations:')
  })

  it('puts a page before a single setting whose name fits as well, and a setting of that very name before both', () => {
    expect(found({}, 'cost')[0]).toBe('page:cost')
    expect(found({}, 'theme')[0]).toBe('setting:display:theme')
  })

  it('finds a page of Performance by its name, and by the one it had before', () => {
    const names = {
      'What to change': 'page:tuning',
      Tuning: 'page:tuning',
      'What if': 'tab:/tuning?tab=what-if',
      Queue: 'page:queue',
      'Queue time': 'page:queue',
      Runners: 'page:runners',
      'Runner sizes': 'page:runners',
      Caches: 'page:storage',
      'Caches and storage': 'page:storage',
      Waste: 'page:waste',
      Cost: 'page:cost',
      'CI cost': 'page:cost',
      Delivery: 'page:delivery',
    }
    const first = Object.keys(names).map((name) => [name, found({}, name.toLowerCase())[0]])
    expect(Object.fromEntries(first)).toEqual(names)
  })

  it('has the sections for administrators only for them', () => {
    expect(found({}, 'audit log')).not.toContain('setting:audit:')
    const who = { isAdmin: true, adminAi: false, isLocal: false }
    expect(found({ who }, 'audit log')[0]).toBe('setting:audit:')
  })

  it('finds a run by its number, its name, its branch, its repository and who started it', () => {
    const over = { known: known({ runs }) }
    expect(found(over, 'ci #69')[0]).toBe('run:acme/web#2')
    expect(found(over, 'flaky cache')[0]).toBe('run:acme/web#2')
    expect(found(over, 'fix/cache')).toContain('run:acme/web#2')
    expect(found(over, 'maria')).toContain('run:acme/web#2')
    expect(found(over, 'api 69')[0]).toBe('run:acme/api#4')
    expect(found(over, 'release')[0]).toBe('workflow:acme/web:release')
  })

  it('finds a run by its long id', () => {
    const over = { known: known({ runs: [run({ id: 50659250871, title: 'Known' })] }) }
    expect(found(over, '50659250871')).toEqual(['run:acme/web#50659250871'])
  })

  it('finds a pull request by its number and its title', () => {
    const prs = [prSummary({ repo: 'acme/web', number: 69, title: 'Cache the types', branch: 'types' })]
    const over = { known: known({ runs, prs }) }
    expect(found(over, '#69')[0]).toBe('pr:acme/web#69')
    expect(found(over, 'cache the types')[0]).toBe('pr:acme/web#69')
    expect(found(over, 'web#69')[0]).toBe('pr:acme/web#69')
  })

  it('finds a changed file of the pull request on screen by its name, its folder and its whole path', () => {
    const files = new Map([
      ['acme/web#69', ['go.mod', 'web/src/plan.ts', 'web/src/run/Shards.tsx']],
      ['acme/web#70', ['web/src/planner.ts']],
    ])
    const over = { known: known({ files }), here: '/pr/acme/web/69?tab=files' }
    expect(row(over, 'plan')).toMatchObject({
      label: 'plan.ts',
      detail: 'web/src',
      kind: 'Changed file',
      to: '/pr/acme/web/69?tab=files&file=web%2Fsrc%2Fplan.ts',
    })
    expect(found(over, 'plan')).toEqual(['file:acme/web#69:web/src/plan.ts'])
    expect(found(over, 'run shards')[0]).toBe('file:acme/web#69:web/src/run/Shards.tsx')
    expect(row(over, 'web/src/plan.ts')).toMatchObject({ label: 'plan.ts', detail: 'web/src' })
    expect(row(over, 'go.mod')?.detail).toBeUndefined()
    expect(found({ ...over, here: '/prs' }, 'plan')).toEqual([])
  })

  it('puts what belongs to the repository on screen before the same in another', () => {
    const over = { known: known({ runs }) }
    expect(found({ ...over, only: 'acme/api' }, '69').slice(0, 2)).toEqual([
      'run:acme/api#4',
      'run:acme/web#2',
    ])
    expect(found({ ...over, only: 'acme/web' }, '69')[0]).toBe('run:acme/web#2')
  })

  it('puts a favourite and a place opened lately before their equals', () => {
    const repos = ['acme/alpha', 'acme/apex', 'acme/api']
    const places = [{ to: '/r/acme/api' }]
    expect(found({ repos }, 'a').find((id) => id.startsWith('repo:'))).toBe('repo:acme/alpha')
    expect(found({ repos, favourites: ['acme/apex'] }, 'a')[0]).toBe('repo:acme/apex')
    expect(found({ repos, favourites: ['acme/apex'], places }, 'a')[0]).toBe('repo:acme/api')
  })

  it('finds one repository among a thousand, and its tabs beside its name', () => {
    const repos = Array.from({ length: 1000 }, (_, i) => `acme/service-${i}`)
    expect(found({ repos }, 'service-742')[0]).toBe('repo:acme/service-742')
    expect(found({ repos }, 'acme/service-742')[0]).toBe('repo:acme/service-742')
    expect(found({ repos }, 'service-742 logs')[0]).toBe('tab:/r/acme/service-742/logs')
  })

  it('looks for the letters of a slip only where nothing has the word', () => {
    const repos = ['acme/ledger', 'acme/leader']
    expect(found({ repos }, 'ldger')[0]).toBe('repo:acme/ledger')
    expect(found({ repos }, 'ledg')).toContain('repo:acme/ledger')
    expect(found({ repos }, 'ledg')).not.toContain('repo:acme/leader')
  })

  it('never lets one action on many runs hide the rest', () => {
    const otherActs = Array.from({ length: 20 }, (_, i) => act('Run failed jobs again', i))
    const list = found({ otherActs, known: known({ runs }) }, 'run')
    expect(list.filter((id) => id.startsWith('act:'))).toHaveLength(3)
    expect(list).toContain('page:local')
  })

  it('finds an action by what it does before what it is done to', () => {
    const over = { otherActs: [act('Cancel run', 69)], known: known({ runs }) }
    expect(found(over, 'cancel')[0]).toBe('act:Cancel run:69')
    expect(found(over, 'cancel 69')[0]).toBe('act:Cancel run:69')
    expect(found(over, 'ci #69')[0]).toBe('run:acme/web#2')
  })
})

describe('why a result is there', () => {
  it('is said by its row: who started a run, another word for a setting, another name of an action', () => {
    expect(row({ known: known({ runs }) }, 'mari')).toMatchObject({
      id: 'run:acme/web#2',
      detail: 'ci #69 · web · fix/cache · maria',
    })
    expect(row({}, 'appeara')).toMatchObject({
      id: 'setting:display:theme',
      detail: 'Settings · Display · appearance',
    })
    const retry = entryOf({
      id: 'act:a',
      label: 'Run again',
      icon: 'refresh',
      kind: 'Action',
      names: ['Retry'],
    })
    expect(row({ otherActs: [retry] }, 'retr')).toMatchObject({ id: 'act:a', detail: 'Retry' })
  })

  it('is the name of its key in the configuration file, for the destinations of alerts', () => {
    expect(found({}, 'sink')).toEqual(
      expect.arrayContaining(['tab:/alerting/sinks', 'setting:integrations:sinks']),
    )
  })

  it('is only a word about it where nothing has the word itself', () => {
    expect(found({}, 'cost')).toContain('page:cost')
    expect(found({}, 'cost')).not.toContain('page:overview')
    expect(row({}, 'glance')).toMatchObject({ id: 'page:overview', detail: 'glance' })
  })
})

describe('an action that is not possible here', () => {
  it('is told once, after everything that can be opened or done', () => {
    const list = found(
      { otherActs: [impossible(1), impossible(2), impossible(3)], known: known({ runs }) },
      'run',
    )
    expect(list.filter((id) => id.startsWith('act:'))).toEqual(['act:off:1'])
    expect(list.at(-1)).toBe('act:off:1')
    expect(list.length).toBeGreaterThan(3)
  })

  it('does not take a row from the runs on which it is possible', () => {
    const otherActs = [impossible(1), act('Run failed jobs again', 7), act('Run failed jobs again', 8)]
    expect(found({ otherActs }, 'failed jobs')).toEqual([
      'act:Run failed jobs again:7',
      'act:Run failed jobs again:8',
      'act:off:1',
    ])
  })
})

describe('a number that nothing here has', () => {
  it('is a pull request of the repository on screen, after the runs that have it', () => {
    const over = { known: known({ runs }), only: 'acme/web' }
    expect(found(over, '#69').slice(0, 3)).toEqual(['run:acme/web#2', 'run:acme/api#4', 'pr:acme/web#69'])
    expect(found(over, '712')).toEqual(['pr:acme/web#712'])
  })

  it('is one of the repository the other words name', () => {
    expect(found({}, 'api#12')[0]).toBe('pr:acme/api#12')
    expect(found({}, 'acme/api#12')[0]).toBe('pr:acme/api#12')
  })

  it('is one of the last repository only when nothing else has that number', () => {
    expect(found({ known: known({ runs }) }, '70')).not.toContain('pr:acme/web#70')
    expect(found({ known: known({ runs }) }, '712')).toEqual(['pr:acme/web#712'])
    expect(found({ lastRepo: '' }, '712')).toEqual([])
  })

  it('is the id of a run when it is long', () => {
    const [first] = searchOf(source({ only: 'acme/web' }))('50659250871')
    expect(first).toMatchObject({ label: 'Run id 50659250871', to: '/run/acme/web/50659250871/0' })
  })
})

describe('a pasted link of GitHub', () => {
  it('is one result that leads to the same place here, under its own name when it is known', () => {
    const search = searchOf(source({ known: known({ runs }) }))
    expect(search('https://github.com/acme/web/actions/runs/2/attempts/1')).toMatchObject([
      { label: 'Fix the flaky cache', to: '/run/acme/web/2/1' },
    ])
    expect(search('https://github.com/other/one/pull/7')).toMatchObject([
      { label: 'Pull request #7', detail: 'other/one', to: '/pr/other/one/7' },
    ])
  })

  it('is no result when it leads somewhere else', () => {
    expect(found({}, 'https://example.com/o/r/pull/1')).toEqual([])
  })
})

describe('a text that names nothing', () => {
  it('leads on to every run, to the logs and to Help, with a line that says why', () => {
    const items = searchOf(source({ repos: [] }))('zzqx')
    expect(items.map((i) => i.id)).toEqual(['further:runs', 'further:logs', 'further:help'])
    expect(items[0]).toMatchObject({ to: '/runs?q=zzqx', group: 'Nothing here has that name' })
    expect(items[1]?.to).toBe('/logs?q=zzqx')
  })

  it('has the same ways after its results, without the line', () => {
    const last = searchOf(source())('web').slice(-3)
    expect(last.map((i) => [i.id, i.group])).toEqual([
      ['further:runs', undefined],
      ['further:logs', undefined],
      ['further:help', undefined],
    ])
  })

  it('leads to Help first when it is a question', () => {
    const typed = ['how do I connect slack', 'slack address?', 'however']
    const first = typed.map((text) => searchOf(source({ repos: [] }))(text)[0]?.id)
    expect(first).toEqual(['further:help', 'further:help', 'further:runs'])
  })

  it('hands the text over to the search of Help', () => {
    searchOf(source({ repos: [] }))(' zzqx ')
      .at(-1)
      ?.onSelect?.()
    expect(readHelp()).toMatchObject({ open: true, view: 'results', find: 'zzqx' })
    closeHelp()
  })
})

describe('the search, before anything is typed', () => {
  it('starts with the places opened lately, without the one on screen', () => {
    const places = [{ to: '/runs' }, { to: '/run/acme/web/2/1' }, { to: '/failures' }]
    expect(groups({ places, known: known({ runs }) }).slice(0, 2)).toEqual([
      ['Recent', 'run:acme/web#2'],
      ['Recent', 'page:failures'],
    ])
  })

  it('names a place that has left the cache as it was called then, and hides one of a repository that is gone', () => {
    const places = [
      { to: '/run/acme/web/9/1', label: 'An old run', detail: 'ci #9' },
      { to: '/run/gone/web/9/1', label: 'Not for you' },
      { to: '/pr/acme/web/3' },
    ]
    expect(searchOf(source({ places }))('').filter((i) => i.group === 'Recent')).toMatchObject([
      { label: 'An old run', to: '/run/acme/web/9/1' },
    ])
  })

  it('goes on with what runs, what can be done here, the favourites and the pages, each thing once', () => {
    const going = run({ id: 8, title: 'Going', status: 'in_progress' })
    const list = groups({
      known: known({ runs: [...runs, going] }),
      favourites: ['acme/web'],
      screenActs: [act('Copy link', 1)],
      places: [{ to: '/r/acme/web' }],
    })
    expect(list.slice(0, 4)).toEqual([
      ['Recent', 'repo:acme/web'],
      ['Running now', 'run:acme/web#8'],
      ['On this page', 'act:Copy link:1'],
      ['Pages', 'page:overview'],
    ])
    expect(new Set(list.map(([, id]) => id)).size).toBe(list.length)
  })

  it('leaves out the actions that nobody can use now', () => {
    const off = entryOf({ id: 'act:off', label: 'Off', icon: 'stop', kind: 'Action', disabled: true })
    expect(groups({ screenActs: [off] }).map(([, id]) => id)).not.toContain('act:off')
  })
})

describe('the search over the repositories alone', () => {
  const over = { onlyRepos: true, repos: ['acme/a', 'acme/b', 'acme/c'], favourites: ['acme/c'] }

  it('lists them all, the favourites first', () => {
    expect(groups(over)).toEqual([
      ['Favourites', 'repo:acme/c'],
      ['Repositories', 'repo:acme/a'],
      ['Repositories', 'repo:acme/b'],
    ])
  })

  it('finds nothing else', () => {
    expect(ids(over, 'runs')).toEqual([])
    expect(ids(over, 'acme/b')).toEqual(['repo:acme/b'])
  })
})
