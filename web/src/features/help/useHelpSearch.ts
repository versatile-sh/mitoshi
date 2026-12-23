import { useMemo } from 'react'
import { useLibraryQuery } from './api'
import { GLOSSARY } from './glossary'
import { findInHelp, pageEntries, readQuestion, wordEntries } from './helpIndex'
import type { PageHelp } from './pageHelp'

const words = wordEntries(GLOSSARY)

/** What Help has about a text. The guides load with its first letter; until they are there, the help of this page and the glossary answer. */
export const useHelpSearch = (find: string, page: PageHelp) => {
  const guides = useLibraryQuery(undefined, { skip: find.trim() === '' })
  const entries = useMemo(() => [...pageEntries(page), ...words, ...(guides.data ?? [])], [page, guides.data])
  const query = useMemo(() => readQuestion(find), [find])
  const found = useMemo(() => findInHelp(entries, query), [entries, query])
  return { query, found, guides }
}
