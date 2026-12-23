import { lazyTrigger, type Gate } from './lazy'
import type { Asked } from './pick'
import { PopoverStatic } from './Popover'

/** A filter and its options; a `single` one has one option on at most, for a list that can follow only one. */
export type MultiSelectProps = Asked & {
  label: string
  options: string[]
  value: string[]
  onChange: (value: string[]) => void
  allLabel?: string
  labels?: Readonly<Record<string, string>>
  single?: boolean
}

/** The text an option shows: its entry in `labels` when there is one, else the option itself. */
export const optionText = (option: string, labels?: Readonly<Record<string, string>>): string =>
  labels?.[option] ?? option

/** The trigger label and class of a filter chip: its name, and what is selected. The tip says both in full where there is no room for them. */
export const multiSelectTrigger = ({ label, value, allLabel = 'All', labels }: MultiSelectProps) => {
  const names = value.map((v) => optionText(v, labels))
  const [name = allLabel] = names
  const summary = names.length > 1 ? `${name} +${names.length - 1}` : name
  return {
    triggerClassName: value.length > 0 ? 'chip-btn is-set' : 'chip-btn',
    triggerName: null,
    tip: `${label}: ${names.join(', ') || allLabel}`,
    tipPlacement: 'below' as const,
    tipWhenCut: true,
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
