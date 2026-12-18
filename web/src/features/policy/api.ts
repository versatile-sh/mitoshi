import { api } from '../../api/api'
import { readCheck, readPolicyView, type CheckResult, type PolicyView } from './governance'

const policyApi = api.injectEndpoints({
  endpoints: (b) => ({
    policyView: b.query<PolicyView | null, void>({
      query: () => ({ path: 'admin/policy/rules' }),
      transformResponse: (body: unknown) => readPolicyView(body),
    }),
    policyCheck: b.mutation<CheckResult | null, Record<string, unknown>>({
      query: (body) => ({ path: 'admin/policy/check', method: 'POST', body }),
      transformResponse: (body: unknown) => readCheck(body),
    }),
  }),
})

export const { usePolicyViewQuery, usePolicyCheckMutation } = policyApi
