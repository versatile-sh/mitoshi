import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { ranges, rangeLabel } from '../../app/range'
import { refreshIntervals, refreshLabel } from '../../app/refresh'
import { setThemePreference, type ThemePreference } from '../../app/uiSlice'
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
import { Button, Cell, Picker, Segmented, Switch, type PickerOption } from '../../ui'
import { ConfigPanels } from './ConfigPanels'

const zones = (): string[] => {
  const list = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  return ['local', 'UTC', ...list.filter((z) => z !== 'UTC')]
}

const durationLabel: Record<DurationFormat, string> = { short: '1h 02m', clock: '1:02:05', seconds: '3725s' }

type RowProps = { label: string; hint?: string; opens?: boolean; children: React.ReactNode }

/** A settings row: its name and hint beside its control; with `opens` the whole row is a label, so a click on the text opens the picker. */
export const Row = ({ label, hint, opens, children }: RowProps) => {
  const Tag = opens ? 'label' : 'div'
  return (
    <Tag className="st-row">
      <div className="st-row-text">
        <span className="field-label">{label}</span>
        {hint ? <span className="field-hint muted">{hint}</span> : null}
      </div>
      <div className="st-row-control">{children}</div>
    </Tag>
  )
}

type ChoiceProps = {
  label: string
  options: PickerOption[]
  value: string
  onSelect: (value: string) => void
  searchable?: boolean
}

const Choice = ({ label, options, value, onSelect, searchable }: ChoiceProps) => (
  <Picker
    label={label}
    triggerClassName="st-choice"
    caret
    placement="end"
    value={value}
    options={options}
    searchable={searchable ?? false}
    onSelect={onSelect}
    trigger={<span className="st-choice-text">{options.find((o) => o.value === value)?.text ?? value}</span>}
  />
)

const Appearance = () => {
  const dispatch = useAppDispatch()
  const mode = useAppSelector((s) => s.ui.themePreference)
  const prefs = usePrefs()
  const chooseTheme = (next: ThemePreference) => dispatch(setThemePreference(next))
  return (
    <Cell title="Appearance" info="Kept in this browser only." size="grow">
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
        <Row label="GitHub requests" hint="The foot of the menu shows what is left of GitHub's hourly limit.">
          <Switch
            label="Show GitHub requests in the menu"
            hideLabel
            checked={prefs.requests === 'shown'}
            onChange={(on) => setPref('requests', on ? 'shown' : 'hidden')}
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
      size="grow"
      info="How times, durations and numbers read on every page. Pages you open next use them at once."
    >
      <div className="st-stack">
        <Row label="Time zone" hint="Used for clock times and custom ranges." opens>
          <Choice
            label="Time zone"
            searchable
            value={prefs.timezone}
            options={zones().map((z) => ({ value: z, text: z === 'local' ? 'Browser local time' : z }))}
            onSelect={(v) => setPref('timezone', v)}
          />
        </Row>
        <Row label="Numbers" hint="Decimal and group separators." opens>
          <Choice
            label="Number format"
            value={prefs.numberLocale}
            options={NUMBER_LOCALES.map((l) => ({ value: l, text: l === 'auto' ? 'Default' : l }))}
            onSelect={(v) => setPref('numberLocale', v)}
          />
        </Row>
        <Row label="Durations">
          <Segmented<DurationFormat>
            label="Duration format"
            value={prefs.durationFormat}
            options={DURATION_FORMATS.map((f) => ({ value: f, label: durationLabel[f] }))}
            onChange={(v) => setPref('durationFormat', v)}
          />
        </Row>
        <Row label="Default time range" hint="When the URL names no range." opens>
          <Choice
            label="Default time range"
            value={prefs.range ?? ''}
            options={[
              { value: '', text: 'Last 24 hours (built in)' },
              ...ranges.map((r) => ({ value: r, text: rangeLabel[r] })),
            ]}
            onSelect={(v) => setPref('range', v === '' ? null : v)}
          />
        </Row>
        <Row label="Default refresh" hint="When the URL names no refresh interval." opens>
          <Choice
            label="Default refresh"
            value={prefs.refresh ?? ''}
            options={[
              { value: '', text: 'Each page decides' },
              ...refreshIntervals.map((r) => ({ value: r, text: refreshLabel[r] })),
            ]}
            onSelect={(v) => setPref('refresh', v === '' ? null : v)}
          />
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
  <div className="st-cols fill-grid">
    <Appearance />
    <Formats />
    <ConfigPanels />
  </div>
)
