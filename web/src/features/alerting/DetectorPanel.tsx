import { useAppDispatch } from '../../app/hooks'
import { Icon, Note } from '../../ui'
import { SAMPLER_DOCS } from '../run/RunStats'
import { informsOnly, shownThresholds } from '../settings/model'
import { SaveBar } from '../settings/SaveBar'
import { Fact } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { useThresholdDrafts } from '../settings/thresholdDrafts'
import { NothingToSet, ThresholdRow } from '../settings/ThresholdRow'
import { useSave } from '../settings/useSave'
import { refreshAlerting } from './api'
import { AsYaml } from './AsYaml'
import { unitText } from './derive'
import { Side } from './Side'
import { FlaggedRuns, TriedBand } from './TriedRuns'
import type { AlertDetector } from './types'
import { useTried } from './useTried'

const NeedsSampler = () => (
  <Note icon="alert" tone="warn">
    It reads what a runner uses and stays silent until the sampler records it.{' '}
    <a className="goes" href={SAMPLER_DOCS} target="_blank" rel="noreferrer noopener">
      Add the sampler <Icon name="external" size={12} />
    </a>
  </Note>
)

const Numbers = ({ d }: { d: AlertDetector }) =>
  shownThresholds(d).map((t) => (
    <Fact
      key={t.key}
      label={t.label}
      help={t.help}
      note={t.custom ? `Changed. Default ${unitText(t.default, t.unit)}` : 'The default'}
    >
      {unitText(t.value, t.unit)}
    </Fact>
  ))

export type DetectorPanelProps = {
  d: AlertDetector
  /** False for a person who cannot change it, who reads its numbers. */
  editable: boolean
  picked: boolean
  onClose: () => void
}

/** A built-in detector: what it looks for, its numbers, which are tried on the last runs while they are typed, and the runs it flags. */
export const DetectorPanel = ({ d, editable, picked, onClose }: DetectorPanelProps) => {
  const dispatch = useAppDispatch()
  const saver = useSave()
  const numbers = useThresholdDrafts([d], saver)
  const change = numbers.patch[d.id]?.thresholds
  const informs = informsOnly(d, change)
  const shown = shownThresholds(d)
  const errors = numbers.errors(d)
  const changes = numbers.changes([d])
  const wrong = numbers.wrong([d])
  const trying = useTried(d.id, change ? { detector: d.id, thresholds: change } : null, {
    instead: informs ? 'It informs on every run and never raises a finding' : '',
    wrong: wrong > 0,
  })
  const save = async () => {
    if (changes === 0 || wrong > 0 || !(await saver.save({ detectors: numbers.patch }))) return
    await refreshAlerting(dispatch)
    numbers.forget([d])
  }
  const tunes = editable && shown.length > 0
  return (
    <Side
      title={d.title}
      sub={<span className="mono">{d.id}</span>}
      picked={picked}
      onClose={onClose}
      {...(tunes ? { onSave: () => void save() } : {})}
      foot={
        <>
          <TriedBand {...trying} plain={informs && shown.length === 0} />
          {tunes ? (
            <SaveBar
              changes={changes}
              wrong={wrong}
              saving={saver.saving}
              saved={saver.notice ? 'Saved' : ''}
              {...(saver.problem ? { problem: saver.problem.detail || saver.problem.title } : {})}
              onDiscard={() => {
                saver.touch(...Object.keys(saver.errors))
                numbers.forget([d])
              }}
            />
          ) : null}
        </>
      }
    >
      <div className="al-about">
        <p>{d.summary}</p>
        {d.state === 'needs_samples' ? <NeedsSampler /> : null}
      </div>
      <Group title="Thresholds">
        {shown.length === 0 ? (
          <NothingToSet fixed={d.fixed} />
        ) : editable ? (
          shown.map((t) => (
            <ThresholdRow
              key={t.key}
              of={d.id}
              t={t}
              text={numbers.typed(d.id, t)}
              error={errors[t.key]}
              disabled={saver.saving}
              onText={(text) => numbers.type(d.id, t.key, text)}
            />
          ))
        ) : (
          <Numbers d={d} />
        )}
      </Group>
      {informs ? null : <FlaggedRuns tried={trying.tried} />}
      <Group title="This detector">
        <AsYaml code={d.yaml} label={`${d.id} as YAML`} />
      </Group>
    </Side>
  )
}
