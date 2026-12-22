import { Picker, type PickerOption } from '../../ui'

export type ChoiceProps = {
  label: string
  options: PickerOption[]
  value: string
  onSelect: (value: string) => void
  searchable?: boolean
  /** What the button says while nothing is chosen. */
  placeholder?: string
}

/** A list of options behind a button as wide as the column of the controls. */
export const Choice = ({ label, options, value, onSelect, searchable, placeholder }: ChoiceProps) => {
  const text = options.find((o) => o.value === value)?.text ?? (value || placeholder || '')
  return (
    <Picker
      label={label}
      triggerClassName="st-choice"
      caret
      placement="start"
      value={value}
      options={options}
      searchable={searchable ?? false}
      onSelect={onSelect}
      trigger={<span className="st-choice-text">{text}</span>}
    />
  )
}
