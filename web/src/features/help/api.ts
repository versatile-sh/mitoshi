import { api } from '../../api/api'
import type { AppDispatch } from '../../app/store'
import { savesData, whenIdle } from '../../lib/idle'
import { GUIDES, loadGuide, type GuideEntry } from './guides'
import { guideEntries, type HelpEntry } from './helpIndex'
import { parseMarkdown, type Block } from './markdown'

const problem = (error: string) => ({ error: { status: 'CUSTOM_ERROR' as const, error } })

const entriesOf = async (guide: GuideEntry): Promise<HelpEntry[]> =>
  guideEntries(guide, parseMarkdown(await loadGuide(guide.slug)))

const helpApi = api.injectEndpoints({
  endpoints: (b) => ({
    guide: b.query<Block[], string>({
      queryFn: async (slug) => {
        try {
          return { data: parseMarkdown(await loadGuide(slug)) }
        } catch {
          return problem(`The guide ${slug} could not be loaded.`)
        }
      },
    }),
    library: b.query<HelpEntry[], void>({
      queryFn: async () => {
        try {
          return { data: (await Promise.all(GUIDES.map(entriesOf))).flat() }
        } catch {
          return problem('The guides could not be loaded.')
        }
      },
      keepUnusedDataFor: 600,
    }),
  }),
})

export const { useGuideQuery, useLibraryQuery } = helpApi

/** Reads every guide as soon as the browser has nothing else to do, so that the first letter of a search finds them. */
export const readLibraryAhead = (dispatch: AppDispatch): void => {
  if (savesData()) return
  whenIdle(() => void dispatch(helpApi.endpoints.library.initiate(undefined, { subscribe: false })))
}
