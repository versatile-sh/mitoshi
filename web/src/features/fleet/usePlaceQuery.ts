import { useCallback, useMemo } from 'react'
import { place, replacePlace } from '../../app/address'
import { usePlace } from '../../app/route'

const splitAt = (hash: string): [path: string, query: string] => {
  const at = hash.indexOf('?')
  return at === -1 ? [hash, ''] : [hash.slice(0, at), hash.slice(at + 1)]
}

/** A hash address with its query edited; an empty query leaves no question mark behind. */
export const editPlace = (hash: string, edit: (q: URLSearchParams) => void): string => {
  const [path, query] = splitAt(hash)
  const q = new URLSearchParams(query)
  edit(q)
  const rest = q.toString()
  return `${path || '/'}${rest ? `?${rest}` : ''}`
}

/** The filters a page keeps in its own address, and the way to change them in place: a link opens the page already filtered. */
export const usePlaceQuery = (): [URLSearchParams, (edit: (q: URLSearchParams) => void) => void] => {
  const hash = usePlace()
  const query = useMemo(() => new URLSearchParams(splitAt(hash)[1]), [hash])
  const change = useCallback((edit: (q: URLSearchParams) => void) => {
    replacePlace(editPlace(place(), edit))
  }, [])
  return [query, change]
}
