import { useId, useState, type KeyboardEvent } from 'react'
import { MOTION } from '../lib/motion'
import { AutoHeight } from './AutoHeight'
import { Icon, type IconName } from './Icon'
import { Kbd } from './Kbd'
import { useLinger } from './useLinger'
import { useModal } from './useModal'

export type PaletteItem = {
  id: string
  group: string
  label: string
  detail?: string
  icon: IconName
  onSelect: () => void
}

export type PaletteProps = {
  open: boolean
  onClose: () => void
  label: string
  placeholder: string
  query: string
  onQuery: (q: string) => void
  items: PaletteItem[]
  emptyText: string
}

export const Palette = ({
  open,
  onClose,
  label,
  placeholder,
  query,
  onQuery,
  items,
  emptyText,
}: PaletteProps) => {
  const ref = useModal(open)
  const shown = useLinger(open, MOTION.out)
  const uid = useId()
  const [active, setActive] = useState(0)
  const index = Math.min(active, items.length - 1)
  const current = items[index]

  const move = (to: number) => {
    const next = Math.max(0, Math.min(items.length - 1, to))
    setActive(next)
    const item = items[next]
    if (item) document.getElementById(`${uid}-${item.id}`)?.scrollIntoView({ block: 'nearest' })
  }
  const run = (item: PaletteItem) => {
    onClose()
    item.onSelect()
  }
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      move(index + 1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      move(index - 1)
    } else if (e.key === 'Enter' && current) {
      e.preventDefault()
      run(current)
    }
  }

  return (
    <dialog
      ref={ref}
      className="palette"
      aria-label={label}
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      {shown ? (
        <AutoHeight>
          <div className="palette-box">
            <label className="palette-field">
              <Icon name="search" />
              <span className="visually-hidden">{label}</span>
              <input
                autoFocus
                type="text"
                role="combobox"
                aria-expanded
                aria-controls={`${uid}-list`}
                aria-activedescendant={current ? `${uid}-${current.id}` : undefined}
                autoComplete="off"
                spellCheck={false}
                placeholder={placeholder}
                value={query}
                onChange={(e) => {
                  onQuery(e.target.value)
                  setActive(0)
                }}
                onKeyDown={onKey}
              />
              <Kbd>Esc</Kbd>
            </label>
            <ul className="palette-list" role="listbox" id={`${uid}-list`} aria-label={label}>
              {items.length === 0 ? (
                <li className="palette-empty" role="presentation">
                  {emptyText}
                </li>
              ) : (
                items.map((item, i) => (
                  <li key={item.id} role="presentation">
                    {item.group !== items[i - 1]?.group ? (
                      <p className="palette-group">{item.group}</p>
                    ) : null}
                    <div
                      id={`${uid}-${item.id}`}
                      role="option"
                      aria-selected={i === index}
                      className={i === index ? 'palette-item is-active' : 'palette-item'}
                      onMouseDown={(e) => e.preventDefault()}
                      onMouseMove={() => setActive(i)}
                      onClick={() => run(item)}
                    >
                      <Icon name={item.icon} />
                      <span className="palette-label">{item.label}</span>
                      {item.detail ? <span className="palette-detail mono">{item.detail}</span> : null}
                    </div>
                  </li>
                ))
              )}
            </ul>
            <footer className="palette-foot">
              <span>
                <Kbd>↑</Kbd> <Kbd>↓</Kbd> move
              </span>
              <span>
                <Kbd>Enter</Kbd> open
              </span>
            </footer>
          </div>
        </AutoHeight>
      ) : null}
    </dialog>
  )
}
