const queryOf = (hash: string): URLSearchParams => new URLSearchParams(hash.split('?')[1] ?? '')

export const panelParam = (): string | null => queryOf(location.hash).get('panel')

export const shareLink = (id: string): string => {
  const path = location.hash.split('?')[0] ?? ''
  const q = queryOf(location.hash)
  q.set('panel', id)
  return `${location.origin}${location.pathname}${location.search}${path}?${q.toString()}`
}
