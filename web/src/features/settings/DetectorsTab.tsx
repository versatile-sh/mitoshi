import { useState } from 'react'
import { pendingPoll } from '../../api/api'
import { useAppDispatch } from '../../app/hooks'
import { plural } from '../../lib/format'
import { Switch } from '../../ui'
import { refreshAlerting, useAlertEffectQuery } from '../alerting/api'
import { categoryLabel } from '../alerting/derive'
import { effectText } from '../alerting/effect'
import { TriedBox } from '../alerting/TriedRuns'
import { categories, type Effect } from '../alerting/types'
import { useTried } from '../alerting/useTried'
import { AskRow } from './AskFirst'
import { informsOnly, shownThresholds, type DetectorRow, type SettingsDoc } from './model'
import { OpenRow } from './OpenRow'
import { SaveBar } from './SaveBar'
import { useSettingAt } from './settingAnchor'
import { Group, Sheet } from './Sheet'
import { useSwitches } from './switches'
import { useThresholdDrafts, type DetectorPatch } from './thresholdDrafts'
import { NothingToSet, ThresholdRow } from './ThresholdRow'
import { useChange, useSave } from './useSave'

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
export const resetPatch = (rows: readonly DetectorRow[]): DetectorPatch =>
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

type TriedProps = {
  d: DetectorRow
  change: Record<string, number | null> | undefined
  wrong: boolean
}

const Tried = ({ d, change, wrong }: TriedProps) => {
  const trying = useTried(d.id, change ? { detector: d.id, thresholds: change } : null, { wrong })
  return (
    <div className="st-row">
      <div className="st-text">
        <span className="st-name">On the last runs</span>
        <span className="st-help">
          {change
            ? 'With the numbers below, before you save them.'
            : shownThresholds(d).length > 0
              ? 'With the numbers in force.'
              : 'What it finds in them.'}
        </span>
      </div>
      <div className="st-fact">
        {informsOnly(d, change) ? (
          'It informs on every run and never raises a finding.'
        ) : (
          <TriedBox {...trying} />
        )}
      </div>
    </div>
  )
}

const asideOf = (d: DetectorRow, on: boolean, effect: Effect | undefined, waiting: number): string => {
  const said = !on
    ? 'Off'
    : informsOnly(d)
      ? 'Informs only'
      : effect && effect.runs.length > 0
        ? effectText(effect.detectors[d.id])
        : ''
  return [waiting > 0 ? 'Not saved' : isCustom(d) ? 'Changed' : '', said].filter(Boolean).join('. ')
}

const ResetAll = ({ changed, onReset }: { changed: number; onReset: () => Promise<string> }) => (
  <AskRow
    id="reset-detectors"
    label="Every detector at once"
    help="Switches all of them on and puts every number back to its default."
    act="Reset to defaults"
    sure="Reset all"
    doing="Resetting"
    off={changed === 0}
    rest={changed === 0 ? 'They all are as they came.' : `${plural(changed, 'detector')} changed`}
    warns="What you changed is lost."
    onDo={onReset}
  />
)

/** Every detector in words with its switch, which works at once, and inside each its numbers and what they say about the last runs, which wait for Save. */
export const DetectorsTab = ({ doc }: { doc: SettingsDoc }) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const numbers = useThresholdDrafts(doc.detectors, saver)
  const at = useSettingAt()?.split('.')[0]
  const [seen, setSeen] = useState<string | undefined>(undefined)
  const [open, setOpen] = useState<readonly string[]>([])
  const [pending, setPending] = useState(0)
  const { data: effect } = useAlertEffectQuery(undefined, pendingPoll(pending))
  const left = effect?.pending ?? 0
  if (left !== pending) setPending(left)
  if (at !== seen) {
    setSeen(at)
    if (at && !open.includes(at)) setOpen([...open, at])
  }
  const locked = doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'
  const changes = numbers.changes(doc.detectors)
  const wrong = numbers.wrong(doc.detectors)
  const change = useChange()
  const apply = async (detectors: DetectorPatch): Promise<string> => {
    const refusal = await change({ detectors })
    if (refusal === '') void refreshAlerting(dispatch)
    return refusal
  }
  const switches = useSwitches(async (id, enabled) => apply({ [id]: { enabled } }))
  const save = async () => {
    if (changes === 0 || wrong > 0) return
    const done = numbers.send(doc.detectors)
    if (!(await saver.save({ detectors: numbers.patch }))) return
    done()
    void refreshAlerting(dispatch)
  }
  const reset = async () => {
    const refusal = await apply(resetPatch(doc.detectors))
    if (refusal === '') numbers.forget(doc.detectors)
    return refusal
  }
  const disabled = locked !== ''
  return (
    <Sheet
      tab="detectors"
      locked={locked}
      onSave={() => void save()}
      foot={
        <SaveBar
          changes={changes}
          wrong={wrong}
          saving={saver.saving}
          saved={saver.notice}
          rest="A switch applies at once, a number waits for Save"
          problem={saver.problem}
          onDiscard={() => {
            saver.touch(...Object.keys(saver.errors))
            numbers.forget(doc.detectors)
          }}
        />
      }
    >
      {detectorGroups(doc.detectors).map((g) => (
        <Group key={g.title} title={g.title}>
          {g.rows.map((d) => {
            const { on, refusal } = switches.at(d.id, d.enabled)
            const errors = numbers.errors(d)
            const wrongHere = numbers.wrong([d])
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
                    onChange={(next) => switches.turn(d.id, next)}
                  />
                }
                aside={
                  refusal ? (
                    <span className="field-error" role="alert">
                      {refusal}
                    </span>
                  ) : wrongHere > 0 ? (
                    <span className="st-bad" data-wrong>
                      {plural(wrongHere, 'value')} cannot be saved
                    </span>
                  ) : (
                    asideOf(d, on, effect, numbers.changes([d]))
                  )
                }
              >
                <Tried d={d} change={numbers.patch[d.id]?.thresholds} wrong={wrongHere > 0} />
                {shown.map((t) => (
                  <ThresholdRow
                    key={t.key}
                    of={d.id}
                    t={t}
                    text={numbers.typed(d.id, t)}
                    error={errors[t.key]}
                    disabled={disabled}
                    onText={(text) => numbers.type(d.id, t.key, text)}
                  />
                ))}
                {shown.length === 0 ? <NothingToSet fixed={d.fixed} /> : null}
              </OpenRow>
            )
          })}
        </Group>
      ))}
      <Group title="Start over">
        <ResetAll changed={Object.keys(resetPatch(doc.detectors)).length} onReset={reset} />
      </Group>
    </Sheet>
  )
}
