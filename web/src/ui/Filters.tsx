import { Icon } from './Icon'
import { lazyTrigger, type Gate } from './lazy'
import { optionText } from './MultiSelect'
import type { Asked } from './pick'
import { PopoverStatic } from './Popover'

/** One thing a list can be filtered by: its options and the ones that are on, one at most when it is `single`. */
export type FilterField = Pick<Asked, 'total'> & {
  key: string
  label: string
  options: string[]
  value: string[]
  labels?: Readonly<Record<string, string>>
  single?: boolean
}

export type FiltersProps = Omit<Asked, 'total'> & {
  fields: FilterField[]
  onChange: (key: string, value: string[]) => void
  onClear: () => void
  counted?: boolean
}

const PER_FIELD = 8

/** What is on in a field, in the words of a chip: the first option and how many more. */
export const filterSummary = ({ value, labels }: FilterField): string => {
  const first = value[0]
  if (first === undefined) return ''
  return value.length === 1 ? optionText(first, labels) : `${optionText(first, labels)} +${value.length - 1}`
}

/** What the box over the filters can find, in the words of their first labels. */
export const filterHint = (fields: readonly FilterField[]): string => {
  const said = fields
    .slice(0, 3)
    .map((f) => f.label.toLowerCase())
    .join(', ')
  return `${said.charAt(0).toUpperCase()}${said.slice(1)}${fields.length > 3 ? '…' : ''}`
}

/** The options of every field that match what was typed, a few per field, so one box finds a branch as well as an event. */
export const filterHits = (fields: readonly FilterField[], query: string): FilterField[] => {
  const q = query.trim().toLowerCase()
  if (q === '') return []
  return fields.flatMap((field) => {
    const options = field.options
      .filter((o) => optionText(o, field.labels).toLowerCase().includes(q))
      .slice(0, PER_FIELD)
    return options.length > 0 ? [{ ...field, options }] : []
  })
}

/** The trigger of the filter menu; `counted` puts the number of fields that are on in it, and what they are in its tip, for a row without chips. */
export const filtersTrigger = ({ fields, counted = false }: FiltersProps) => {
  const set = counted ? fields.filter((f) => f.value.length > 0) : []
  const on = set.length
  return {
    triggerClassName: on > 0 ? 'chip-btn is-set' : 'chip-btn',
    triggerName: null,
    tip: set.map((f) => `${f.label}: ${filterSummary(f)}`).join(', ') || 'Filters',
    tipPlacement: 'below' as const,
    tipWhenCut: on === 0,
    trigger: (
      <>
        <Icon name="filter" size={14} />
        <span className="chip-key">{on > 0 ? `Filters ${on}` : 'Filters'}</span>
      </>
    ),
  }
}

const FiltersStatic = (props: FiltersProps & { gate: Gate }) => (
  <PopoverStatic label="Filters" gate={props.gate} {...filtersTrigger(props)} />
)

/** One button for many filters: pick what to filter by, then the options, or type to search the options of all of them. */
export const Filters = lazyTrigger<FiltersProps>(
  () => import('./sdk/Filters').then((m) => m.Filters),
  FiltersStatic,
)
