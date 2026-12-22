import { asRecord, num, type Json } from '../../model/read'
import { dollarsOf, microsOf } from '../settings/costModel'

/** The price table as the server holds it, kept whole so that saving a budget changes nothing else in it. */
export type BudgetDoc = {
  version: number
  prices: Json
  monthly: number
  repositories: Record<string, number>
}

/** Reads the budget out of the document of `GET /api/settings/cost`. */
export const readBudgetDoc = (body: unknown): BudgetDoc => {
  const doc = asRecord(body)
  const prices = asRecord(doc.prices)
  const budget = asRecord(prices.budget)
  return {
    version: num(doc.version),
    prices,
    monthly: num(budget.monthly_micros),
    repositories: Object.fromEntries(
      Object.entries(asRecord(budget.repositories)).map(([repo, v]) => [repo, num(v)]),
    ),
  }
}

export type BudgetDraft = { monthly: string; repositories: { repo: string; amount: string }[] }

const amount = (micros: number): string => (micros > 0 ? dollarsOf(micros) : '')

export const draftOfBudget = (d: BudgetDoc): BudgetDraft => ({
  monthly: amount(d.monthly),
  repositories: Object.entries(d.repositories)
    .filter(([, micros]) => micros > 0)
    .toSorted(([a], [b]) => a.localeCompare(b))
    .map(([repo, micros]) => ({ repo, amount: amount(micros) })),
})

export type BudgetPut = { version: number; prices: Json }

export const AMOUNT_ERROR =
  'Dollars per month, up to 6 digits before the point. Leave it empty for no budget.'

const read = (text: string): number | null => (text.trim() === '' ? 0 : microsOf(text))

/** The update body of a draft, or the fields whose amount is not one; an empty amount is no budget. */
export const putOfBudget = (
  d: BudgetDoc,
  draft: BudgetDraft,
): { put: BudgetPut } | { put: null; errors: string[] } => {
  const monthly = read(draft.monthly)
  const repositories = draft.repositories.map((r) => ({ repo: r.repo, micros: read(r.amount) }))
  const errors = [
    ...(monthly === null ? [''] : []),
    ...repositories.filter((r) => r.micros === null).map((r) => r.repo),
  ]
  if (errors.length > 0) return { put: null, errors }
  const budget = {
    monthly_micros: monthly ?? 0,
    repositories: Object.fromEntries(
      repositories.filter((r) => (r.micros ?? 0) > 0).map((r) => [r.repo, r.micros ?? 0]),
    ),
  }
  return { put: { version: d.version, prices: { ...d.prices, budget } } }
}
