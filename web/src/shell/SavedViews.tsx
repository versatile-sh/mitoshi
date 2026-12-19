import { useState, type FormEvent } from 'react'
import { replaceSearch } from '../app/urlState'
import { useTimeRange } from '../app/range'
import { useUrlVariables, type VarKey } from '../app/variables'
import {
  applyView,
  captureView,
  deleteView,
  MAX_NAME,
  nameProblem,
  saveView,
  useSavedViews,
  viewDetail,
  type SavedView,
} from '../features/views/savedViews'
import { useClipboard } from '../lib/clipboard'
import { Button, Icon, Popover } from '../ui'

const linkOf = (view: SavedView, keys: readonly VarKey[]): string => {
  const url = new URL(location.href)
  const q = new URLSearchParams(url.search)
  applyView(q, view, keys)
  url.search = q.toString()
  return url.toString()
}

const Panel = ({ keys, close }: { keys: readonly VarKey[]; close: () => void }) => {
  const views = useSavedViews()
  const vars = useUrlVariables()
  const time = useTimeRange()
  const [name, setName] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const [copied, copy] = useClipboard()
  const save = (e: FormEvent): void => {
    e.preventDefault()
    const found = nameProblem(name, views)
    if (found !== null) {
      setProblem(found)
      return
    }
    saveView(captureView(name, vars, time, keys))
    setName('')
    setProblem(null)
  }
  return (
    <div className="range-panel">
      {views.length === 0 ? (
        <p className="views-empty">No saved view yet. Save the filters and range you have set.</p>
      ) : (
        <ul className="views-list" aria-label="Saved views">
          {views.map((v) => (
            <li key={v.name} className="views-row">
              <button
                type="button"
                className="views-apply"
                onClick={() => {
                  replaceSearch((q) => applyView(q, v, keys))
                  close()
                }}
              >
                <span className="views-name" title={v.name}>
                  {v.name}
                </span>
                <span className="views-detail">{viewDetail(v)}</span>
              </button>
              <Button
                variant="ghost"
                icon="link"
                aria-label={`Copy link to ${v.name}`}
                onClick={() => void copy(linkOf(v, keys))}
              />
              <Button
                variant="ghost"
                icon="x"
                aria-label={`Delete ${v.name}`}
                onClick={() => deleteView(v.name)}
              />
            </li>
          ))}
        </ul>
      )}
      <form className="range-custom" onSubmit={save}>
        <p className="range-title">Save current view</p>
        <label className="range-field">
          <span>Name</span>
          <input
            type="text"
            value={name}
            maxLength={MAX_NAME}
            autoComplete="off"
            spellCheck={false}
            aria-invalid={problem !== null}
            onChange={(e) => {
              setName(e.target.value)
              setProblem(null)
            }}
          />
        </label>
        {problem ? (
          <p className="range-error" role="alert">
            {problem}
          </p>
        ) : null}
        <p className="views-note" role="status">
          {copied ? 'Link copied.' : 'A view keeps the filters and the time range.'}
        </p>
        <Button type="submit" variant="primary">
          Save view
        </Button>
      </form>
    </div>
  )
}

/** The header-row menu of saved filter views: apply one, copy its link, delete it, or save the filters and range now set. */
export const SavedViews = ({ keys }: { keys: readonly VarKey[] }) => {
  const views = useSavedViews()
  return (
    <Popover
      label="Saved views"
      triggerClassName="chip-btn"
      trigger={
        <>
          <Icon name="star" size={14} />
          <span className="chip-key">Views</span>
          {views.length > 0 ? <span className="chip-value">{views.length}</span> : null}
        </>
      }
    >
      {(close) => <Panel keys={keys} close={close} />}
    </Popover>
  )
}
