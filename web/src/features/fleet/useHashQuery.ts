import { useCallback, useMemo } from 'react'
import { replaceHash, useHash } from '../../app/route'

const splitAt = (hash: string): [path: string, query: string] => {
  const at = hash.indexOf('?')
  return at === -1 ? [hash, ''] : [hash.slice(0, at), hash.slice(at + 1)]
}

/** A hash address with its query edited; an empty query leaves no question mark behind. */
export const editHash = (hash: string, edit: (q: URLSearchParams) => void): string => {
  const [path, query] = splitAt(hash)
  const q = new URLSearchParams(query)
  edit(q)
  const rest = q.toString()
  return `${path || '#/'}${rest ? `?${rest}` : ''}`
}

/** The filters a page keeps in its own address, and the way to change them in place: a link opens the page already filtered. */
export const useHashQuery = (): [URLSearchParams, (edit: (q: URLSearchParams) => void) => void] => {
  const hash = useHash()
  const query = useMemo(() => new URLSearchParams(splitAt(hash)[1]), [hash])
  const change = useCallback((edit: (q: URLSearchParams) => void) => {
    replaceHash(editHash(location.hash, edit))
  }, [])
  return [query, change]
}
