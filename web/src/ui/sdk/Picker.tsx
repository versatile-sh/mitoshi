import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandGroupLabel,
  CommandInput,
  CommandItem,
  CommandList,
} from '@ui-sdk/react/command'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import type { PickerOption, PickerProps } from '../Picker'
import type { PickerListProps } from '../PickerList'
import { Popover } from './Popover'
import './sdk.css'

export type { PickerOption, PickerProps }

type Group = { name: string | undefined; options: PickerOption[] }

const grouped = (options: PickerOption[]): Group[] =>
  options.reduce<Group[]>((acc, o) => {
    const last = acc[acc.length - 1]
    if (last && last.name === o.group) last.options.push(o)
    else acc.push({ name: o.group, options: [o] })
    return acc
  }, [])

type ListProps = Omit<PickerListProps, 'open'> & { close: () => void; takesFocus?: boolean }

const List = ({
  label,
  options,
  value,
  onSelect,
  searchable,
  placeholder,
  emptyText,
  close,
  takesFocus = false,
}: ListProps) => {
  const reserve = options.some((o) => o.hint)
  const chosen = options.find((o) => o.value === value)
  return (
    <Command
      filter="contains"
      {...(chosen ? { defaultValue: chosen.value } : {})}
      onAction={(picked) => {
        onSelect(picked)
        close()
      }}
    >
      <div data-slot="pick-search" data-hidden={searchable ? undefined : ''}>
        <Icon name="search" />
        <CommandInput
          aria-label={label}
          placeholder={placeholder ?? 'Search'}
          autoComplete="off"
          spellCheck={false}
          autoFocus={takesFocus}
        />
      </div>
      <CommandEmpty>{emptyText ?? 'Nothing matches'}</CommandEmpty>
      <CommandList aria-label={label}>
        {grouped(options).map((g) => {
          const rows = g.options.map((o) => (
            <CommandItem
              key={o.value}
              value={o.value}
              label={o.text}
              data-selected={o.value === value ? '' : undefined}
            >
              {o.mark ?? (o.icon ? <Icon name={o.icon} /> : null)}
              <span data-slot="pick-text">{o.label ?? o.text}</span>
              {o.hint ? <span data-slot="pick-hint">{o.hint}</span> : null}
              {o.value === value || reserve ? <Icon name="check" className="pick-check" /> : null}
            </CommandItem>
          ))
          return g.name ? (
            <CommandGroup key={g.name}>
              <CommandGroupLabel>{g.name}</CommandGroupLabel>
              {rows}
            </CommandGroup>
          ) : (
            <CommandGroup key={`${g.options[0]?.value ?? ''}-flat`}>{rows}</CommandGroup>
          )
        })}
      </CommandList>
    </Command>
  )
}

const stay = (): void => undefined

/** The list of a picker in a place that is open already; it takes the focus from what it replaces. */
export const PickerList = ({ open: _open, ...list }: PickerListProps) => (
  <List {...list} close={stay} takesFocus />
)

export const Picker = ({
  trigger,
  triggerClassName,
  triggerName,
  title,
  tip,
  tipPlacement,
  placement,
  caret,
  openOnMount,
  ...list
}: PickerProps & OpenOnMount) => (
  <Popover
    label={list.label}
    trigger={trigger}
    {...(triggerClassName ? { triggerClassName } : {})}
    {...(triggerName === undefined ? {} : { triggerName })}
    {...(title ? { title } : {})}
    {...(tip ? { tip } : {})}
    {...(tipPlacement ? { tipPlacement } : {})}
    {...(placement ? { placement } : {})}
    {...(caret === undefined ? {} : { caret })}
    {...(openOnMount ? { openOnMount } : {})}
  >
    {(close) => <List {...list} close={close} />}
  </Popover>
)
