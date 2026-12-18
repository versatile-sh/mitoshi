import { useState, type FormEvent } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { closeEditor, removeCategory, saveCategory } from '../app/workspaceSlice'
import { useActiveOrg, useAllRepos } from '../features/workspace/org'
import { MOTION } from '../lib/motion'
import {
  DEFAULT_ICON,
  NAME_MAX,
  categoryById,
  categoryIssue,
  inOrg,
  orgLabel,
  type Category,
} from '../lib/workspace'
import { Button, Dialog, Field, Icon, MultiSelect, categoryIcons, iconOr, useLinger } from '../ui'

type FormProps = { category: Category | undefined; org: string }

const Form = ({ category, org }: FormProps) => {
  const dispatch = useAppDispatch()
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const options = inOrg(useAllRepos(), org)
  const [name, setName] = useState(category?.name ?? '')
  const [icon, setIcon] = useState(iconOr(category?.icon ?? DEFAULT_ICON))
  const [repos, setRepos] = useState(category?.repos.filter((r) => options.includes(r)) ?? [])
  const [touched, setTouched] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const draft = { id: category?.id ?? '', org, name, icon, repos }
  const issue = categoryIssue(prefs, draft)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTouched(true)
    if (issue !== null) return
    dispatch(saveCategory({ ...(category ? { id: category.id } : {}), org, name, icon, repos }))
    dispatch(closeEditor())
  }
  const remove = () => {
    if (!category) return
    if (!confirming) {
      setConfirming(true)
      return
    }
    dispatch(removeCategory(category.id))
    dispatch(closeEditor())
  }
  const showIssue = issue !== null && (touched || name.trim() !== '') ? issue : undefined
  return (
    <form className="editor" onSubmit={submit} noValidate>
      <Field label="Name" error={showIssue} hint={`Up to ${NAME_MAX} characters, in ${orgLabel(org)}`}>
        <input
          className="field-input"
          value={name}
          placeholder="Payments"
          autoComplete="off"
          spellCheck={false}
          aria-invalid={showIssue ? true : undefined}
          onChange={(e) => setName(e.target.value)}
          onBlur={() => setTouched(true)}
        />
      </Field>
      <fieldset className="icon-field">
        <legend className="field-label">Icon</legend>
        <div className="icon-grid">
          {categoryIcons.map((n) => (
            <label key={n} className="icon-pick" title={n}>
              <input
                type="radio"
                name="category-icon"
                value={n}
                checked={icon === n}
                className="visually-hidden"
                aria-label={n}
                onChange={() => setIcon(n)}
              />
              <Icon name={n} />
            </label>
          ))}
        </div>
      </fieldset>
      <div className="field">
        <MultiSelect
          label="Repositories"
          options={options}
          value={repos}
          onChange={setRepos}
          allLabel="None"
        />
        <span className="field-hint muted">The repositories of {orgLabel(org)} this category groups.</span>
      </div>
      <div className="editor-actions">
        {category ? (
          <Button variant="ghost" onClick={remove} onBlur={() => setConfirming(false)}>
            {confirming ? 'Click again to delete' : 'Delete'}
          </Button>
        ) : (
          <span />
        )}
        <span className="editor-main">
          <Button variant="ghost" onClick={() => dispatch(closeEditor())}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={issue !== null && touched}>
            Save
          </Button>
        </span>
      </div>
    </form>
  )
}

/** The sheet that creates a category, or edits or deletes the one chosen. */
export const CategoryEditor = () => {
  const dispatch = useAppDispatch()
  const editor = useAppSelector((s) => s.workspace.editor)
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const active = useActiveOrg()
  const shown = useLinger(editor.open, MOTION.out)
  const category = editor.id === null ? undefined : categoryById(prefs, editor.id)
  const org = category?.org ?? active
  return (
    <Dialog
      open={editor.open}
      onClose={() => dispatch(closeEditor())}
      title={category ? 'Edit category' : 'New category'}
    >
      {shown ? <Form key={editor.id ?? 'new'} category={category} org={org} /> : null}
    </Dialog>
  )
}
