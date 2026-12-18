import { useState } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { toggleFavourite } from '../../app/workspaceSlice'
import { Button, Cell, Field, RouteLink } from '../../ui'
import { Feedback } from './Feedback'
import { parseNumber, type SettingsDoc, type SettingsPatch } from './model'
import { useSave } from './useSave'
import { GuidedEmpty } from '../onboarding/empty'
import { SERVE_COMMAND } from '../onboarding/snippets'

const Repos = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const dispatch = useAppDispatch()
  const favourites = useAppSelector((s) => s.workspace.prefs.favourites)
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
              className="field-input mono"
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
          <GuidedEmpty
            title="No followed repositories"
            why="Add one with the form above, or start the server with a repository."
            action={{ kind: 'command', code: SERVE_COMMAND, label: 'serve command' }}
          />
        ) : (
          <ul className="st-repos">
            {doc.general.repos.map((r) => {
              const favourite = favourites.some((f) => f.toLowerCase() === r.toLowerCase())
              return (
                <li key={r}>
                  <RouteLink className="mono st-repo" to={href({ name: 'runs', repo: r })} title={r}>
                    {r}
                  </RouteLink>
                  <Button
                    variant="ghost"
                    icon="star"
                    className={favourite ? 'pin-btn is-pinned' : 'pin-btn'}
                    aria-label={favourite ? `Remove ${r} from favourites` : `Add ${r} to favourites`}
                    aria-pressed={favourite}
                    onClick={() => dispatch(toggleFavourite(r))}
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
              className="field-input mono"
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
              className="field-input mono"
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
              className="field-input mono"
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
