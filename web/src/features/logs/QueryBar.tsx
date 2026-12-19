import { useState, type FormEvent } from 'react'
import { Button, Icon, SearchField, Tooltip } from '../../ui'
import { parseQuery, removeTermAt, stringifyTerm } from './query'

export const QueryBar = ({ query, onSubmit }: { query: string; onSubmit: (q: string) => void }) => {
  const [draft, setDraft] = useState(query)
  const [seen, setSeen] = useState(query)
  if (seen !== query) {
    setSeen(query)
    setDraft(query)
  }
  const terms = parseQuery(query)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    onSubmit(draft.trim())
  }
  return (
    <div className="logs-query">
      <form className="logs-query-form" onSubmit={submit} role="search">
        <SearchField
          label="Log query"
          placeholder="timeout level:error job:test -step:install"
          value={draft}
          onChange={setDraft}
        />
        <Button type="submit" variant="primary" icon="arrow-right">
          Run
        </Button>
        {query ? <Button icon="x" aria-label="Clear query" onClick={() => onSubmit('')} /> : null}
      </form>
      <p className="logs-syntax mono">
        repo: workflow: job: step: level: run: · quote values with spaces · - negates
      </p>
      {terms.length > 0 ? (
        <ul className="logs-terms" aria-label="Active filters">
          {terms.map((t, i) => (
            <li key={`${stringifyTerm(t)}-${i}`}>
              <Tooltip title="Remove this filter">
                {(bind) => (
                  <button
                    type="button"
                    {...bind}
                    className={t.negate ? 'logs-term is-neg' : 'logs-term'}
                    onClick={() => onSubmit(removeTermAt(query, i))}
                  >
                    <span className="mono">{stringifyTerm(t)}</span>
                    <Icon name="x" size={12} />
                    <span className="visually-hidden">Remove filter</span>
                  </button>
                )}
              </Tooltip>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
