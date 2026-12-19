import { useMemo } from 'react'
import { replaceSearch, useSearch } from './urlState'

const PARAM = 'compare'
const VALUE = 'prev'

export const readCompare = (search: string): boolean => new URLSearchParams(search).get(PARAM) === VALUE

export const writeCompare = (q: URLSearchParams, on: boolean): void => {
  if (on) q.set(PARAM, VALUE)
  else q.delete(PARAM)
}

export const setCompare = (on: boolean): void => replaceSearch((q) => writeCompare(q, on))

/** Whether the URL asks for the previous period next to the selected one. */
export const useCompare = (): boolean => {
  const search = useSearch()
  return useMemo(() => readCompare(search), [search])
}
