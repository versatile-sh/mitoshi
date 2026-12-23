import {
  createContext,
  memo,
  startTransition,
  useContext,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type KeyboardEvent,
  type ReactNode,
  type SyntheticEvent,
} from 'react'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
  createCommandController,
  type CommandProps,
} from '@ui-sdk/react/command'
import { Dialog as Root, DialogBackdrop, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import { Popover as FloatingRoot, PopoverContent } from '@ui-sdk/react/popover'
import { addressOf } from '../../app/address'
import { marksOf, readQuery, type Query, type Range } from '../../lib/match'
import { DONE_MS, pause, why } from '../answer'
import { Icon } from '../Icon'
import { Kbd } from '../Kbd'
import type { PaletteItem, PalettePlacement, PaletteProps } from '../Palette'
import { FIRST_ROWS, isFar, piecesOf, rowsOf, type Place } from '../paletteRows'
import { useKept } from '../useKept'
import './sdk.css'

export type { PaletteItem, PalettePlacement, PaletteProps }

type BodyProps = Omit<PaletteProps, 'open' | 'placement'>

/** What is typed and what was typed before it, as the list on screen shows them. */
type Turn = { now: Query; was: Query }

type Told = { id: string; text: string; failed: boolean }

const NOTHING = readQuery('')

const Typed = createContext<Turn>({ now: NOTHING, was: NOTHING })

const inPlace = ({ index, heads }: Place) => ({ ['--at' as string]: index, ['--heads' as string]: heads })

const Marked = ({ text, now, was }: { text: string; now: Range[]; was: Range[] }): ReactNode =>
  now.length + was.length === 0
    ? text
    : piecesOf(text, now, was).map(({ key, text: piece, line }) => {
        if (line === 'none')
          return isFar(now) ? (
            <span key={key} data-slot="palette-between">
              {piece}
            </span>
          ) : (
            piece
          )
        const Letters = line === 'shrinks' ? 'span' : 'mark'
        return (
          <Letters key={key} data-slot="palette-match" data-line={line}>
            <i />
            {piece}
          </Letters>
        )
      })

const Face = ({ item, told }: { item: PaletteItem; told: Told | undefined }) => {
  const turn = useContext(Typed)
  const now = marksOf(turn.now, item)
  const was = marksOf(turn.was, item)
  const text = (of: 'label' | 'detail' | 'kind') => (
    <Marked text={item[of] ?? ''} now={now[of]} was={was[of]} />
  )
  return (
    <>
      <span data-slot="palette-icon">
        {told ? <Icon name={told.failed ? 'alert' : 'check'} /> : (item.mark ?? <Icon name={item.icon} />)}
      </span>
      <span
        data-slot="palette-label"
        data-alone={item.detail && !told ? undefined : ''}
        data-far={isFar(now.label) && !told ? '' : undefined}
      >
        {told ? told.text : text('label')}
      </span>
      {item.detail && !told ? (
        <span data-slot="palette-detail" data-far={isFar(now.detail) ? '' : undefined}>
          {text('detail')}
        </span>
      ) : null}
      {item.kind ? <span data-slot="palette-kind">{text('kind')}</span> : null}
    </>
  )
}

const RowLink = ({ to, className = '', ...rest }: ComponentProps<'a'> & { to: string }) => {
  const complete = (e: SyntheticEvent<HTMLAnchorElement>): void =>
    e.currentTarget.setAttribute('href', addressOf(to))
  return (
    <a
      {...rest}
      href={to}
      className={`route-link ${className}`.trim()}
      tabIndex={-1}
      draggable={false}
      onPointerDownCapture={complete}
      onContextMenuCapture={complete}
    />
  )
}

type RowProps = Place & { item: PaletteItem; told: Told | undefined }

const Row = memo(({ item, index, heads, told }: RowProps) => (
  <CommandItem
    value={item.id}
    label={item.label}
    index={index}
    style={inPlace({ index, heads })}
    {...(item.disabled ? { disabled: true } : {})}
    {...(item.to === undefined ? {} : { render: <RowLink to={item.to} /> })}
  >
    <Face item={item} told={told} />
  </CommandItem>
))
Row.displayName = 'PaletteRow'

const Key = ({ keys, children }: { keys: readonly string[]; children: string }) => (
  <span data-slot="palette-key">
    {keys.map((key) => (
      <Kbd key={key}>{key}</Kbd>
    ))}
    {children}
  </span>
)

const isMoved = (event: Event | undefined): boolean =>
  !(event instanceof PointerEvent) || event.movementX !== 0 || event.movementY !== 0

const opensApart = (event: Event | undefined): boolean =>
  event instanceof MouseEvent && (event.ctrlKey || event.metaKey || event.shiftKey)

const HEAD = '[data-slot="palette-head"]'
const AHEAD = 4

const heightIn = (list: Element, selector: string): number =>
  list.querySelector<HTMLElement>(selector)?.offsetHeight ?? 0

const canChoose = (item: PaletteItem): boolean => !item.disabled

/** Whether a result leads to something of the app that has actions of its own. */
const hasActions = (item: PaletteItem | undefined): item is PaletteItem & { to: string } =>
  item?.to?.startsWith('/') ?? false

const Body = ({
  onClose,
  label,
  placeholder,
  find,
  onGo,
  emptyText,
  typed: before,
  onMenu,
  onItemKey,
}: BodyProps) => {
  const [command] = useState(() => createCommandController())
  const [early] = useState(() => before?.() ?? '')
  const [text, setText] = useState(early)
  const asked = useMemo(() => readQuery(text), [text])
  const [turn, setTurn] = useState<Turn>({ now: asked, was: asked })
  if (turn.now !== asked) setTurn({ now: asked, was: turn.now })
  const found = useMemo(() => find(text), [find, text])
  const [still, setStill] = useState<readonly PaletteItem[] | null>(null)
  const items = still ?? found
  const { rows, heads } = useMemo(() => rowsOf(items), [items])
  const data = useMemo(
    () => items.map((i) => ({ value: i.id, label: i.label, disabled: i.disabled === true })),
    [items],
  )
  const [picked, setPicked] = useState<{ among: Query; id: string } | null>(null)
  const [told, setTold] = useState<Told | null>(null)
  const [moved, setMoved] = useState<Query | null>(null)
  const drawn = moved === asked ? rows : rows.filter((r) => r.index < FIRST_ROWS)
  const typed = useRef(early)
  const field = useRef<HTMLInputElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const more = useRef<HTMLButtonElement>(null)
  const kept = picked?.among === asked ? items.find((i) => i.id === picked.id) : undefined
  const marked = kept ?? items.find(canChoose)
  const place = rows.find((r) => r.item === marked)

  useLayoutEffect(
    function takeWhatCameWhileItWasDrawn() {
      const all = before?.() ?? early
      if (typed.current === early && all !== early) command.setQuery(all)
    },
    [before, command, early],
  )

  const reveal = (id: string): void => {
    const row = rows.find((r) => r.item.id === id)
    if (!row || !box.current || !list.current) return
    if (row.index + AHEAD >= FIRST_ROWS) setMoved(asked)
    const { scrollTop, clientHeight } = box.current
    const size = heightIn(list.current, '[role="option"]')
    const head = heightIn(list.current, HEAD)
    const top = row.index * size + row.heads * head
    const first = heads.some((h) => h.index === row.index) ? top - head : top
    const lowest = top + size + 2 * list.current.offsetTop - clientHeight
    if (first < scrollTop) box.current.scrollTop = first
    else if (lowest > scrollTop) box.current.scrollTop = lowest
  }

  const pick = (id: string): void => {
    setPicked({ among: asked, id })
    reveal(id)
  }

  const onType = (next: string): void => {
    const same = readQuery(next).whole === readQuery(typed.current).whole
    typed.current = next
    if (same) return
    if (box.current) box.current.scrollTop = 0
    startTransition(() => {
      setTold(null)
      setStill(null)
      setText(next)
    })
  }

  const current = (): PaletteItem | undefined =>
    readQuery(typed.current).whole === asked.whole ? marked : find(typed.current).find(canChoose)

  const wait = async (item: PaletteItem, work: Promise<void>): Promise<void> => {
    const { id, done } = item
    setStill(items.includes(item) ? items : find(typed.current))
    try {
      await work
      if (done) {
        setTold({ id, text: done, failed: false })
        await pause(DONE_MS)
      }
      if (box.current) onClose()
    } catch (error) {
      setTold({ id, text: why(error), failed: true })
    }
  }

  const choose = (item: PaletteItem | undefined, apart = false): void => {
    if (!item || item.disabled) return
    const work = item.work?.()
    if (work) {
      void wait(item, work)
      return
    }
    onClose()
    if (apart && item.to !== undefined) window.open(addressOf(item.to), '_blank', 'noopener')
    else if (item.onSelect) item.onSelect()
    else if (item.to !== undefined) onGo(item.to)
  }

  const openMenu = (): void => {
    if (more.current && field.current) onMenu?.(more.current, field.current)
  }

  const onKey = (e: KeyboardEvent<HTMLInputElement>): void => {
    if (e.nativeEvent.isComposing) return
    onItemKey?.(e, marked)
    if (e.defaultPrevented) return
    const plain = !e.shiftKey && !e.altKey && !e.ctrlKey && !e.metaKey
    const act = (() => {
      switch (e.key) {
        case 'Enter':
          return () => choose(current(), e.ctrlKey || e.metaKey)
        case 'Escape':
          return onClose
        case 'Tab':
          return openMenu
        case 'Home':
        case 'End': {
          const all = items.filter(canChoose)
          const to = e.key === 'Home' ? all[0] : all.at(-1)
          return plain && to ? () => pick(to.id) : null
        }
        default:
          return null
      }
    })()
    if (!act) return
    e.preventDefault()
    act()
  }

  const onValue: CommandProps['onValueChange'] = (id, { reason, event }) => {
    if (id === null) return
    if (reason === 'list-navigation') pick(id)
    else if (reason === 'item-hover' && isMoved(event)) setPicked({ among: asked, id })
  }

  return (
    <Command
      controller={command}
      items={data}
      filter={false}
      defaultQuery={early}
      value={marked?.id ?? null}
      onValueChange={onValue}
      onQueryChange={onType}
      onAction={(id, { event }) => {
        const item = items.find((i) => i.id === id)
        if (item?.to !== undefined && opensApart(event)) return
        event?.preventDefault()
        choose(item)
      }}
    >
      <div data-slot="palette-field">
        <Icon name="search" />
        <CommandInput
          ref={field}
          aria-label={label}
          placeholder={placeholder}
          autoComplete="off"
          spellCheck={false}
          enterKeyHint="go"
          onKeyDown={onKey}
        />
        <button type="button" data-slot="palette-close" aria-label="Close" onClick={onClose}>
          <Kbd>Esc</Kbd>
          <Icon name="x" />
        </button>
      </div>
      <div
        ref={box}
        data-slot="palette-results"
        data-typed={asked.whole === '' ? undefined : ''}
        onScroll={(e) => {
          if (e.currentTarget.scrollTop > 0) setMoved(asked)
        }}
      >
        <Typed value={turn}>
          <CommandList
            ref={list}
            aria-label={label}
            style={inPlace({ index: items.length, heads: heads.length })}
          >
            {heads.map((h) => (
              <span key={h.text} data-slot="palette-head" aria-hidden style={inPlace(h)}>
                {h.text}
              </span>
            ))}
            {drawn.map((row) => (
              <Row key={row.item.id} {...row} told={told?.id === row.item.id ? told : undefined} />
            ))}
          </CommandList>
        </Typed>
        {onMenu && place && hasActions(marked) ? (
          <button
            ref={more}
            type="button"
            tabIndex={-1}
            data-slot="palette-more"
            data-context={marked.to}
            aria-label={`Actions of ${marked.label}`}
            style={inPlace(place)}
            onPointerDown={(e) => e.preventDefault()}
            onClick={openMenu}
          >
            <Icon name="more" />
          </button>
        ) : null}
        <CommandEmpty>{emptyText(text)}</CommandEmpty>
      </div>
      <footer data-slot="palette-foot">
        <Key keys={['Up', 'Down']}>move</Key>
        <Key keys={['Enter']}>open</Key>
        {onMenu ? (
          <>
            <Key keys={['Ctrl', 'Enter']}>new tab</Key>
            <Key keys={['Tab']}>actions</Key>
          </>
        ) : null}
      </footer>
      <span className="visually-hidden" role="status">
        {told?.text}
      </span>
    </Command>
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

export const Palette = ({ open, placement, ...rest }: PaletteProps) => {
  const body = useKept(open, rest)
  return placement ? (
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
}
