import { keyedDrafts } from './drafts'
import {
  detectorPatch,
  thresholdError,
  type DetectorDraft,
  type SettingsPatch,
  type Threshold,
  type Tunable,
} from './model'
import type { Saver } from './useSave'

export type DetectorPatch = NonNullable<SettingsPatch['detectors']>

const drafts = keyedDrafts<DetectorDraft>()

const sum = (values: readonly number[]): number => values.reduce((n, v) => n + v, 0)

export type ThresholdDrafts = {
  /** What a save would change, by detector. */
  patch: DetectorPatch
  /** The text typed for one threshold; nothing while it shows the saved value. */
  typed: (id: string, t: Threshold) => string | undefined
  /** What is wrong with the numbers of a detector, by the key of the threshold. */
  errors: (d: Tunable) => Record<string, string>
  changes: (detectors: readonly Tunable[]) => number
  wrong: (detectors: readonly Tunable[]) => number
  type: (id: string, key: string, text: string | undefined) => void
  /** Drops what was typed for these detectors. */
  forget: (detectors: readonly Tunable[]) => void
  /** Remembers what is typed for them now as what is sent; what it gives back drops it, without what was typed since. */
  send: (detectors: readonly Tunable[]) => () => void
}

const path = (id: string, key: string): string => `detectors.${id}.thresholds.${key}`

const idsOf = (detectors: readonly Tunable[]): string[] => detectors.map((d) => d.id)

/** The ids of the detectors with a number that was typed and not saved. */
export const useUnsavedNumbers = (detectors: readonly Tunable[]): Set<string> => {
  const patch = detectorPatch({ detectors }, drafts.use())
  return new Set(idsOf(detectors).filter((id) => patch[id]?.thresholds !== undefined))
}

/** The numbers of the detectors that were typed and not saved: the same ones in Settings and beside the rules of Alerting. */
export const useThresholdDrafts = (
  detectors: readonly Tunable[],
  saver: Pick<Saver, 'errors' | 'touch'>,
): ThresholdDrafts => {
  const all = drafts.use()
  const patch = detectorPatch({ detectors }, all)
  const errors = (d: Tunable): Record<string, string> =>
    Object.fromEntries(
      d.thresholds.flatMap((t) => {
        const text = all[d.id]?.thresholds[t.key]
        const error = (text === undefined ? '' : thresholdError(t, text)) || saver.errors[path(d.id, t.key)]
        return error ? [[t.key, error]] : []
      }),
    )
  return {
    patch,
    errors,
    typed: (id, t) => all[id]?.thresholds[t.key],
    changes: (of) => sum(of.map((d) => Object.keys(patch[d.id]?.thresholds ?? {}).length)),
    wrong: (of) => sum(of.map((d) => Object.keys(errors(d)).length)),
    type: (id, key, text) => {
      saver.touch(path(id, key))
      drafts.edit(id, (was) => {
        const { [key]: _, ...rest } = was?.thresholds ?? {}
        return { thresholds: text === undefined ? rest : { ...rest, [key]: text } }
      })
    },
    forget: (of) => drafts.drop(...idsOf(of)),
    send: (of) => drafts.send(...idsOf(of)),
  }
}
