import { useState } from 'react'
import { withAsking } from '../../api/quiet'
import { useConfig } from '../../app/config'
import { Button, Dialog, DialogActions, ErrorState, Note, Picker, Skeleton, TextField } from '../../ui'
import { AMOUNT_ERROR, draftOfBudget, putOfBudget, type BudgetDoc, type BudgetDraft } from './budget'
import { useBudgetQuery, useSaveBudgetMutation } from './budgetApi'

const Form = ({ doc, onClose }: { doc: BudgetDoc; onClose: () => void }) => {
  const { mode, repos } = useConfig()
  const demo = mode === 'demo'
  const [draft, setDraft] = useState<BudgetDraft>(() => draftOfBudget(doc))
  const [wrong, setWrong] = useState<string[]>([])
  const [save, { isLoading, isError, error }] = useSaveBudgetMutation()
  const taken = new Set(draft.repositories.map((r) => r.repo))
  const free = repos.filter((r) => !taken.has(r))
  const setAmount = (repo: string, amount: string): void =>
    setDraft({
      ...draft,
      repositories: draft.repositories.map((r) => (r.repo === repo ? { repo, amount } : r)),
    })
  const submit = async (): Promise<void> => {
    const built = putOfBudget(doc, draft)
    setWrong(built.put === null ? built.errors : [])
    if (built.put === null) return
    const res = await save(built.put)
    if (!('error' in res)) onClose()
  }
  return (
    <form
      className="budget-form"
      onSubmit={(e) => {
        e.preventDefault()
        void submit()
      }}
    >
      <TextField
        label="Everything together, USD per month"
        value={draft.monthly}
        onChange={(monthly) => setDraft({ ...draft, monthly })}
        inputMode="decimal"
        placeholder="No budget"
        hint="The month is a calendar month in UTC."
        error={wrong.includes('') ? AMOUNT_ERROR : undefined}
      />
      {draft.repositories.map((r) => (
        <TextField
          key={r.repo}
          label={r.repo}
          value={r.amount}
          onChange={(amount) => setAmount(r.repo, amount)}
          inputMode="decimal"
          placeholder="No budget"
          error={wrong.includes(r.repo) ? AMOUNT_ERROR : undefined}
        />
      ))}
      {free.length > 0 ? (
        <Picker
          label="Give a repository a budget of its own"
          trigger={<span>Add a repository</span>}
          options={free.map((repo) => ({ value: repo, text: repo }))}
          searchable
          onSelect={(repo) =>
            setDraft({ ...draft, repositories: [...draft.repositories, { repo, amount: '' }] })
          }
        />
      ) : null}
      {demo ? <Note icon="info">The demo has no server to save this on.</Note> : null}
      {isError ? <ErrorState error={error} /> : null}
      <DialogActions>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="primary" type="submit" disabled={isLoading || demo}>
          Save the budget
        </Button>
      </DialogActions>
    </form>
  )
}

const Loaded = ({ onClose }: { onClose: () => void }) => {
  const { data, isError, error, asking, refetch } = useBudgetQuery(undefined, {
    refetchOnMountOrArgChange: true,
    selectFromResult: withAsking,
  })
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (!data || asking) return <Skeleton lines={4} />
  return <Form key={data.version} doc={data} onClose={onClose} />
}

/** Sets what a calendar month may cost: everything together, and the repositories with a budget of their own. */
export const BudgetDialog = ({ open, onClose }: { open: boolean; onClose: () => void }) => (
  <Dialog open={open} onClose={onClose} title="Monthly budget">
    <Loaded onClose={onClose} />
  </Dialog>
)
