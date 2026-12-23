type Params = Readonly<Record<string, unknown>>

const text = (v: unknown): string => (typeof v === 'string' ? v : '')

/** The sample file of a list of Performance or of Tests that depends on what was asked, or null for every other path. */
export const performanceFile = (path: string, params: Params = {}): string | null => {
  const name = encodeURIComponent(text(params.repo).split('/').pop() ?? '')
  const workflow = encodeURIComponent(text(params.workflow))
  const ref = encodeURIComponent(text(params.ref))
  if (path === 'trends/fleet' && workflow) return `/demo/${path}/${name || 'all'}-${workflow}.json`
  if ((path === 'cost/window' || path === 'cost/month') && (name || workflow || ref))
    return `/demo/${path}/${name || 'all'}-${workflow || 'all'}-${ref || 'all'}.json`
  if (!name) return null
  switch (path) {
    case 'stats':
    case 'queue':
    case 'queue/plan':
    case 'tuning/storage':
    case 'trends/fleet':
    case 'flaky':
    case 'tests/profile':
    case 'interface':
      return `/demo/${path}/${name}.json`
    case 'tuning/whatif':
      return `/demo/${path}/${name}-${workflow}.json`
    case 'delivery': {
      const [kind, ...rest] = text(params.deploy).split(':')
      return rest.length > 0
        ? `/demo/delivery/${name}/${encodeURIComponent(kind ?? '')}-${encodeURIComponent(rest.join(':'))}.json`
        : `/demo/delivery/${name}.json`
    }
    default:
      return null
  }
}
