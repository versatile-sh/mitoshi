import type { ReactNode } from 'react'
import type { IconName } from './Icon'
import type { Gate } from './lazy'
import { lazyTrigger } from './lazy'
import { PopoverStatic, type PopoverPlacement } from './Popover'
import type { TooltipPlacement } from './Tooltip'

export type PickerOption = {
  value: string
  text: string
  label?: ReactNode
  group?: string
  icon?: IconName
  mark?: ReactNode
  hint?: string
}

export type PickerProps = {
  label: string
  trigger: ReactNode
  triggerClassName?: string
  triggerName?: string | null
  title?: string
  tip?: string
  tipPlacement?: TooltipPlacement
  options: PickerOption[]
  value?: string
  onSelect: (value: string) => void
  searchable?: boolean
  placeholder?: string
  emptyText?: string
  placement?: PopoverPlacement
  caret?: boolean
}

const PickerStatic = ({
  label,
  trigger,
  triggerClassName,
  triggerName,
  title,
  tip,
  tipPlacement,
  caret,
  gate,
}: PickerProps & { gate: Gate }) => (
  <PopoverStatic
    label={label}
    trigger={trigger}
    gate={gate}
    {...(triggerClassName ? { triggerClassName } : {})}
    {...(triggerName === undefined ? {} : { triggerName })}
    {...(title ? { title } : {})}
    {...(tip ? { tip } : {})}
    {...(tipPlacement ? { tipPlacement } : {})}
    {...(caret === undefined ? {} : { caret })}
  />
)

/** A button that opens a list of options to choose from; the list's chunk loads on first intent. */
export const Picker = lazyTrigger<PickerProps>(
  () => import('./sdk/Picker').then((m) => m.Picker),
  PickerStatic,
)
