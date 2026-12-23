import { useCallback, useMemo } from 'react'
import { editPlace, place, queryOf, replacePlace } from '../../app/address'
import { usePlace } from '../../app/route'

/** The filters a page keeps in its own address, and the way to change them in place: a link opens the page already filtered. */
export const usePlaceQuery = (): [URLSearchParams, (edit: (q: URLSearchParams) => void) => void] => {
  const at = usePlace()
  const query = useMemo(() => queryOf(at), [at])
  const change = useCallback((edit: (q: URLSearchParams) => void) => {
    replacePlace(editPlace(place(), edit))
  }, [])
  return [query, change]
}
