import { useState } from 'react'
import { Badge, Button, Cell, Switch } from '../../ui'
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
      <label className="st-field">
        <span className="st-field-label mono">{t.key}</span>
        <input
          className="st-input mono"
          inputMode="decimal"
          value={shown}
          disabled={disabled}
          aria-invalid={error ? true : undefined}
          aria-label={`${detector.id} ${t.key}`}
          onChange={(e) => onChange(e.target.value)}
        />
        {error ? (
          <span className="st-field-error" role="alert">
            {error}
          </span>
        ) : (
          <span className="st-field-hint muted">
            default <span className="mono">{t.default}</span>, {bound(t)}
            {t.integer ? ', whole number' : ''}
          </span>
        )}
      </label>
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
  const [selected, setSelected] = useState(doc.detectors[0]?.id ?? '')
  const [drafts, setDrafts] = useState<Drafts>({})
  const [confirming, setConfirming] = useState(false)
  const patch = detectorPatch(doc, drafts)
  const dirty = Object.keys(patch).length
  const current = doc.detectors.find((d) => d.id === selected) ?? doc.detectors[0]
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
      <Cell
        title="Detectors"
        span="full"
        scroll
        meta={
          <span className="mono muted">
            {doc.detectors.filter((d) => isEnabled(d, drafts)).length}/{doc.detectors.length} on
          </span>
        }
        info="Turn a detector off to stop its findings. Select one to tune its thresholds."
      >
        <ul className="st-dlist" aria-label="Detectors">
          {doc.detectors.map((d) => (
            <li key={d.id} className={d.id === current?.id ? 'is-selected' : undefined}>
              <button
                type="button"
                className="st-dpick"
                onClick={() => setSelected(d.id)}
                aria-pressed={d.id === current?.id}
              >
                <span className="mono st-did">{d.id}</span>
                <span className="st-dname">{d.name}</span>
                {customCount(d) > 0 || drafts[d.id] ? <Badge tone="accent">edited</Badge> : null}
              </button>
              <Switch
                label={`${d.name} enabled`}
                checked={isEnabled(d, drafts)}
                onChange={(on) => !disabled && edit(d.id, (x) => ({ ...x, enabled: on }))}
              />
            </li>
          ))}
        </ul>
      </Cell>
      <Cell
        title={current ? current.name : 'Thresholds'}
        span="full"
        scroll
        meta={current ? <span className="mono muted">{current.id}</span> : undefined}
        info="Values here are compared with each run. An empty box goes back to the default."
        actions={
          current ? (
            <Button variant="ghost" icon="refresh" disabled={disabled} onClick={() => resetOne(current)}>
              Reset detector
            </Button>
          ) : undefined
        }
      >
        <div className="st-stack">
          <Feedback doc={doc} saver={saver} />
          {current ? (
            <div className="st-ths">
              {current.thresholds.map((t) => (
                <ThresholdInput
                  key={t.key}
                  detector={current}
                  t={t}
                  draft={drafts[current.id]?.thresholds[t.key]}
                  error={saver.errors[`detectors.${current.id}.thresholds.${t.key}`]}
                  disabled={disabled}
                  onChange={(text) =>
                    edit(current.id, (x) => ({ ...x, thresholds: { ...x.thresholds, [t.key]: text } }))
                  }
                />
              ))}
            </div>
          ) : null}
        </div>
      </Cell>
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
