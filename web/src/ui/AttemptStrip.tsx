import { useEffect, useRef, type KeyboardEvent } from 'react'
import type { Tone } from './Badge'
import { Carry, regionOf } from './Carry'
import { Icon, type IconName } from './Icon'
import { revealInline } from './reveal'
import { tabIds } from './Tabs'
import './media.css'

export type AttemptItem = { value: string; label: string; detail: string; icon: IconName; tone: Tone }

export type AttemptStripProps = {
  label: string
  base: string
  value: string
  attempts: AttemptItem[]
  onChange: (value: string) => void
}

const STEP: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }

/** The attempts of one test in the order they ran, as tabs: each names its result in words and with an icon, and the arrow keys move between them. */
export const AttemptStrip = ({ label, base, value, attempts, onChange }: AttemptStripProps) => {
  const list = useRef<HTMLDivElement>(null)
  useEffect(
    function keepAttemptInStrip() {
      const active = list.current?.querySelector<HTMLElement>('[aria-selected="true"]')
      if (list.current && active) revealInline(list.current, active)
    },
    [value],
  )
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const last = attempts.length - 1
    const at = attempts.findIndex((a) => a.value === value)
    const step = STEP[e.key]
    const to =
      e.key === 'Home'
        ? 0
        : e.key === 'End'
          ? last
          : step === undefined
            ? -1
            : (at + step + last + 1) % (last + 1)
    const next = attempts[to]
    if (!next) return
    e.preventDefault()
    onChange(next.value)
    list.current?.querySelectorAll<HTMLElement>('[role="tab"]')[to]?.focus()
  }
  return (
    <div className="attempts" role="tablist" aria-label={label} ref={list} onKeyDown={onKeyDown}>
      <Carry
        on={value}
        order={attempts.map((a) => a.value)}
        from={list}
        region={(strip) =>
          document.getElementById(tabIds(base, value).panel)?.parentElement ?? regionOf(strip)
        }
      />
      {attempts.map((a) => {
        const on = a.value === value
        const ids = tabIds(base, a.value)
        return (
          <button
            key={a.value}
            type="button"
            role="tab"
            id={ids.tab}
            aria-controls={ids.panel}
            aria-selected={on}
            tabIndex={on ? 0 : -1}
            className="attempt"
            onClick={() => onChange(a.value)}
          >
            <span className={`status-icon tone-${a.tone}`}>
              <Icon name={a.icon} />
            </span>
            <span className="attempt-label">{a.label}</span>
            <span className="attempt-detail">{a.detail}</span>
          </button>
        )
      })}
    </div>
  )
}
