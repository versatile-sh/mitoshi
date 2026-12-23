import { describe, expect, it } from 'vite-plus/test'
import { fold, marksOf, prepare, readQuery, scoreOf, type Findable, type Range } from './match'

const score = (typed: string, found: Findable, loose = false): number | null =>
  scoreOf(readQuery(typed), prepare(found), loose)

const best = (typed: string, all: readonly Findable[]): string[] =>
  all
    .flatMap((f) => {
      const at = score(typed, f)
      return at === null ? [] : [{ label: f.label, at }]
    })
    .toSorted((a, b) => a.at - b.at)
    .map((f) => f.label)

const pieces = (text: string, ranges: readonly Range[]): string[] =>
  ranges.map(([start, end]) => text.slice(start, end))

const marked = (typed: string, found: Findable) => {
  const { label, detail, kind } = marksOf(readQuery(typed), found)
  return {
    label: pieces(found.label, label),
    detail: pieces(found.detail ?? '', detail),
    kind: pieces(found.kind ?? '', kind),
  }
}

const run: Findable = {
  label: 'Share the type check',
  detail: 'ci #861 · mitoshi · feat/checks',
  own: 7,
  kind: 'Run',
}

describe('fold', () => {
  it('drops case and accents and keeps every letter in its place', () => {
    expect(fold('Configuração')).toBe('configuracao')
    expect(fold('İ · Ação')).toHaveLength('İ · Ação'.length)
  })
})

describe('scoreOf', () => {
  it('puts the very name first, then its start, a word of it, the inside of a word and the words beside it', () => {
    const order = best('run', [
      { label: 'Kind', kind: 'Run' },
      { label: 'Beside', detail: 'a run beside it' },
      { label: 'Prune caches' },
      { label: 'Local runs' },
      { label: 'Runs' },
      { label: 'run' },
    ])
    expect(order).toEqual(['run', 'Runs', 'Local runs', 'Prune caches', 'Beside', 'Kind'])
  })

  it('looks at a text that is not shown last', () => {
    const all = [
      { label: 'Home', about: 'the cost of runs' },
      { label: 'CI', detail: 'at no cost' },
    ]
    expect(best('cost', all)).toEqual(['CI', 'Home'])
  })

  it('needs every word, in any order', () => {
    expect(score('mitoshi share', run)).not.toBeNull()
    expect(score('mitoshi shard', run)).toBeNull()
  })

  it('prefers the words as they were typed', () => {
    const all = [{ label: 'Requests to pull' }, { label: 'Open pull requests' }]
    expect(best('pull requests', all)).toEqual(['Open pull requests', 'Requests to pull'])
  })

  it('takes everything when nothing is typed', () => {
    expect(score('  ', run)).toBe(0)
  })

  it('narrows a list by the kind of thing typed before a name', () => {
    expect(score('run share', run)).not.toBeNull()
    expect(score('job share', run)).toBeNull()
  })

  describe('with a number', () => {
    it('finds it with and without its sign, the whole number before a longer one', () => {
      const all = [
        { label: 'long', detail: 'ci #8610', own: 8 },
        { label: 'exact', detail: 'ci #861', own: 7 },
      ]
      for (const typed of ['861', '#861', 'ci #861', 'ci 861'])
        expect(best(typed, all), typed).toEqual(['exact', 'long'])
    })
  })

  describe('with another name', () => {
    it('counts the first words beside the name as the name', () => {
      expect(score('ci #861', run)).toBe(0)
      expect(score('ci', run)).toBe(score('share', run))
      expect(score('mitoshi', run)).toBeGreaterThan(score('check', run) ?? Infinity)
    })

    it('finds a repository by its owner and name', () => {
      const repo: Findable = { label: 'mitoshi', names: ['versatile-sh/mitoshi'] }
      expect(score('versatile-sh/mitoshi', repo)).toBe(0)
      expect(score('versatile-sh/mit', repo)).not.toBeNull()
      expect(score('other/mit', repo)).toBeNull()
    })

    it('finds a pull request by its repository and number', () => {
      const pr: Findable = { label: 'Faster cold start', detail: '#12 · mitoshi', own: 3 }
      expect(score('mitoshi#12', pr)).not.toBeNull()
      expect(score('mitoshi#13', pr)).toBeNull()
    })
  })

  describe('with letters in their order', () => {
    it('finds the start of each word, after every other match', () => {
      const all = [{ label: 'GitHub App and webhook' }, { label: 'A gaw in a word' }]
      expect(best('gaw', all)).toEqual(['A gaw in a word', 'GitHub App and webhook'])
      expect(score('gaw', { label: 'Grow a lawn' })).toBeNull()
    })

    it('tries another start of a word when the first one leads nowhere', () => {
      expect(score('mcap', { label: 'mobile cache app' })).not.toBeNull()
    })

    it('leaves out small words only, so that a sentence does not spell anything by accident', () => {
      const title = 'ci(bench): repeat the public suite on a second machine and time the browser'
      expect(score('cost', { label: title })).toBeNull()
      expect(score('dark', { label: 'A date field that reads the keyboard' })).toBeNull()
      expect(score('cost', { label: 'ci on a second time' })).not.toBeNull()
    })

    it('takes letters inside words only when asked to', () => {
      expect(score('chekout', { label: 'checkout' })).toBeNull()
      expect(score('chekout', { label: 'checkout' }, true)).not.toBeNull()
      expect(score('hekout', { label: 'checkout' }, true)).toBeNull()
    })

    it('answers at once for a name made to be slow', () => {
      const from = performance.now()
      expect(score('aaaaaaaaaaaaaaaaaaaaaaaab', { label: 'a '.repeat(40) })).toBeNull()
      expect(performance.now() - from).toBeLessThan(200)
    })
  })
})

describe('marksOf', () => {
  it('marks each word once, where it fits best', () => {
    expect(marked('ch', run)).toEqual({ label: ['ch'], detail: [], kind: [] })
    expect(marked('mito type', run)).toEqual({ label: ['type'], detail: ['mito'], kind: [] })
    expect(marked('#861', run)).toEqual({ label: [], detail: ['#861'], kind: [] })
    expect(marked('run share', run)).toEqual({ label: ['Share'], detail: [], kind: ['Run'] })
  })

  it('keeps the place of a match while more of the word is typed', () => {
    const typed = ['c', 'ch', 'che', 'chec', 'check'].map(
      (text) => marksOf(readQuery(text), { label: 'A check' }).label,
    )
    expect(typed).toEqual([[[2, 3]], [[2, 4]], [[2, 5]], [[2, 6]], [[2, 7]]])
  })

  it('joins pieces that touch', () => {
    expect(marked('type typ', { label: 'type' }).label).toEqual(['type'])
  })

  it('marks the letters it was found by', () => {
    expect(marked('gaw', { label: 'GitHub App and webhook' }).label).toEqual(['G', 'A', 'w'])
    expect(marked('chekout', { label: 'checkout' }).label).toEqual(['che', 'kout'])
  })

  it('marks an accented letter that was typed without its accent', () => {
    expect(marked('acao', { label: 'Nova ação' }).label).toEqual(['ação'])
  })
})
