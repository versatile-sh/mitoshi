import { useState, type FormEvent, type ReactNode } from 'react'
import { Button, SearchField } from '../../ui'

export type QueryBarProps = { query: string; onSubmit: (q: string) => void; children?: ReactNode }

/** The query, with a button that runs it and one that empties it; `children` stand at its end. */
export const QueryBar = ({ query, onSubmit, children }: QueryBarProps) => {
  const [draft, setDraft] = useState(query)
  const [seen, setSeen] = useState(query)
  if (seen !== query) {
    setSeen(query)
    setDraft(query)
  }
  const submit = (e: FormEvent): void => {
    e.preventDefault()
    onSubmit(draft.trim())
  }
  const clear = (): void => {
    setDraft('')
    onSubmit('')
  }
  return (
    <form className="logs-bar" onSubmit={submit} role="search">
      <SearchField
        label="Log query"
        placeholder="timeout level:error job:test -step:install"
        value={draft}
        onChange={setDraft}
        trailing={
          <span className="logs-clear">
            {draft === '' ? null : (
              <Button variant="ghost" icon="x" aria-label="Empty the query" onClick={clear} />
            )}
          </span>
        }
      />
      <Button type="submit" variant="primary">
        Search
      </Button>
      {children}
    </form>
  )
}
