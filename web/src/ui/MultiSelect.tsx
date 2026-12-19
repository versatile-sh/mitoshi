import { lazyTrigger, type Gate } from './lazy'
import { PopoverStatic } from './Popover'

export type MultiSelectProps = {
  label: string
  options: string[]
  value: string[]
  onChange: (value: string[]) => void
  allLabel?: string
  labels?: Readonly<Record<string, string>>
}

/** The text an option shows: its entry in `labels` when there is one, else the option itself. */
export const optionText = (option: string, labels?: Readonly<Record<string, string>>): string =>
  labels?.[option] ?? option

/** The trigger label and class of a filter chip: its name, and what is selected. */
export const multiSelectTrigger = ({ label, value, allLabel = 'All', labels }: MultiSelectProps) => {
  const first = value[0]
  const name = first === undefined ? allLabel : optionText(first, labels)
  const summary = first === undefined || value.length === 1 ? name : `${name} +${value.length - 1}`
  return {
    triggerClassName: value.length > 0 ? 'chip-btn is-set' : 'chip-btn',
    triggerName: null,
    trigger: (
      <>
        <span className="chip-key">{label}</span>
        <span className="chip-value">{summary}</span>
      </>
    ),
  }
}

const MultiSelectStatic = (props: MultiSelectProps & { gate: Gate }) => (
  <PopoverStatic label={props.label} gate={props.gate} {...multiSelectTrigger(props)} />
)

/** A filter chip that opens a checklist of options; the list's chunk loads on first intent. */
export const MultiSelect = lazyTrigger<MultiSelectProps>(
  () => import('./sdk/MultiSelect').then((m) => m.MultiSelect),
  MultiSelectStatic,
)
