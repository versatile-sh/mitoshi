import { useState } from 'react'
import { href, type ResultsRoute } from '../../app/route'

export type { ResultsRoute }

/** A row of a list of the results: its repository and its id there. */
export type Listed = { repo: string; id: string }

/** The name of a row in the address, which says its repository too. */
export const listedKey = ({ repo, id }: Listed): string => `${repo}/${id}`

/** The same list with one row open beside it, or none. */
export const openHref = (route: ResultsRoute, row: Listed | null): string =>
  href({ ...route, open: row === null ? '' : listedKey(row) })

/** The row the address names, unless it is of another repository than the only one of the list. */
export const openedIn = ({ only, open = '' }: ResultsRoute): Listed | null => {
  const [owner, name, ...rest] = open.split('/')
  const repo = `${owner}/${name}`
  const id = rest.join('/')
  return owner && name && id && (only ?? repo) === repo ? { repo, id } : null
}

/** What is open beside a list: the row the address names, which is then `asked`, else the first one, which stays open while the rows change places. */
export const useOpened = (
  route: ResultsRoute,
  rows: readonly Listed[],
): { row: Listed | null; asked: boolean } => {
  const named = openedIn(route)
  const [kept, keep] = useState('')
  const keyOf = (row: Listed): string => `${route.tab ?? ''} ${listedKey(row)}`
  const row = named ?? rows.find((r) => keyOf(r) === kept) ?? rows[0] ?? null
  const key = row === null ? '' : keyOf(row)
  if (key !== '' && key !== kept) keep(key)
  return { row, asked: named !== null }
}
