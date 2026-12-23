import { Button, Chip, Picker, Tip, type IconName } from '../../ui'
import type { Chip as ChipItem, ChipId } from './context'

const chipIcon: Record<ChipId, IconName> = { repo: 'repo', run: 'workflow', job: 'logs', pr: 'pr' }

export type ContextBarProps = {
  /** What the open conversation began with; empty before the first question, while it can still be chosen. */
  about: string
  chips: ChipItem[]
  repos: string[]
  canRestore: boolean
  onPick: (repo: string) => void
  onRemove: (id: ChipId) => void
  onRestore: () => void
}

/** What the question is about: each part can be left out until the conversation starts, and a page with no repository asks for one. */
export const ContextBar = ({
  about,
  chips,
  repos,
  canRestore,
  onPick,
  onRemove,
  onRestore,
}: ContextBarProps) =>
  about ? (
    <p className="as-context">
      <Tip
        tip="A conversation stays with what it began with. Start a new one to ask about something else."
        align="start"
      >
        <span>About {about}</span>
      </Tip>
    </p>
  ) : (
    <div className="as-context" role="group" aria-label="What the question is about">
      <span>About</span>
      {chips.length > 0 ? (
        <ul className="as-chips">
          {chips.map((c) => (
            <li key={c.id}>
              <Chip
                icon={chipIcon[c.id]}
                onRemove={() => onRemove(c.id)}
                removeLabel={`Leave ${c.label} out of the question`}
              >
                {c.label}
              </Chip>
            </li>
          ))}
        </ul>
      ) : repos.length === 0 ? (
        <span>a repository, once this server follows one</span>
      ) : (
        <Picker
          label="Repository to ask about"
          trigger={<span>Choose a repository</span>}
          options={repos.map((repo) => ({ value: repo, text: repo }))}
          searchable={repos.length > 8}
          placeholder="Search repositories"
          onSelect={onPick}
        />
      )}
      {canRestore ? (
        <Button variant="ghost" icon="undo" onClick={onRestore}>
          Undo
        </Button>
      ) : null}
    </div>
  )
