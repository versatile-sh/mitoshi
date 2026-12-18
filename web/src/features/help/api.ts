import { api } from '../../api/api'
import { loadGuide } from './guides'
import { parseMarkdown, type Block } from './markdown'

const helpApi = api.injectEndpoints({
  endpoints: (b) => ({
    guide: b.query<Block[], string>({
      queryFn: async (slug) => {
        try {
          return { data: parseMarkdown(await loadGuide(slug)) }
        } catch {
          return { error: { status: 'CUSTOM_ERROR', error: `The guide ${slug} could not be loaded.` } }
        }
      },
    }),
  }),
})

export const { useGuideQuery } = helpApi
