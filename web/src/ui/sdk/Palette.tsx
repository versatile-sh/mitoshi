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
import { Popover as FloatingRoot, PopoverContent } from '@ui-sdk/react/popover'
import { Icon } from '../Icon'
import { Kbd } from '../Kbd'
import type { PaletteItem, PalettePlacement, PaletteProps } from '../Palette'
import { SearchFrame } from '../SearchField'
import './sdk.css'

export type { PaletteItem, PalettePlacement, PaletteProps }

type Section = { group: string; items: PaletteItem[] }

type BodyProps = Omit<PaletteProps, 'open' | 'placement'>

const sections = (items: PaletteItem[]): Section[] =>
  items.reduce<Section[]>((acc, item) => {
    const last = acc[acc.length - 1]
    if (last && last.group === item.group) last.items.push(item)
    else acc.push({ group: item.group, items: [item] })
    return acc
  }, [])

const Body = ({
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
}: BodyProps) => {
  const [highlighted, setHighlighted] = useState<string | null>(null)
  return (
    <>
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
          <SearchFrame size="lg" trailing={<Kbd>Esc</Kbd>}>
            <CommandInput
              aria-label={label}
              placeholder={placeholder}
              autoComplete="off"
              spellCheck={false}
            />
          </SearchFrame>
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
    </>
  )
}

const pressedInside = (selector: string, target: EventTarget | null | undefined): boolean =>
  target instanceof Node && (document.querySelector(selector)?.contains(target) ?? false)

const Floating = ({ open, placement, ...body }: PaletteProps & { placement: PalettePlacement }) => {
  const sheet = placement.kind === 'sheet'
  const anchor = placement.kind === 'anchored' ? placement.to : null
  return (
    <FloatingRoot
      open={open}
      presentation={sheet ? 'sheet' : 'popover'}
      {...(sheet ? {} : { modal: 'trap-focus' as const })}
      onOpenChange={(next, details) => {
        if (next) return
        if (
          anchor !== null &&
          details.reason === 'outside-press' &&
          pressedInside(anchor, details.event?.target)
        ) {
          details.cancel()
          return
        }
        body.onClose()
      }}
    >
      <PopoverContent
        data-variant="palette"
        aria-label={body.label}
        align="start"
        sideOffset={4}
        collisionPadding={8}
        {...(placement.kind === 'anchored'
          ? { side: placement.side, anchor: placement.to, finalFocus: placement.to }
          : {})}
      >
        <Body {...body} />
      </PopoverContent>
    </FloatingRoot>
  )
}

export const Palette = ({ open, placement, ...body }: PaletteProps) =>
  placement ? (
    <Floating open={open} placement={placement} {...body} />
  ) : (
    <Root
      open={open}
      onOpenChange={(next) => {
        if (!next) body.onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent data-variant="palette" className="palette">
        <DialogTitle className="visually-hidden">{body.label}</DialogTitle>
        <Body {...body} />
      </DialogContent>
    </Root>
  )
