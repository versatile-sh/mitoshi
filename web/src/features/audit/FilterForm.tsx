import { useState } from 'react'
import { go } from '../../app/navigate'
import { Button, Input, type PickerOption } from '../../ui'
import { Choice } from '../settings/Choice'
import {
  emptyFilters,
  filterParams,
  filtersPlace,
  isFiltered,
  type AuditFilters,
  type Decision,
} from './filters'
import { phraseGroups, pickText } from './phrases'

const answers: { value: Decision; text: string }[] = [
  { value: '', text: 'Any' },
  { value: 'allow', text: 'Allowed' },
  { value: 'deny', text: 'Refused' },
]

const deeds: PickerOption[] = [
  { value: '', text: 'Anything' },
  ...phraseGroups.flatMap(([group, phrases]) =>
    Object.entries(phrases).map(([value, phrase]) => ({ value, text: pickText(phrase), group })),
  ),
]

type TextKey = 'actor' | 'resource' | 'since' | 'until'

type FieldProps = {
  name: TextKey
  label: string
  type?: 'search' | 'date'
  example?: string
  draft: AuditFilters
  onChange: (patch: Partial<AuditFilters>) => void
}

const Field = ({ name, label, type = 'search', example, draft, onChange }: FieldProps) => (
  <label className="au-field">
    <span>{label}</span>
    <Input
      type={type}
      value={draft[name]}
      autoComplete="off"
      enterKeyHint="search"
      {...(example ? { placeholder: example } : {})}
      onChange={(e) => onChange({ [name]: e.target.value })}
    />
  </label>
)

export type FilterFormProps = {
  applied: AuditFilters
  /** Reads the same events again. */
  onAgain: () => void
}

/** What the events are filtered by, in the words of the events. It waits for Show or Enter, because the log records every time somebody reads it. */
export const FilterForm = ({ applied, onAgain }: FilterFormProps) => {
  const [draft, setDraft] = useState(applied)
  const [all, setAll] = useState(false)
  const set = (patch: Partial<AuditFilters>) => setDraft((d) => ({ ...d, ...patch }))
  const more = Object.keys(filterParams({ ...applied, actor: '' })).length
  const field = { draft, onChange: set }
  return (
    <form
      className="au-form"
      data-all={all}
      aria-label="Filter the events"
      onSubmit={(e) => {
        e.preventDefault()
        if (filtersPlace(draft) === filtersPlace(applied)) onAgain()
        else go(filtersPlace(draft))
      }}
    >
      <div className="au-first">
        <Field {...field} name="actor" label="Who" example="Name or id" />
        <Button
          className="au-more"
          icon="filter"
          aria-expanded={all}
          aria-label={more > 0 ? `More filters, ${more} on` : 'More filters'}
          onClick={() => setAll((was) => !was)}
        >
          {more > 0 ? String(more) : null}
        </Button>
      </div>
      <div className="au-rest">
        <div className="au-field">
          <span>Did</span>
          <Choice
            searchable
            label="What they did"
            value={draft.action}
            options={deeds}
            onSelect={(action) => set({ action })}
          />
        </div>
        <Field {...field} name="resource" label="To" example="Repository, setting" />
        <div className="au-field">
          <span>Answer</span>
          <Choice
            label="Answer"
            value={draft.decision}
            options={answers}
            onSelect={(v) => set({ decision: answers.find((a) => a.value === v)?.value ?? '' })}
          />
        </div>
        <Field {...field} name="since" label="From" type="date" />
        <Field {...field} name="until" label="Until" type="date" />
        <div className="au-field">
          <span />
          <div className="au-acts">
            <Button type="submit" variant="primary">
              Show
            </Button>
            <Button
              variant="ghost"
              disabled={!isFiltered(applied) && !isFiltered(draft)}
              onClick={() => {
                setDraft(emptyFilters)
                if (isFiltered(applied)) go(filtersPlace(emptyFilters))
              }}
            >
              Clear
            </Button>
          </div>
        </div>
      </div>
    </form>
  )
}
