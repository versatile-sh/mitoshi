import { categoryLabel, inCategory } from './derive'
import {
  categories,
  type AlertDetector,
  type AlertExternal,
  type AlertingView,
  type AlertRule,
} from './types'

type Common = { id: string; title: string; enabled: boolean }

/** One thing that raises findings, whoever brought it. */
export type Entry = Common &
  (
    | { kind: 'rule'; rule: AlertRule }
    | { kind: 'program'; program: AlertExternal }
    | { kind: 'detector'; detector: AlertDetector }
  )

export type EntryGroup = { title: string; entries: Entry[] }

const ofRule = (rule: AlertRule): Entry => ({
  kind: 'rule',
  id: rule.id,
  title: rule.title,
  enabled: rule.enabled,
  rule,
})

const ofProgram = (program: AlertExternal): Entry => ({
  kind: 'program',
  id: program.id,
  title: program.program,
  enabled: program.enabled,
  program,
})

const ofDetector = (detector: AlertDetector): Entry => ({
  kind: 'detector',
  id: detector.id,
  title: detector.title,
  enabled: detector.enabled,
  detector,
})

export const YOURS = 'Your rules'

/** Everything that raises findings: the rules of this server first, then what extensions and programs add, then the built-in detectors by category. */
export const entryGroups = (view: AlertingView): EntryGroup[] => [
  { title: YOURS, entries: view.rules.filter((r) => !r.extension).map(ofRule) },
  ...[
    {
      title: 'From extensions and programs',
      entries: [...view.rules.filter((r) => r.extension).map(ofRule), ...view.external.map(ofProgram)],
    },
    ...categories.map((c) => ({
      title: categoryLabel[c],
      entries: inCategory(view.detectors, c).map(ofDetector),
    })),
  ].filter((g) => g.entries.length > 0),
]

const wordsOf = (e: Entry): string[] => {
  if (e.kind === 'detector') return [e.detector.summary, ...e.detector.thresholds.map((t) => t.label)]
  if (e.kind === 'program') return [e.program.extension ?? '']
  return [e.rule.action, e.rule.extension ?? '', ...e.rule.when]
}

/** The groups with only what holds every word of a search, by name, id, heading or description. */
export const findEntries = (groups: readonly EntryGroup[], query: string): EntryGroup[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (words.length === 0) return [...groups]
  return groups
    .map((g) => ({
      ...g,
      entries: g.entries.filter((e) => {
        const text = [e.title, e.id, g.title, ...wordsOf(e)].join(' ').toLowerCase()
        return words.every((w) => text.includes(w))
      }),
    }))
    .filter((g) => g.entries.length > 0)
}
