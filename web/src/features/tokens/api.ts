import { api } from '../../api/api'
import { readAccountList, readAccountOne, readIssued, readTokenList } from './read'
import type { AccountList, AccountWire, IssuedToken, ServiceAccount, TokenList, TokenWire } from './types'

const tokensApi = api.injectEndpoints({
  endpoints: (b) => ({
    tokens: b.query<TokenList | null, void>({
      query: () => ({ path: 'tokens' }),
      transformResponse: (body: unknown) => readTokenList(body),
      providesTags: ['Tokens'],
    }),
    createToken: b.mutation<IssuedToken | null, TokenWire>({
      query: (body) => ({ path: 'tokens', method: 'POST', body }),
      transformResponse: (body: unknown) => readIssued(body),
      invalidatesTags: ['Tokens'],
    }),
    revokeToken: b.mutation<unknown, string>({
      query: (id) => ({ path: `tokens/${encodeURIComponent(id)}`, method: 'DELETE' }),
      invalidatesTags: ['Tokens'],
    }),
    adminTokens: b.query<TokenList | null, void>({
      query: () => ({ path: 'admin/tokens' }),
      transformResponse: (body: unknown) => readTokenList(body),
      providesTags: ['Tokens'],
    }),
    adminRevokeToken: b.mutation<unknown, string>({
      query: (id) => ({ path: `admin/tokens/${encodeURIComponent(id)}`, method: 'DELETE' }),
      invalidatesTags: ['Tokens'],
    }),
    serviceAccounts: b.query<AccountList | null, void>({
      query: () => ({ path: 'admin/service-accounts' }),
      transformResponse: (body: unknown) => readAccountList(body),
      providesTags: ['Accounts'],
    }),
    putServiceAccount: b.mutation<ServiceAccount | null, { name: string; body: AccountWire }>({
      query: ({ name, body }) => ({
        path: `admin/service-accounts/${encodeURIComponent(name)}`,
        method: 'PUT',
        body,
      }),
      transformResponse: (body: unknown) => readAccountOne(body),
      invalidatesTags: ['Accounts'],
    }),
    deleteServiceAccount: b.mutation<unknown, string>({
      query: (name) => ({ path: `admin/service-accounts/${encodeURIComponent(name)}`, method: 'DELETE' }),
      invalidatesTags: ['Accounts', 'Tokens'],
    }),
    createAccountToken: b.mutation<IssuedToken | null, { account: string; body: TokenWire }>({
      query: ({ account, body }) => ({
        path: `admin/service-accounts/${encodeURIComponent(account)}/tokens`,
        method: 'POST',
        body,
      }),
      transformResponse: (body: unknown) => readIssued(body),
      invalidatesTags: ['Tokens'],
    }),
  }),
})

export const {
  useTokensQuery,
  useCreateTokenMutation,
  useRevokeTokenMutation,
  useAdminTokensQuery,
  useAdminRevokeTokenMutation,
  useServiceAccountsQuery,
  usePutServiceAccountMutation,
  useDeleteServiceAccountMutation,
  useCreateAccountTokenMutation,
} = tokensApi
