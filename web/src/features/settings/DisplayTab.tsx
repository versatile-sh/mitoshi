import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { DEFAULT_RANGE, ranges, rangeLabel } from '../../app/range'
import { refreshIntervals, refreshLabel } from '../../app/refresh'
import { setThemePreference, type ThemePreference } from '../../app/uiSlice'
import { clock, plural, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  changedPrefs,
  DURATION_FORMATS,
  NUMBER_LOCALES,
  resetPrefs,
  setPref,
  usePrefs,
  type Density,
  type DurationFormat,
} from '../../lib/prefs'
import { Segmented, Switch } from '../../ui'
import { AskRow } from './AskFirst'
import { Choice } from './Choice'
import { Setting } from './Setting'
import { Group, Sheet } from './Sheet'

const MINUTE_MS = 60_000
const ON_THIS_PAGE = [
  'density',
  'requests',
  'timezone',
  'numberLocale',
  'durationFormat',
  'range',
  'refresh',
] as const
const SAMPLE_USD = 1234.5

const zones = (): string[] => {
  const list = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  return ['local', 'UTC', ...list.filter((z) => z !== 'UTC')]
}

const durationLabel: Record<DurationFormat, string> = { short: '1h 02m', clock: '1:02:05', seconds: '3725s' }

const numberLabel: Record<(typeof NUMBER_LOCALES)[number], string> = {
  auto: 'Default',
  'en-US': 'English (US)',
  'pt-BR': 'Portuguese (Brazil)',
  'de-DE': 'German',
  'fr-FR': 'French',
}

const Appearance = () => {
  const dispatch = useAppDispatch()
  const mode = useAppSelector((s) => s.ui.themePreference)
  const prefs = usePrefs()
  return (
    <Group title="Appearance">
      <Setting id="theme" label="Theme" help="System follows your computer.">
        <Segmented<ThemePreference>
          label="Theme"
          value={mode}
          options={[
            { value: 'light', label: 'Light' },
            { value: 'dark', label: 'Dark' },
            { value: 'system', label: 'System' },
          ]}
          onChange={(next) => dispatch(setThemePreference(next))}
        />
      </Setting>
      <Setting id="density" label="Density" help="Compact puts more rows on the screen.">
        <Segmented<Density>
          label="Density"
          value={prefs.density}
          options={[
            { value: 'comfortable', label: 'Comfortable' },
            { value: 'compact', label: 'Compact' },
          ]}
          onChange={(v) => setPref('density', v)}
        />
      </Setting>
      <Setting
        id="requests"
        label="GitHub requests in the menu"
        help="Shows at the foot of the menu how much of GitHub's hourly limit is left."
        htmlFor="show-requests"
        toggle
      >
        <Switch
          id="show-requests"
          checked={prefs.requests === 'shown'}
          onChange={(on) => setPref('requests', on ? 'shown' : 'hidden')}
        />
      </Setting>
    </Group>
  )
}

const Formats = () => {
  const prefs = usePrefs()
  const now = new Date(useNow(MINUTE_MS)).toISOString()
  return (
    <Group title="Times and numbers">
      <Setting
        id="timezone"
        label="Time zone"
        help="For every time of day and for the dates you choose."
        opens
        aside={<span>Now {clock(now)}</span>}
      >
        <Choice
          label="Time zone"
          searchable
          value={prefs.timezone}
          options={zones().map((z) => ({ value: z, text: z === 'local' ? 'Same as this computer' : z }))}
          onSelect={(v) => setPref('timezone', v)}
        />
      </Setting>
      <Setting
        id="numbers"
        label="Numbers"
        help="Which signs separate decimals and thousands."
        opens
        aside={<span className="mono">{usd(SAMPLE_USD)}</span>}
      >
        <Choice
          label="Number format"
          value={prefs.numberLocale}
          options={NUMBER_LOCALES.map((l) => ({ value: l, text: numberLabel[l] }))}
          onSelect={(v) => setPref('numberLocale', v)}
        />
      </Setting>
      <Setting id="durations" label="Durations" help="How an hour, two minutes and five seconds reads.">
        <Segmented<DurationFormat>
          label="Duration format"
          value={prefs.durationFormat}
          options={DURATION_FORMATS.map((f) => ({ value: f, label: durationLabel[f] }))}
          onChange={(v) => setPref('durationFormat', v)}
        />
      </Setting>
    </Group>
  )
}

const Opening = () => {
  const prefs = usePrefs()
  const changed = changedPrefs(prefs, ON_THIS_PAGE)
  return (
    <Group title="When a page opens" note="A link that names its own range or refresh keeps it.">
      <Setting id="range" label="Time range" help="The period that every page looks at." opens>
        <Choice
          label="Default time range"
          value={prefs.range ?? DEFAULT_RANGE}
          options={ranges.map((r) => ({ value: r, text: rangeLabel[r] }))}
          onSelect={(v) => setPref('range', v === DEFAULT_RANGE ? null : v)}
        />
      </Setting>
      <Setting id="refresh" label="Refresh" help="How often a page reads its data again." opens>
        <Choice
          label="Default refresh"
          value={prefs.refresh ?? ''}
          options={[
            { value: '', text: 'Each page decides' },
            ...refreshIntervals.map((r) => ({ value: r, text: refreshLabel[r] })),
          ]}
          onSelect={(v) => setPref('refresh', v === '' ? null : v)}
        />
      </Setting>
      <AskRow
        id="reset"
        label="Start over"
        help="Puts every choice of this page back as it came, but not the theme."
        act="Reset display"
        sure="Reset now"
        doing="Resetting"
        off={changed === 0}
        rest={changed === 0 ? 'They all are as they came.' : `${plural(changed, 'choice')} changed`}
        mine
        onDo={() => {
          resetPrefs(ON_THIS_PAGE)
          return Promise.resolve('')
        }}
      />
    </Group>
  )
}

/** How Mitoshi looks in this browser; every change applies at once. */
export const DisplayTab = () => (
  <Sheet tab="display">
    <Appearance />
    <Formats />
    <Opening />
  </Sheet>
)
