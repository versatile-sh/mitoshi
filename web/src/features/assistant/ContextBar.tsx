import { Button, Icon, SelectField, type IconName } from '../../ui'
import type { Chip, ChipId } from './context'

const chipIcon: Record<ChipId, IconName> = { repo: 'repo', run: 'workflow', job: 'logs', pr: 'pr' }

export type RepoPicker = { repos: string[]; value: string; onPick: (repo: string) => void }

export type ContextBarProps = {
  chips: Chip[]
  fixed: boolean
  picker: RepoPicker | null
  canRestore: boolean
  onRemove: (id: ChipId) => void
  onRestore: () => void
}

/** The identifiers the question will carry: each can be removed until the conversation starts, then they stay as they were sent. */
export const ContextBar = ({ chips, fixed, picker, canRestore, onRemove, onRestore }: ContextBarProps) => (
  <div className="as-context" role="group" aria-label="Context of this question">
    {chips.length === 0 ? null : (
      <ul className="as-chips">
        {chips.map((c) => (
          <li key={c.id} className="as-chip">
            <Icon name={chipIcon[c.id]} size={12} />
            <span className="as-chip-text">{c.label}</span>
            {fixed ? null : (
              <button
                type="button"
                className="as-chip-x"
                aria-label={`Remove ${c.label} from the context`}
                onClick={() => onRemove(c.id)}
              >
                <Icon name="x" size={12} />
              </button>
            )}
          </li>
        ))}
      </ul>
    )}
    {picker === null ? null : (
      <SelectField
        label="Repository to ask about"
        value={picker.value}
        options={[
          { value: '', label: 'Choose a repository' },
          ...picker.repos.map((r) => ({ value: r, label: r })),
        ]}
        onChange={picker.onPick}
      />
    )}
    {canRestore ? (
      <div className="as-restore">
        <Button variant="ghost" icon="refresh" onClick={onRestore}>
          Restore the context of this page
        </Button>
      </div>
    ) : null}
    {fixed ? <p className="as-context-note muted">The context is fixed once a conversation starts.</p> : null}
  </div>
)
