import { place } from '../app/address'
const queryOf = (hash: string): URLSearchParams => new URLSearchParams(hash.split('?')[1] ?? '')

export const panelParam = (): string | null => queryOf(place()).get('panel')

export const shareLink = (id: string): string => {
  const path = place().split('?')[0] ?? ''
  const q = queryOf(place())
  q.set('panel', id)
  return `${location.origin}${location.pathname}${location.search}${path}?${q.toString()}`
}
