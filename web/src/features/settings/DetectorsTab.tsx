import { useState } from 'react'
import { Badge, Button, Cell, Field, Input, Switch } from '../../ui'
import { Feedback } from './Feedback'
import {
  detectorPatch,
  type DetectorDraft,
  type DetectorRow,
  type SettingsDoc,
  type SettingsPatch,
  type Threshold,
} from './model'
import { useSave } from './useSave'

type Drafts = Record<string, DetectorDraft>

const bound = (t: Threshold): string => `${t.minOpen ? '>' : '≥'} ${t.min} and ≤ ${t.max}`

const isEnabled = (d: DetectorRow, drafts: Drafts): boolean => drafts[d.id]?.enabled ?? d.enabled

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
  return (
    <div className="st-th">
      <Field
        label={<span className="mono">{t.key}</span>}
        error={error}
        hint={
          <>
            default <span className="mono">{t.default}</span>, {bound(t)}
            {t.integer ? ', whole number' : ''}
          </>
        }
      >
        <Input
          mono
          inputMode="decimal"
          value={shown}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-label={`${detector.id} ${t.key}`}
          onChange={(e) => onChange(e.target.value)}
        />
      </Field>
      <Button
        variant="ghost"
        icon="refresh"
        aria-label={`Reset ${detector.id} ${t.key} to default`}
        disabled={disabled || atDefault}
        onClick={() => onChange('')}
      />
    </div>
  )
}

export const DetectorsTab = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const [drafts, setDrafts] = useState<Drafts>({})
  const [confirming, setConfirming] = useState(false)
  const patch = detectorPatch(doc, drafts)
  const dirty = Object.keys(patch).length
  const disabled = !doc.writable || saver.saving

  const edit = (id: string, change: (d: DetectorDraft) => DetectorDraft) =>
    setDrafts((all) => ({ ...all, [id]: change(all[id] ?? { thresholds: {} }) }))

  const save = async () => {
    if (await saver.save({ detectors: patch })) setDrafts({})
  }

  const resetAll = async () => {
    setConfirming(false)
    const detectors: NonNullable<SettingsPatch['detectors']> = {}
    for (const d of doc.detectors) {
      const th: Record<string, number | null> = {}
      for (const t of d.thresholds) if (t.custom) th[t.key] = null
      if (!d.enabled || Object.keys(th).length > 0) detectors[d.id] = { enabled: true, thresholds: th }
    }
    if (Object.keys(detectors).length > 0 && (await saver.save({ detectors }))) setDrafts({})
  }

  const resetOne = (d: DetectorRow) =>
    edit(d.id, (x) => ({
      ...x,
      enabled: true,
      thresholds: Object.fromEntries(d.thresholds.map((t) => [t.key, ''])),
    }))

  return (
    <div className="st-detectors">
      <Feedback doc={doc} saver={saver} />
      <div className="st-dgrid fill-grid" role="list" aria-label="Detectors">
        {doc.detectors.map((d) => (
          <div key={d.id} role="listitem" className="st-dcard">
            <Cell
              title={d.name}
              size="flow"
              reason="A detector card shows every threshold it has; the grid, not the card, scrolls."
              meta={
                <>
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
                <div className="st-ths">
                  {d.thresholds.map((t) => (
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
              </div>
            </Cell>
          </div>
        ))}
      </div>
      <div className="st-bar" role="group" aria-label="Detector changes">
        <Button variant="primary" disabled={disabled || dirty === 0} onClick={() => void save()}>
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
