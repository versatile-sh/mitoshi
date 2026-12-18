export type RunTab = 'summary' | 'pipeline' | 'jobs' | 'insights' | 'failures' | 'shards'

export const RUN_TABS: RunTab[] = ['summary', 'pipeline', 'jobs', 'insights', 'failures', 'shards']

type Focus = { job?: number | undefined; step?: number | undefined; line?: number | undefined }

const queryOf = (hash: string): URLSearchParams => new URLSearchParams(hash.split('?')[1] ?? '')

export const tabParam = (hash: string): RunTab | null => {
  const v = queryOf(hash).get('tab')
  return RUN_TABS.find((t) => t === v) ?? null
}

export const resolveTab = (hash: string, focus: Focus, hasShards: boolean): RunTab => {
  const explicit = tabParam(hash)
  if (explicit) return explicit === 'shards' && !hasShards ? 'summary' : explicit
  if (focus.job && (focus.step || focus.line)) return 'failures'
  return focus.job ? 'jobs' : 'summary'
}

export const tabHash = (r: { repo: string; id: number; attempt: number }, tab: RunTab): string => {
  const base = `#/run/${r.repo}/${r.id}/${r.attempt}`
  return tab === 'summary' ? base : `${base}?tab=${tab}`
}
