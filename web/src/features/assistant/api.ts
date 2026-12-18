import { api } from '../../api/api'
import type { Chat } from './chat'
import { readConversation, readConversationList, type ConversationSummary } from './history'

export type RefArg = { path: string; query: Record<string, string> }

const REF_PATH = /^\/api\/[a-z]+(?:\/[a-z]+)?$/

/** A result address the server sent is fetched only when it is a plain `/api/...` path with no traversal. */
export const refTarget = (path: string): string | null =>
  REF_PATH.test(path) ? path.slice('/api/'.length) : null

const assistantApi = api.injectEndpoints({
  endpoints: (b) => ({
    conversations: b.query<ConversationSummary[], void>({
      query: () => ({ path: 'assistant/conversations' }),
      transformResponse: readConversationList,
      providesTags: ['Chats'],
    }),
    conversation: b.query<Chat | null, string>({
      query: (id) => ({ path: `assistant/conversations/${encodeURIComponent(id)}` }),
      transformResponse: readConversation,
    }),
    deleteConversation: b.mutation<null, string>({
      query: (id) => ({ path: `assistant/conversations/${encodeURIComponent(id)}`, method: 'DELETE' }),
      invalidatesTags: ['Chats'],
    }),
    assistantRef: b.query<unknown, RefArg>({
      queryFn: async (arg, _api, _extra, base) => {
        const path = refTarget(arg.path)
        if (path === null)
          return {
            error: {
              status: 400,
              data: { title: 'This result address is not one the portal fetches', code: 'bad_request' },
            },
          }
        const res = await base({ path, params: arg.query })
        return res.error ? { error: res.error } : { data: res.data }
      },
    }),
  }),
})

export const {
  useConversationsQuery,
  useLazyConversationQuery,
  useDeleteConversationMutation,
  useAssistantRefQuery,
} = assistantApi
