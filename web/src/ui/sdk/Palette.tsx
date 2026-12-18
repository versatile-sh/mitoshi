import { useState } from 'react'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandGroupLabel,
  CommandInput,
  CommandItem,
  CommandList,
} from '@ui-sdk/react/command'
import { Dialog as Root, DialogBackdrop, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import { Icon } from '../Icon'
import { Kbd } from '../Kbd'
import type { PaletteItem, PaletteProps } from '../Palette'
import './sdk.css'

export type { PaletteItem, PaletteProps }

type Section = { group: string; items: PaletteItem[] }

const sections = (items: PaletteItem[]): Section[] =>
  items.reduce<Section[]>((acc, item) => {
    const last = acc[acc.length - 1]
    if (last && last.group === item.group) last.items.push(item)
    else acc.push({ group: item.group, items: [item] })
    return acc
  }, [])

export const Palette = ({
  open,
  onClose,
  label,
  placeholder,
  query,
  onQuery,
  items,
  emptyText,
  header,
  foot,
  onItemKey,
}: PaletteProps) => {
  const [highlighted, setHighlighted] = useState<string | null>(null)
  return (
    <Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent data-variant="palette" className="palette">
        <DialogTitle className="visually-hidden">{label}</DialogTitle>
        <Command
          filter={false}
          query={query}
          onQueryChange={onQuery}
          onValueChange={setHighlighted}
          {...(onItemKey ? { onKeyDown: (e) => onItemKey(e, highlighted) } : {})}
          onAction={(id) => {
            const item = items.find((i) => i.id === id)
            if (!item) return
            onClose()
            item.onSelect()
          }}
        >
          <div data-slot="palette-top">
            <div data-slot="palette-field">
              <Icon name="search" />
              <CommandInput
                aria-label={label}
                placeholder={placeholder}
                autoComplete="off"
                spellCheck={false}
              />
              <Kbd>Esc</Kbd>
            </div>
            {header ? <div data-slot="palette-header">{header}</div> : null}
          </div>
          <CommandEmpty>{emptyText}</CommandEmpty>
          <CommandList aria-label={label}>
            {sections(items).map((s) => (
              <CommandGroup key={s.group}>
                <CommandGroupLabel>{s.group}</CommandGroupLabel>
                {s.items.map((item) => (
                  <CommandItem key={item.id} value={item.id} label={item.label}>
                    {item.mark ?? <Icon name={item.icon} />}
                    <span data-slot="palette-label">{item.label}</span>
                    {item.detail ? <span data-slot="palette-detail">{item.detail}</span> : null}
                    {item.trailing ? <span data-slot="palette-trailing">{item.trailing}</span> : null}
                  </CommandItem>
                ))}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
        <footer data-slot="palette-foot">
          <span>
            <Kbd>↑</Kbd> <Kbd>↓</Kbd> move
          </span>
          <span>
            <Kbd>Enter</Kbd> open
          </span>
          {foot?.(highlighted)}
        </footer>
      </DialogContent>
    </Root>
  )
}
