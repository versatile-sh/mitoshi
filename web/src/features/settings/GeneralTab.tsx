import { useState } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { toggleFavourite } from '../../app/workspaceSlice'
import { useNow } from '../../lib/now'
import { Badge, Banner, Button, Cell, ClipLink, RelativeTime, TextField } from '../../ui'
import '../bounded.css'
import { Feedback } from './Feedback'
import { FollowForm } from './FollowForm'
import { parseNumber, type SettingsDoc, type SettingsPatch } from './model'
import { useSave } from './useSave'
import { GuidedEmpty } from '../onboarding/empty'
import { FOLLOW_COMMAND } from '../onboarding/snippets'

const Repos = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const dispatch = useAppDispatch()
  const favourites = useAppSelector((s) => s.workspace.prefs.favourites)
  const editable = doc.writable && doc.general.canFollow
  const remove = (repo: string) => void saver.save({ general: { repos: { remove: [repo] } } })
  return (
    <Cell
      size="grow"
      title="Followed repositories"
      scroll
      info="Repositories this server polls. Adding one checks that GitHub lets the current token read it."
      meta={<span className="mono muted">{doc.general.repos.length}</span>}
    >
      <div className="st-stack">
        <Feedback doc={doc} saver={saver} />
        <FollowForm saver={saver} editable={editable} />
        {doc.general.repos.length === 0 ? (
          <GuidedEmpty
            title="No followed repositories"
            why="Add one with the form above, or start the server with a repository."
            action={{ kind: 'command', code: FOLLOW_COMMAND, label: 'serve command' }}
          />
        ) : (
          <ul className="st-repos">
            {doc.general.repos.map((r) => {
              const favourite = favourites.some((f) => f.toLowerCase() === r.toLowerCase())
              return (
                <li key={r}>
                  <ClipLink className="mono st-repo row-link" to={href({ name: 'runs', repo: r })} tip={r}>
                    {r}
                  </ClipLink>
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
                  >
                    Unfollow
                  </Button>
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
      size="grow"
      title="Polling and history"
      scroll
      info="How often runs are refreshed, and how many earlier runs a run is compared with."
      meta={<Badge tone={dirty ? 'warn' : 'neutral'}>{dirty ? 'Unsaved changes' : 'Saved settings'}</Badge>}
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
          <TextField
            mono
            label="Active run interval (seconds)"
            hint="Poll interval while a run is in progress."
            error={saver.errors['general.polling.fast_s']}
            inputMode="numeric"
            value={fast}
            disabled={disabled}
            onChange={(v) => setEdits((x) => ({ ...x, fast: v }))}
          />
          <TextField
            mono
            label="Idle repository interval (seconds)"
            hint={`Poll interval otherwise, up to ${polling.maxS} seconds.`}
            error={saver.errors['general.polling.slow_s']}
            inputMode="numeric"
            value={slow}
            disabled={disabled}
            onChange={(v) => setEdits((x) => ({ ...x, slow: v }))}
          />
          <TextField
            mono
            label="History depth (runs)"
            hint={`Earlier runs of a workflow used as the baseline (${history.min} to ${history.max}, default ${history.default}).`}
            error={saver.errors['general.history_runs']}
            inputMode="numeric"
            value={depth}
            disabled={disabled}
            onChange={(v) => setEdits((x) => ({ ...x, depth: v }))}
          />
        </div>
        <div className="st-actions">
          <Button variant="primary" type="submit" disabled={disabled || !dirty || !valid}>
            {saver.saving ? 'Saving' : dirty ? 'Save changes' : 'Saved'}
          </Button>
          <span className="muted st-where">
            {doc.file ? (
              <>
                Configuration: <span className="mono">{doc.file}</span>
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

const File = ({ doc }: { doc: SettingsDoc }) => {
  const now = useNow(60_000)
  const c = doc.config
  if (!c.file && !c.loadedAt) return null
  const waits = c.restart.length
  const wrong = c.errors.length > 0
  return (
    <Cell
      size="grow"
      title="Configuration file"
      info="A saved file is in force without a start. A mistake changes nothing: the server keeps the last file that was right and names the line."
      meta={
        <Badge tone={wrong ? 'danger' : waits > 0 ? 'warn' : 'ok'}>
          {wrong ? 'Not applied' : waits > 0 ? 'Waits for a start' : 'In force'}
        </Badge>
      }
    >
      <div className="st-stack">
        {wrong ? (
          <Banner tone="danger">
            The file was not applied
            {c.failedAt ? (
              <>
                , <RelativeTime at={c.failedAt} now={now} />
              </>
            ) : null}
            . The settings before it stay in force.
          </Banner>
        ) : null}
        {wrong ? (
          <ul className="st-lines" aria-label="Mistakes in the file">
            {c.errors.map((e) => (
              <li key={`${e.line}-${e.message}`}>
                {e.line > 0 ? <span className="mono muted">line {e.line}</span> : null} {e.message}
              </li>
            ))}
          </ul>
        ) : null}
        <p className="st-where">
          <span className="mono">{c.file || 'No file: the defaults are in use'}</span>
          {c.loadedAt ? (
            <span className="muted">
              {' '}
              read <RelativeTime at={c.loadedAt} now={now} />
            </span>
          ) : null}
        </p>
        {waits > 0 ? (
          <ul className="st-lines" aria-label="Changes that wait for a start">
            {c.restart.map((r) => (
              <li key={r.key}>
                <span className="mono">{r.key}</span> waits for a start: {r.why}
              </li>
            ))}
          </ul>
        ) : null}
        {c.flags.length > 0 ? (
          <ul className="st-lines" aria-label="Keys that a flag replaces">
            {c.flags.map((f) => (
              <li key={f.key}>
                <span className="mono">{f.key}</span> is set by <span className="mono">{f.flag}</span>, so the
                file does not change it
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </Cell>
  )
}

/** Repository subscriptions, polling preferences and the state of the configuration file. */
export const GeneralTab = ({ doc }: { doc: SettingsDoc }) => (
  <div className="st-cols fill-grid">
    <Repos doc={doc} />
    <Polling doc={doc} />
    <File doc={doc} />
  </div>
)
