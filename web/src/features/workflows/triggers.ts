export const TRIGGER_EVENTS = ['push', 'pull_request', 'schedule', 'workflow_dispatch'] as const
export type TriggerEvent = (typeof TRIGGER_EVENTS)[number]

/** What starts a workflow, read from the `on:` block of its file; `others` are the events that are not one of the four shown. */
export type Triggers = { events: TriggerEvent[]; others: string[]; crons: string[] }

export const NO_TRIGGERS: Triggers = { events: [], others: [], crons: [] }

const indentOf = (line: string): number => line.length - line.trimStart().length

const meaningful = (line: string): boolean => {
  const t = line.trim()
  return t !== '' && !t.startsWith('#')
}

const unquote = (v: string): string => {
  const t = v.trim()
  const quote = t[0]
  if (quote === '"' || quote === "'") {
    const end = t.indexOf(quote, 1)
    return end > 0 ? t.slice(1, end) : t.slice(1)
  }
  return t.replace(/\s+#.*$/, '').trim()
}

const flowItems = (v: string): string[] =>
  v
    .replace(/^\[|\]$/g, '')
    .split(',')
    .map(unquote)
    .filter(Boolean)

const isTrigger = (v: string): v is TriggerEvent => TRIGGER_EVENTS.some((e) => e === v)

const collect = (names: string[], crons: string[]): Triggers => {
  const events = TRIGGER_EVENTS.filter((e) => names.includes(e))
  const others = names.filter((n) => !isTrigger(n))
  return { events, others: [...new Set(others)], crons }
}

const onKey = /^["']?on["']?\s*:(.*)$/

/** The events and the cron schedules a workflow file declares, in any of the three YAML shapes of `on:`. */
export const parseTriggers = (text: string): Triggers => {
  const lines = text.split('\n')
  const at = lines.findIndex((l) => indentOf(l) === 0 && onKey.test(l))
  const head = lines[at]
  if (head === undefined) return NO_TRIGGERS
  const inline = unquote((onKey.exec(head)?.[1] ?? '').trim())
  if (inline.startsWith('[')) return collect(flowItems(inline), [])
  if (inline !== '') return collect([inline], [])
  const names: string[] = []
  const crons: string[] = []
  let base = -1
  let inSchedule = false
  for (const line of lines.slice(at + 1)) {
    if (!meaningful(line)) continue
    const indent = indentOf(line)
    if (indent === 0) break
    const t = line.trim()
    if (t.startsWith('- ') && !inSchedule && base < 0) {
      names.push(unquote(t.slice(2)))
      continue
    }
    if (base < 0) base = indent
    if (indent === base) {
      inSchedule = false
      const key = unquote(t.split(':')[0] ?? '')
      if (key) names.push(key)
      inSchedule = key === 'schedule'
      continue
    }
    if (inSchedule) {
      const cron = /(?:^-\s*)?cron\s*:\s*(.+)$/.exec(t)
      if (cron?.[1]) crons.push(unquote(cron[1]))
    }
  }
  return collect(names, crons)
}

/** A job of a workflow file: its key, its display name when set and the 1-based line of its key. */
export type JobSpot = { id: string; name: string | null; line: number }

/** Where each job of the `jobs:` block starts in the file. */
export const jobSpots = (text: string): JobSpot[] => {
  const lines = text.split('\n')
  const at = lines.findIndex((l) => indentOf(l) === 0 && /^jobs\s*:/.test(l))
  if (at < 0) return []
  const spots: JobSpot[] = []
  let base = -1
  let child = -1
  for (let i = at + 1; i < lines.length; i++) {
    const line = lines[i] ?? ''
    if (!meaningful(line)) continue
    const indent = indentOf(line)
    if (indent === 0) break
    if (base < 0) base = indent
    if (indent === base) {
      const id = unquote(line.trim().split(':')[0] ?? '')
      if (id) spots.push({ id, name: null, line: i + 1 })
      child = -1
      continue
    }
    if (child < 0) child = indent
    const last = spots[spots.length - 1]
    const name = /^name\s*:\s*(.+)$/.exec(line.trim())
    if (last && last.name === null && indent === child && name?.[1]) last.name = unquote(name[1])
  }
  return spots
}

const escape = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

const namePattern = (name: string): RegExp =>
  new RegExp(
    `^${name
      .split(/\$\{\{.*?\}\}/)
      .map(escape)
      .join('.+')}$`,
  )

/** True when a job name reported by the analysis (`target`) is this job, including matrix names such as `test (shard 2)`. */
export const targetsJob = (target: string, job: JobSpot): boolean => {
  if (target === job.id || target.startsWith(`${job.id} (`)) return true
  if (job.name === null) return false
  return target === job.name || (job.name.includes('${{') && namePattern(job.name).test(target))
}
