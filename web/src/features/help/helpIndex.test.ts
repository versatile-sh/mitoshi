import { beforeAll, describe, expect, it } from 'vite-plus/test'
import { GLOSSARY } from './glossary'
import { GUIDES, loadGuide } from './guides'
import {
  findInHelp,
  guideEntries,
  pageEntries,
  pieceOf,
  readQuestion,
  wordEntries,
  type HelpEntry,
} from './helpIndex'
import { parseMarkdown, placesOf } from './markdown'
import { PAGE_HELP } from './pageHelp'

const guide = { slug: '21-alerting', title: 'Alerting' }

const text = `# Alerting

What makes Mitoshi speak up.

## Sinks

The places that hear of a run.

| Kind | What it needs |
|---|---|
| **Slack** | An address |
| Teams | A webhook |

### Connect Slack

Add a webhook to the channel. Then paste its address.

## Tabs

| Tab | What |
|---|---|
| Rules | What raises a finding |
| Lately | What was sent |
`

const entries = guideEntries(guide, parseMarkdown(text))

const settings = guideEntries(
  { slug: '23-settings', title: 'Settings' },
  parseMarkdown(`# Settings

| Tab | What |
|---|---|
| No such repository | The address of the repository, its additional address and the address of its organization |
| GitHub knows no such run or repository, or this token may not see it | The name is mistyped: add it again |
| General, Repositories | Which ones are followed; add one by its name |
`),
)

const labelsFor = (all: readonly HelpEntry[], typed: string): string[] =>
  findInHelp(all, readQuestion(typed)).entries.map((entry) => entry.label)

const marked = (piece: string, ranges: readonly (readonly [number, number])[]): string[] =>
  ranges.map(([start, end]) => piece.slice(start, end))

describe('guideEntries', () => {
  it('has the guide itself, each chapter and each row of a table', () => {
    expect(entries.map(({ label, where, to }) => [label, where, to.anchor])).toEqual([
      ['Alerting', 'Guide', undefined],
      ['Sinks', 'Alerting', 'sinks'],
      ['Slack', 'Alerting', 'sinks/slack'],
      ['Teams', 'Alerting', 'sinks/teams'],
      ['Connect Slack', 'Alerting', 'connect-slack'],
      ['Tabs', 'Alerting', 'tabs'],
      ['Rules', 'Alerting', 'tabs/rules'],
      ['Lately', 'Alerting', 'tabs/lately'],
    ])
  })

  it('names the rows of a chapter that has nothing but a table', () => {
    expect(entries.find((entry) => entry.label === 'Tabs')?.text).toBe('Rules, Lately')
  })
})

describe('readQuestion', () => {
  it('keeps the words a question is about', () => {
    expect(readQuestion('How do I connect Slack?').words).toEqual(['connect', 'slack'])
  })

  it('keeps small words when there are no others', () => {
    expect(readQuestion('how to').words).toEqual(['how', 'to'])
  })

  it('finds one of a thing by the name of many, and many by the name of one', () => {
    expect(readQuestion('shards repositories policy caches pass flaky').words).toEqual([
      'shard',
      'repositor',
      'polic',
      'cach',
      'pass',
      'flaky',
    ])
  })
})

describe('findInHelp', () => {
  it('puts the name that begins with the word first, and a name before a text', () => {
    expect(labelsFor(entries, 'slack')).toEqual(['Slack', 'Connect Slack'])
    expect(labelsFor(entries, 'rule')).toEqual(['Rules', 'Tabs'])
  })

  it('puts a chapter before a row whose text fits as well', () => {
    expect(labelsFor(entries, 'webhook')).toEqual(['Connect Slack', 'Teams'])
  })

  it('adds the places with some of the words when few have them all', () => {
    const { entries: found, whole } = findInHelp(entries, readQuestion('slack address teams'))
    expect(whole).toBe(0)
    expect(found.map((entry) => entry.label).toSorted()).toEqual(['Connect Slack', 'Slack', 'Teams'])
  })

  it('does not list the rows of a chapter for a word that only the chapter has, but knows what they stand in', () => {
    expect(labelsFor(entries, 'sinks')).toEqual(['Sinks'])
    expect(labelsFor(entries, 'sinks teams')[0]).toBe('Teams')
  })

  it('does not take the inside of a word of a text for the word', () => {
    expect(labelsFor(entries, 'dress')).toEqual([])
  })

  it('puts the name of a setting before the text of an error that has the same words', () => {
    expect(labelsFor(settings, 'add a repository').slice(0, 3)).toEqual([
      'General, Repositories',
      'GitHub knows no such run or repository, or this token may not see it',
      'No such repository',
    ])
  })

  it('puts a word before a longer one that begins with it', () => {
    expect(labelsFor(settings, 'add')).toEqual([
      'General, Repositories',
      'GitHub knows no such run or repository, or this token may not see it',
      'No such repository',
    ])
  })

  it('looks for the letters of a word that is nowhere', () => {
    expect(labelsFor(entries, 'cnnct')).toEqual(['Connect Slack'])
  })

  it('finds nothing without a word', () => {
    expect(findInHelp(entries, readQuestion('  '))).toEqual({ entries: [], whole: 0 })
  })
})

describe('pieceOf', () => {
  const connect = entries.filter((entry) => entry.label === 'Connect Slack')

  it('begins with the sentence of the first hit and marks what was typed', () => {
    const [shown] = connect.map((entry) => pieceOf(readQuestion('paste addresses'), entry))
    expect(shown?.piece).toBe('Then paste its address.')
    expect(marked(shown?.piece ?? '', shown?.marks.detail ?? [])).toEqual(['paste', 'address'])
  })

  it('shows more of a long sentence when the hit is its last word', () => {
    const last = guideEntries(
      guide,
      parseMarkdown(
        '# Alerting\n\n## Webhook\n\nA message that a program sends to an address when something happens, such as the one that goes to the address you made in Slack.',
      ),
    ).find((entry) => entry.label === 'Webhook')
    expect(last && pieceOf(readQuestion('slack'), last).piece).toMatch(/^….{70,}Slack\.$/)
  })

  it('begins with the text when only the name has the word', () => {
    const [shown] = connect.map((entry) => pieceOf(readQuestion('slack'), entry))
    expect(shown?.piece).toMatch(/^Add a webhook/)
    expect(marked('Connect Slack', shown?.marks.label ?? [])).toEqual(['Slack'])
  })
})

describe('the search over all of Help', () => {
  const places = new Map<string, Set<string>>()
  let all: HelpEntry[] = []

  beforeAll(async () => {
    const guides = await Promise.all(
      GUIDES.map(async (entry) => {
        const blocks = parseMarkdown(await loadGuide(entry.slug))
        places.set(entry.slug, new Set(placesOf(blocks)))
        return guideEntries(entry, blocks)
      }),
    )
    all = [...pageEntries(PAGE_HELP.overview), ...wordEntries(GLOSSARY), ...guides.flat()]
  })

  it('has one entry for each place, and each place exists', () => {
    expect(new Set(all.map((entry) => entry.id)).size).toBe(all.length)
    const lost = all.filter(
      ({ to }) => to.view === 'guide' && to.anchor && !places.get(to.guide ?? '')?.has(to.anchor),
    )
    expect(lost.map((entry) => entry.id)).toEqual([])
  })

  it.each([
    ['how do I connect Slack?', 'Connect Slack'],
    ['keyboard shortcuts', 'Keyboard shortcuts'],
    ['dark mode', 'General, Display'],
    ['add a repository', 'General, Repositories'],
    ['p95', 'Slowest 5%'],
    ['shards', 'Shard'],
    ['critical path', 'Longest path'],
    ['flaky', 'Flaky'],
    ['sink', 'Destination'],
    ['webhook', 'Webhook'],
    ['rights of the app', 'The rights of the App'],
  ])('answers “%s” with %s first', (typed, label) => {
    expect(labelsFor(all, typed)[0]).toBe(label)
  })
})
