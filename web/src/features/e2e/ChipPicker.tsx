import { Picker, type PickerOption } from '../../ui'

const SEARCH_FROM = 8

type ChipPickerProps = {
  label: string
  value: string
  options: PickerOption[]
  all?: string
  onSelect: (value: string) => void
}

/** A button that says what a page is narrowed to, `Branch main`, and opens the choices; `all` is the one that narrows nothing. Without it the choice always has a value and is no filter, so it stays neutral. */
export const ChipPicker = ({ label, value, options, all, onSelect }: ChipPickerProps) => (
  <Picker
    label={label}
    triggerClassName={all && value ? 'chip-btn is-set' : 'chip-btn'}
    trigger={
      <>
        <span className="chip-key">{label}</span>
        <span className="chip-value">{options.find((o) => o.value === value)?.text ?? (value || 'All')}</span>
      </>
    }
    options={all ? [{ value: '', text: all }, ...options] : options}
    value={value}
    searchable={options.length >= SEARCH_FROM}
    onSelect={onSelect}
  />
)
