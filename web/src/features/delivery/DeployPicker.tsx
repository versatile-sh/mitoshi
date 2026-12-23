import { CodeBlock, Picker, Popover, type PickerOption } from '../../ui'
import { deployMeaning, deployText, type DeployKind, type DeployOption, type RepoDelivery } from './delivery'

/** Keeps what counts as a deploy of a repository, or goes back to the configured one with null. */
export type Choose = (repo: string, deploy: string | null) => void

const kindNames: Record<DeployKind, string> = {
  environment: 'GitHub environments',
  workflow: 'Workflows',
  branch: 'Branches',
}

const optionsOf = (options: readonly DeployOption[], reset: boolean): PickerOption[] => [
  ...(reset ? [{ value: '', text: 'As configured' }] : []),
  ...options.map((o) => ({
    value: deployText(o),
    text: o.name,
    group: kindNames[o.kind],
    hint: `${o.count} seen${o.likely ? ', looks like a deploy' : ''}`,
  })),
]

type DeployPickerProps = { report: RepoDelivery; personal: boolean; onChoose: Choose }

/** The control that says what counts as a deploy of one repository. */
export const DeployPicker = ({ report, personal, onChoose }: DeployPickerProps) => {
  const { repo, definition, options } = report
  return (
    <Picker
      label={`What counts as a deploy of ${repo}`}
      trigger={
        <span className="delivery-chosen">
          {definition ? (
            <>
              <span className="muted">A deploy is</span> <span className="clip">{definition.name}</span>
            </>
          ) : (
            'Choose'
          )}
        </span>
      }
      {...(definition ? { tip: deployMeaning(definition), tipPlacement: 'below' as const } : {})}
      options={optionsOf(options, personal)}
      {...(definition ? { value: deployText(definition) } : {})}
      searchable
      onSelect={(v) => onChoose(repo, v || null)}
    />
  )
}

/** How a choice of one person becomes the one of everybody; `kept` says that this browser remembers it, otherwise it is only in the address. */
export const ShareDeploy = ({ report, kept }: { report: RepoDelivery; kept: boolean }) => {
  const { repo, definition } = report
  if (!definition) return null
  return (
    <Popover label="Make this choice the one of everybody" trigger="Only you see this" placement="end">
      {() => (
        <div className="delivery-share">
          <p>
            {kept ? 'This choice is kept in this browser.' : 'This choice is part of the address.'} To make it
            the one of everybody, add it to the configuration:
          </p>
          <CodeBlock
            code={`delivery:\n  ${repo}: "${deployText(definition).replaceAll(/["\\]/g, '\\$&')}"`}
            label="Configuration of the deploy"
          />
        </div>
      )}
    </Popover>
  )
}
