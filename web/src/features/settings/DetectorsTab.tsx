import { useState } from 'react'
import { pendingPoll } from '../../api/api'
import { useAppDispatch } from '../../app/hooks'
import { plural } from '../../lib/format'
import { Button, Switch } from '../../ui'
import { refreshAlerting, useAlertEffectQuery } from '../alerting/api'
import { categoryLabel } from '../alerting/derive'
import { effectText } from '../alerting/effect'
import { DraftBox, EffectBox } from '../alerting/Preview'
import { categories, type Effect } from '../alerting/types'
import { draftStore } from './drafts'
import {
  detectorPatch,
  shownThresholds,
  shownValue,
  thresholdError,
  thresholdText,
  type DetectorDraft,
  type DetectorRow,
  type SettingsDoc,
  type SettingsPatch,
  type Threshold,
} from './model'
import { OpenRow } from './OpenRow'
import { SaveBar } from './SaveBar'
import { NumberBox, Setting, Standing } from './Setting'
import { useSettingAt } from './settingAnchor'
import { Group, Sheet } from './Sheet'
import { useSave } from './useSave'

type Drafts = Record<string, DetectorDraft>
type Patch = NonNullable<SettingsPatch['detectors']>

const drafts = draftStore<Drafts>({})

const OTHER = 'Other'

const isCustom = (d: DetectorRow): boolean => d.thresholds.some((t) => t.custom)

/** The detectors under the name of their category, in the order of the categories; one the page does not know goes last. */
export const detectorGroups = (rows: readonly DetectorRow[]): { title: string; rows: DetectorRow[] }[] => {
  const known = categories.map((c) => ({
    title: categoryLabel[c],
    rows: rows.filter((d) => d.category === c),
  }))
  const rest = rows.filter((d) => !categories.some((c) => c === d.category))
  return [...known, { title: OTHER, rows: rest }].filter((g) => g.rows.length > 0)
}

/** The change that puts every detector back on and every threshold to its default; empty when they all are. */
export const resetPatch = (rows: readonly DetectorRow[]): Patch =>
  Object.fromEntries(
    rows
      .filter((d) => !d.enabled || isCustom(d))
      .map((d) => [
        d.id,
        {
          enabled: true,
          thresholds: Object.fromEntries(d.thresholds.filter((t) => t.custom).map((t) => [t.key, null])),
        },
      ]),
  )

const ThresholdRow = ({
  d,
  t,
  text,
  error,
  disabled,
  onText,
}: {
  d: DetectorRow
  t: Threshold
  text: string | undefined
  error: string | undefined
  disabled: boolean
  onText: (text: string | undefined) => void
}) => {
  const { unit, range } = thresholdText(t)
  const saved = shownValue(t, t.value)
  const standard = shownValue(t, t.default)
  const shown = text ?? saved
  const moved = text !== undefined && (text.trim() === '' ? standard : text.trim()) !== saved
  const box = `number-${d.id}-${t.key}`
  return (
    <Setting
      id={`${d.id}.${t.key}`}
      label={t.label}
      help={t.help}
      htmlFor={box}
      aside={
        <Standing
          error={error}
          was={moved ? saved : undefined}
          facts={`Default ${standard}, usual ${range}`}
          custom={t.custom}
          disabled={disabled}
          onReset={() => onText(moved ? undefined : '')}
        />
      }
    >
      <NumberBox
        id={box}
        value={shown}
        unit={unit}
        step={t.integer ? 1 : 'any'}
        invalid={Boolean(error)}
        disabled={disabled}
        onChange={onText}
      />
    </Setting>
  )
}

const hasBudget = (d: DetectorRow, change: Record<string, number | null> | undefined): boolean =>
  (change !== undefined && 'budget_usd' in change) ||
  d.thresholds.some((t) => t.key === 'budget_usd' && t.value > 0)

const Tried = ({
  d,
  effect,
  change,
}: {
  d: DetectorRow
  effect: Effect | undefined
  change: Record<string, number | null> | undefined
}) => (
  <div className="st-row">
    <div className="st-text">
      <span className="st-name">On the last runs</span>
      <span className="st-help">
        {change ? 'With the numbers below, before you save them.' : 'With the numbers in force.'}
      </span>
    </div>
    <div className="st-fact">
      {d.describes && !hasBudget(d, change) ? (
        'It informs on every run and never raises a finding.'
      ) : change ? (
        <DraftBox draft={{ detector: d.id, thresholds: change }} />
      ) : effect ? (
        <EffectBox effect={effect} counts={effect.detectors[d.id]} />
      ) : null}
    </div>
  </div>
)

const asideOf = (d: DetectorRow, on: boolean, effect: Effect | undefined, waiting: number): string => {
  const said = !on
    ? 'Off'
    : d.describes && !hasBudget(d, undefined)
      ? 'Informs only'
      : effect && effect.runs.length > 0
        ? effectText(effect.detectors[d.id])
        : ''
  return [waiting > 0 ? 'Not saved' : isCustom(d) ? 'Changed' : '', said].filter(Boolean).join('. ')
}

const ResetAll = ({ disabled, onReset }: { disabled: boolean; onReset: () => void }) => {
  const [asking, setAsking] = useState(false)
  return (
    <Setting
      id="reset-detectors"
      label="Every detector at once"
      help="Switches all of them on and puts every number back to its default."
      aside={disabled ? 'They all are as they came.' : asking ? 'What you changed is lost.' : ''}
    >
      {asking ? (
        <>
          <Button
            onClick={() => {
              setAsking(false)
              onReset()
            }}
          >
            Reset all
          </Button>
          <Button variant="ghost" onClick={() => setAsking(false)}>
            Keep
          </Button>
        </>
      ) : (
        <Button disabled={disabled} onClick={() => setAsking(true)}>
          Reset to defaults
        </Button>
      )}
    </Setting>
  )
}

/** Every detector in words with its switch, which works at once, and inside each its numbers and what they say about the last runs, which wait for Save. */
export const DetectorsTab = ({ doc }: { doc: SettingsDoc }) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const typed = drafts.use()
  const at = useSettingAt()?.split('.')[0]
  const [seen, setSeen] = useState<string | undefined>(undefined)
  const [open, setOpen] = useState<readonly string[]>([])
  const [flip, setFlip] = useState<{ id: string; on: boolean } | null>(null)
  const [pending, setPending] = useState(0)
  const { data: effect } = useAlertEffectQuery(undefined, pendingPoll(pending))
  const left = effect?.pending ?? 0
  if (left !== pending) setPending(left)
  if (at !== seen) {
    setSeen(at)
    if (at && !open.includes(at)) setOpen([...open, at])
  }
  const locked = doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'
  const patch = detectorPatch(doc, typed)
  const changesOf = (id: string): number => Object.keys(patch[id]?.thresholds ?? {}).length
  const errorsOf = (d: DetectorRow): Record<string, string> =>
    Object.fromEntries(
      d.thresholds.flatMap((t) => {
        const text = typed[d.id]?.thresholds[t.key]
        const error =
          (text === undefined ? '' : thresholdError(t, text)) ||
          saver.errors[`detectors.${d.id}.thresholds.${t.key}`]
        return error ? [[t.key, error]] : []
      }),
    )
  const changes = doc.detectors.reduce((n, d) => n + changesOf(d.id), 0)
  const wrongOf = (d: DetectorRow): number => Object.keys(errorsOf(d)).length
  const wrong = doc.detectors.reduce((n, d) => n + wrongOf(d), 0)
  const type = (id: string, key: string, text: string | undefined) => {
    saver.touch(`detectors.${id}.thresholds.${key}`)
    drafts.edit((all) => {
      const { [key]: _, ...rest } = all[id]?.thresholds ?? {}
      return { ...all, [id]: { thresholds: text === undefined ? rest : { ...rest, [key]: text } } }
    })
  }
  const send = async (detectors: Patch): Promise<boolean> => {
    const ok = await saver.save({ detectors })
    if (ok) void refreshAlerting(dispatch)
    return ok
  }
  const toggle = async (id: string, on: boolean) => {
    setFlip({ id, on })
    await send({ [id]: { enabled: on } })
    setFlip(null)
  }
  const save = async () => {
    if (changes > 0 && wrong === 0 && (await send(patch))) drafts.clear()
  }
  const reset = async () => {
    if (await send(resetPatch(doc.detectors))) drafts.clear()
  }
  const disabled = locked !== '' || saver.saving
  return (
    <Sheet
      tab="detectors"
      locked={locked}
      onSave={() => void save()}
      foot={
        <SaveBar
          changes={changes}
          wrong={wrong}
          saving={saver.saving && flip === null}
          saved={saver.notice}
          rest="A switch applies at once, a number waits for Save"
          {...(saver.problem ? { problem: saver.problem.detail || saver.problem.title } : {})}
          onDiscard={() => {
            saver.touch(...Object.keys(saver.errors))
            drafts.clear()
          }}
        />
      }
    >
      {detectorGroups(doc.detectors).map((g) => (
        <Group key={g.title} title={g.title}>
          {g.rows.map((d) => {
            const on = flip?.id === d.id ? flip.on : d.enabled
            const errors = errorsOf(d)
            const shown = shownThresholds(d)
            return (
              <OpenRow
                key={d.id}
                id={d.id}
                label={d.name}
                code={d.id}
                help={d.summary}
                open={open.includes(d.id)}
                onToggle={() =>
                  setOpen((ids) => (ids.includes(d.id) ? ids.filter((x) => x !== d.id) : [...ids, d.id]))
                }
                control={
                  <Switch
                    label={`${d.name} on`}
                    hideLabel
                    checked={on}
                    disabled={disabled}
                    onChange={(next) => void toggle(d.id, next)}
                  />
                }
                aside={
                  wrongOf(d) > 0 ? (
                    <span className="st-bad" data-wrong>
                      {plural(wrongOf(d), 'value')} cannot be saved
                    </span>
                  ) : (
                    asideOf(d, on, effect, changesOf(d.id))
                  )
                }
              >
                <Tried d={d} effect={effect} change={patch[d.id]?.thresholds} />
                {shown.map((t) => (
                  <ThresholdRow
                    key={t.key}
                    d={d}
                    t={t}
                    text={typed[d.id]?.thresholds[t.key]}
                    error={errors[t.key]}
                    disabled={disabled}
                    onText={(text) => type(d.id, t.key, text)}
                  />
                ))}
                {shown.length === 0 ? (
                  <p className="st-row muted">It has no number to set: a failure is a failure.</p>
                ) : null}
              </OpenRow>
            )
          })}
        </Group>
      ))}
      <Group title="Start over">
        <ResetAll
          disabled={Object.keys(resetPatch(doc.detectors)).length === 0}
          onReset={() => void reset()}
        />
      </Group>
    </Sheet>
  )
}
