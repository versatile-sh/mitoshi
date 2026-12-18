import { useState } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { ranges, rangeLabel } from '../../app/range'
import { refreshIntervals, refreshLabel } from '../../app/refresh'
import { readStored, writeStored } from '../../app/persist'
import { STORAGE, toggleTheme, type Theme } from '../../app/uiSlice'
import { bytes, clock, duration, pct, usd } from '../../lib/format'
import {
  DURATION_FORMATS,
  NUMBER_LOCALES,
  resetPrefs,
  setPref,
  usePrefs,
  type Density,
  type DurationFormat,
} from '../../lib/prefs'
import { Button, Cell, Segmented } from '../../ui'
import { ConfigPanels } from './ConfigPanels'

type ThemeMode = Theme | 'system'

const storedMode = (): ThemeMode => {
  const t = readStored(STORAGE.theme)
  return t === 'light' || t === 'dark' ? t : 'system'
}

const zones = (): string[] => {
  const list = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  return ['local', 'UTC', ...list.filter((z) => z !== 'UTC')]
}

const durationLabel: Record<DurationFormat, string> = { short: '1h 02m', clock: '1:02:05', seconds: '3725s' }

const Row = ({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) => (
  <div className="st-row">
    <div className="st-row-text">
      <span className="field-label">{label}</span>
      {hint ? <span className="field-hint muted">{hint}</span> : null}
    </div>
    <div className="st-row-control">{children}</div>
  </div>
)

const Appearance = () => {
  const dispatch = useAppDispatch()
  const current = useAppSelector((s) => s.ui.theme)
  const prefs = usePrefs()
  const [mode, setMode] = useState<ThemeMode>(storedMode)
  const chooseTheme = (next: ThemeMode) => {
    setMode(next)
    const target: Theme =
      next === 'system' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : next
    if (target !== current) dispatch(toggleTheme())
    if (next === 'system') setTimeout(() => writeStored(STORAGE.theme, null), 0)
    else writeStored(STORAGE.theme, next)
  }
  return (
    <Cell title="Appearance" info="Kept in this browser only.">
      <div className="st-stack">
        <Row label="Theme" hint="System follows your operating system when the page loads.">
          <Segmented
            label="Theme"
            value={mode}
            options={[
              { value: 'light', label: 'Light' },
              { value: 'dark', label: 'Dark' },
              { value: 'system', label: 'System' },
            ]}
            onChange={chooseTheme}
          />
        </Row>
        <Row label="Density" hint="Compact tightens rows, controls and card padding.">
          <Segmented<Density>
            label="Density"
            value={prefs.density}
            options={[
              { value: 'comfortable', label: 'Comfortable' },
              { value: 'compact', label: 'Compact' },
            ]}
            onChange={(v) => setPref('density', v)}
          />
        </Row>
      </div>
    </Cell>
  )
}

const Formats = () => {
  const prefs = usePrefs()
  const now = new Date().toISOString()
  return (
    <Cell
      title="Time and numbers"
      info="How times, durations and numbers read on every page. Pages you open next use them at once."
    >
      <div className="st-stack">
        <Row label="Time zone" hint="Used for clock times and custom ranges.">
          <select
            className="field-input"
            aria-label="Time zone"
            value={prefs.timezone}
            onChange={(e) => setPref('timezone', e.target.value)}
          >
            {zones().map((z) => (
              <option key={z} value={z}>
                {z === 'local' ? 'Browser local time' : z}
              </option>
            ))}
          </select>
        </Row>
        <Row label="Numbers" hint="Decimal and group separators.">
          <select
            className="field-input"
            aria-label="Number format"
            value={prefs.numberLocale}
            onChange={(e) => setPref('numberLocale', e.target.value)}
          >
            {NUMBER_LOCALES.map((l) => (
              <option key={l} value={l}>
                {l === 'auto' ? 'Default' : l}
              </option>
            ))}
          </select>
        </Row>
        <Row label="Durations">
          <Segmented<DurationFormat>
            label="Duration format"
            value={prefs.durationFormat}
            options={DURATION_FORMATS.map((f) => ({ value: f, label: durationLabel[f] }))}
            onChange={(v) => setPref('durationFormat', v)}
          />
        </Row>
        <Row label="Default time range" hint="When the URL names no range.">
          <select
            className="field-input"
            aria-label="Default time range"
            value={prefs.range ?? ''}
            onChange={(e) => setPref('range', e.target.value === '' ? null : e.target.value)}
          >
            <option value="">Last 24 hours (built in)</option>
            {ranges.map((r) => (
              <option key={r} value={r}>
                {rangeLabel[r]}
              </option>
            ))}
          </select>
        </Row>
        <Row label="Default refresh" hint="When the URL names no refresh interval.">
          <select
            className="field-input"
            aria-label="Default refresh"
            value={prefs.refresh ?? ''}
            onChange={(e) => setPref('refresh', e.target.value === '' ? null : e.target.value)}
          >
            <option value="">Each page decides</option>
            {refreshIntervals.map((r) => (
              <option key={r} value={r}>
                {refreshLabel[r]}
              </option>
            ))}
          </select>
        </Row>
        <p className="st-preview mono" aria-label="Preview">
          {clock(now)} · {duration(3725)} · {pct(12.5, 1)} · {bytes(5_400_000_000)} · {usd(1234.5)}
        </p>
        <div className="st-actions">
          <Button variant="ghost" icon="refresh" onClick={resetPrefs}>
            Reset display preferences
          </Button>
        </div>
      </div>
    </Cell>
  )
}

export const DisplayTab = () => (
  <div className="st-cols">
    <div className="st-stack">
      <Appearance />
      <Formats />
    </div>
    <ConfigPanels />
  </div>
)
