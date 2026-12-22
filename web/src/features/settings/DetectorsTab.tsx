import { useState } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { pendingPoll } from '../../api/api'
import { Badge, Button, Cell, Field, Input, Switch } from '../../ui'
import { refreshAlerting, useAlertEffectQuery } from '../alerting/api'
import { categoryLabel } from '../alerting/derive'
import { DraftBox, EffectBox } from '../alerting/Preview'
import { categories, type Effect } from '../alerting/types'
import { Feedback } from './Feedback'
import {
  detectorPatch,
  shownThresholds,
  thresholdText,
  type DetectorDraft,
  type DetectorRow,
  type SettingsDoc,
  type SettingsPatch,
  type Threshold,
} from './model'
import { useSave } from './useSave'

type Drafts = Record<string, DetectorDraft>

const isEnabled = (d: DetectorRow, drafts: Drafts): boolean => drafts[d.id]?.enabled ?? d.enabled

const categoryOf = (id: string): string => {
  const known = categories.find((c) => c === id)
  return known ? categoryLabel[known] : ''
}

const customCount = (d: DetectorRow): number => d.thresholds.filter((t) => t.custom).length

const ThresholdInput = ({
  detector,
  t,
  draft,
  error,
  disabled,
  onChange,
}: {
  detector: DetectorRow
  t: Threshold
  draft: string | undefined
  error: string | undefined
  disabled: boolean
  onChange: (text: string) => void
}) => {
  const shown = draft ?? String(t.value)
  const atDefault = draft === undefined ? !t.custom : draft.trim() === '' || Number(draft) === t.default
  const { unit, range } = thresholdText(t)
  return (
    <div className="st-th">
      <Field
        label={unit ? `${t.label}, ${unit}` : t.label}
        error={error}
        hint={
          <>
            {t.help} Usual {range}, default <span className="mono">{t.default}</span>.
          </>
        }
      >
        <Input
          mono
          type="number"
          step={t.integer ? 1 : 'any'}
          value={shown}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          onChange={(e) => onChange(e.target.value)}
        />
      </Field>
      <Button
        variant="ghost"
        icon="refresh"
        aria-label={`Reset ${detector.name}: ${t.label} to its default`}
        disabled={disabled || atDefault}
        onClick={() => onChange('')}
      />
    </div>
  )
}

const Preview = ({
  d,
  effect,
  change,
}: {
  d: DetectorRow
  effect: Effect | undefined
  change: Record<string, number | null> | undefined
}) => {
  if (
    d.describes &&
    !(change && 'budget_usd' in change) &&
    !d.thresholds.some((t) => t.key === 'budget_usd' && t.value > 0)
  )
    return <p className="fx-line muted">Describes every run and flags none.</p>
  if (change) return <DraftBox draft={{ detector: d.id, thresholds: change }} />
  return effect ? <EffectBox effect={effect} counts={effect.detectors[d.id]} /> : null
}

/** Every detector in words, its switch and its numbers with their unit and usual range, and what each says about the last runs before it is saved. */
export const DetectorsTab = ({ doc }: { doc: SettingsDoc }) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const [drafts, setDrafts] = useState<Drafts>({})
  const [confirming, setConfirming] = useState(false)
  const [pending, setPending] = useState(0)
  const { data: effect } = useAlertEffectQuery(undefined, pendingPoll(pending))
  const left = effect?.pending ?? 0
  if (left !== pending) setPending(left)
  const patch = detectorPatch(doc, drafts)
  const dirty = Object.keys(patch).length
  const disabled = !doc.writable || saver.saving

  const edit = (id: string, change: (d: DetectorDraft) => DetectorDraft) =>
    setDrafts((all) => ({ ...all, [id]: change(all[id] ?? { thresholds: {} }) }))

  const send = async (detectors: NonNullable<SettingsPatch['detectors']>) => {
    if (!(await saver.save({ detectors }))) return
    setDrafts({})
    refreshAlerting(dispatch)
  }

  const resetAll = async () => {
    setConfirming(false)
    const detectors: NonNullable<SettingsPatch['detectors']> = {}
    for (const d of doc.detectors) {
      const th: Record<string, number | null> = {}
      for (const t of d.thresholds) if (t.custom) th[t.key] = null
      if (!d.enabled || Object.keys(th).length > 0) detectors[d.id] = { enabled: true, thresholds: th }
    }
    if (Object.keys(detectors).length > 0) await send(detectors)
  }

  const resetOne = (d: DetectorRow) =>
    edit(d.id, (x) => ({
      ...x,
      enabled: true,
      thresholds: Object.fromEntries(d.thresholds.map((t) => [t.key, ''])),
    }))

  const rows = doc.detectors.toSorted(
    (a, b) =>
      Number(shownThresholds(b).length > 0) - Number(shownThresholds(a).length > 0) ||
      categories.findIndex((c) => c === a.category) - categories.findIndex((c) => c === b.category),
  )
  return (
    <div className="st-detectors">
      <Feedback doc={doc} saver={saver} />
      <div className="st-dgrid fill-grid" role="list" aria-label="Detectors">
        {rows.map((d) => (
          <div key={d.id} role="listitem" className="st-dcard">
            <Cell
              title={d.name}
              size="flow"
              reason="A detector card shows every threshold it has; the grid, not the card, scrolls."
              meta={
                <>
                  <span className="muted">{categoryOf(d.category)}</span>{' '}
                  <span className="mono muted">{d.id}</span>
                  {customCount(d) > 0 || drafts[d.id] ? <Badge tone="accent">edited</Badge> : null}
                </>
              }
              actions={
                <Switch
                  label={`${d.name} enabled`}
                  hideLabel
                  checked={isEnabled(d, drafts)}
                  onChange={(on) => !disabled && edit(d.id, (x) => ({ ...x, enabled: on }))}
                />
              }
            >
              <div className="st-stack">
                <p className="st-lede">{d.summary}</p>
                <Preview d={d} effect={effect} change={patch[d.id]?.thresholds} />
                {shownThresholds(d).length > 0 ? (
                  <>
                    <div className="st-ths">
                      {shownThresholds(d).map((t) => (
                        <ThresholdInput
                          key={t.key}
                          detector={d}
                          t={t}
                          draft={drafts[d.id]?.thresholds[t.key]}
                          error={saver.errors[`detectors.${d.id}.thresholds.${t.key}`]}
                          disabled={disabled}
                          onChange={(text) =>
                            edit(d.id, (x) => ({ ...x, thresholds: { ...x.thresholds, [t.key]: text } }))
                          }
                        />
                      ))}
                    </div>
                    <div className="st-actions">
                      <Button variant="ghost" icon="refresh" disabled={disabled} onClick={() => resetOne(d)}>
                        Reset detector
                      </Button>
                    </div>
                  </>
                ) : null}
              </div>
            </Cell>
          </div>
        ))}
      </div>
      <div className="st-bar" role="group" aria-label="Detector changes">
        <Button variant="primary" disabled={disabled || dirty === 0} onClick={() => void send(patch)}>
          {saver.saving ? 'Saving' : dirty > 0 ? `Save ${dirty} detector${dirty === 1 ? '' : 's'}` : 'Save'}
        </Button>
        <Button variant="ghost" disabled={dirty === 0 || saver.saving} onClick={() => setDrafts({})}>
          Discard
        </Button>
        {confirming ? (
          <>
            <span className="muted">Every detector back on, every threshold to its default?</span>
            <Button variant="secondary" disabled={disabled} onClick={() => void resetAll()}>
              Reset all
            </Button>
            <Button variant="ghost" onClick={() => setConfirming(false)}>
              Cancel
            </Button>
          </>
        ) : (
          <Button variant="ghost" icon="refresh" disabled={disabled} onClick={() => setConfirming(true)}>
            Reset all to defaults
          </Button>
        )}
      </div>
    </div>
  )
}
