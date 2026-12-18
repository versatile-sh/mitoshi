import { useState } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { togglePin } from '../../app/uiSlice'
import { Button, Cell, Empty } from '../../ui'
import { Feedback } from './Feedback'
import { parseNumber, type SettingsDoc, type SettingsPatch } from './model'
import { useSave } from './useSave'

const Field = ({
  label,
  hint,
  error,
  children,
}: {
  label: string
  hint?: string
  error?: string | undefined
  children: React.ReactNode
}) => (
  <label className="st-field">
    <span className="st-field-label">{label}</span>
    {children}
    {error ? (
      <span className="st-field-error" role="alert">
        {error}
      </span>
    ) : hint ? (
      <span className="st-field-hint muted">{hint}</span>
    ) : null}
  </label>
)

const Repos = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const dispatch = useAppDispatch()
  const pins = useAppSelector((s) => s.ui.pins)
  const [name, setName] = useState('')
  const editable = doc.writable && doc.general.canFollow
  const add = async () => {
    if (await saver.save({ general: { repos: { add: [name.trim()] } } })) setName('')
  }
  const remove = (repo: string) => void saver.save({ general: { repos: { remove: [repo] } } })
  const error = saver.errors['general.repos.add[0]'] ?? saver.errors['general.repos']
  return (
    <Cell
      title="Followed repositories"
      info="Repositories this server polls. Adding one checks that GitHub lets the current token read it."
      meta={<span className="mono muted">{doc.general.repos.length}</span>}
    >
      <div className="st-stack">
        <Feedback doc={doc} saver={saver} />
        <form
          className="st-inline"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) void add()
          }}
        >
          <Field label="Add by owner/repo" error={error}>
            <input
              className="st-input mono"
              value={name}
              placeholder="owner/repo"
              disabled={!editable || saver.saving}
              spellCheck={false}
              autoCapitalize="none"
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Button
            variant="primary"
            icon="plus"
            type="submit"
            disabled={!editable || saver.saving || name.trim() === ''}
          >
            {saver.saving ? 'Checking' : 'Follow'}
          </Button>
        </form>
        {doc.general.repos.length === 0 ? (
          <Empty title="No followed repositories">
            Add one above, or start with <code>mitoshi serve --repo owner/name</code>.
          </Empty>
        ) : (
          <ul className="st-repos">
            {doc.general.repos.map((r) => {
              const pinned = pins.includes(r)
              return (
                <li key={r}>
                  <a className="mono st-repo" href={href({ name: 'runs', repo: r })} title={r}>
                    {r}
                  </a>
                  <Button
                    variant="ghost"
                    icon="star"
                    className={pinned ? 'pin-btn is-pinned' : 'pin-btn'}
                    aria-label={pinned ? `Unpin ${r}` : `Pin ${r}`}
                    aria-pressed={pinned}
                    onClick={() => dispatch(togglePin(r))}
                  />
                  <Button
                    variant="ghost"
                    icon="x"
                    aria-label={`Stop following ${r}`}
                    disabled={!editable || saver.saving}
                    onClick={() => remove(r)}
                  />
                </li>
              )
            })}
          </ul>
        )}
        {doc.general.canFollow ? null : (
          <p className="st-hint">The repository list of this server is set in its configuration file.</p>
        )}
      </div>
    </Cell>
  )
}

const Polling = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const { polling, history } = doc.general
  const [edits, setEdits] = useState<{ fast?: string; slow?: string; depth?: string }>({})
  const fast = edits.fast ?? String(polling.fastS)
  const slow = edits.slow ?? String(polling.slowS)
  const depth = edits.depth ?? String(history.value)
  const f = parseNumber(fast)
  const s = parseNumber(slow)
  const d = parseNumber(depth)
  const dirty = f !== polling.fastS || s !== polling.slowS || d !== history.value
  const valid = f !== null && s !== null && d !== null
  const submit = () => {
    if (!valid) return
    const patch: NonNullable<SettingsPatch['general']> = {}
    if (f !== polling.fastS || s !== polling.slowS) patch.polling = { fast_s: f, slow_s: s }
    if (d !== history.value) patch.history_runs = d
    void saver.save({ general: patch }).then((saved) => {
      if (saved) setEdits({})
    })
  }
  const disabled = !doc.writable || saver.saving
  return (
    <Cell
      title="Polling and history"
      info="How often runs are refreshed, and how many earlier runs a run is compared with."
    >
      <form
        className="st-stack"
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        <Feedback doc={doc} saver={saver} />
        <div className="st-grid2">
          <Field
            label="Running runs, seconds"
            hint="Poll interval while a run is in progress."
            error={saver.errors['general.polling.fast_s']}
          >
            <input
              className="st-input mono"
              inputMode="numeric"
              value={fast}
              disabled={disabled}
              onChange={(e) => setEdits((x) => ({ ...x, fast: e.target.value }))}
            />
          </Field>
          <Field
            label="Idle repositories, seconds"
            hint={`Poll interval otherwise, up to ${polling.maxS}.`}
            error={saver.errors['general.polling.slow_s']}
          >
            <input
              className="st-input mono"
              inputMode="numeric"
              value={slow}
              disabled={disabled}
              onChange={(e) => setEdits((x) => ({ ...x, slow: e.target.value }))}
            />
          </Field>
          <Field
            label="History depth, runs"
            hint={`Earlier runs of a workflow used as the baseline (${history.min} to ${history.max}, default ${history.default}).`}
            error={saver.errors['general.history_runs']}
          >
            <input
              className="st-input mono"
              inputMode="numeric"
              value={depth}
              disabled={disabled}
              onChange={(e) => setEdits((x) => ({ ...x, depth: e.target.value }))}
            />
          </Field>
        </div>
        <div className="st-actions">
          <Button variant="primary" type="submit" disabled={disabled || !dirty || !valid}>
            {saver.saving ? 'Saving' : 'Save'}
          </Button>
          <span className="muted st-where">
            {doc.file ? (
              <>
                Saved to <span className="mono">{doc.file}</span>
                {doc.fileExists ? '' : ' (created on the first save)'}
              </>
            ) : (
              'No configuration file location'
            )}
          </span>
        </div>
      </form>
    </Cell>
  )
}

export const GeneralTab = ({ doc }: { doc: SettingsDoc }) => (
  <div className="st-cols">
    <Repos doc={doc} />
    <Polling doc={doc} />
  </div>
)
