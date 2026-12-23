import { useEffect, useState } from 'react'
import { withAsking } from '../../api/quiet'
import { useConfig } from '../../app/config'
import { HelpLayer } from '../help/HelpLayer'
import { serverRunning, useCreateManifestMutation, useSetupInfoQuery } from './api'
import {
  checkNoteOf,
  initialDraft,
  ownerProblem,
  ownerToSend,
  retype,
  type ActiveStep,
  type CheckNote,
  type CheckResult,
  type OwnerDraft,
} from './flow'
import { openGithubWithManifest } from './handoff'
import { failureOf, setupErrorText, setupGone } from './read'
import { SetupView, type Handoff } from './SetupView'

type Props = { token?: string; error?: string }

const FirstRun = ({ token = '', error }: Props) => {
  const { mode } = useConfig()
  const info = useSetupInfoQuery(
    { token },
    { skip: !token || mode === 'local', selectFromResult: withAsking },
  )
  const [create, creation] = useCreateManifestMutation()
  const { reset } = creation
  const [step, setStep] = useState<ActiveStep>('owner')
  const [edit, setEdit] = useState<OwnerDraft | null>(null)
  const [showErrors, setShowErrors] = useState(false)
  const [moved, setMoved] = useState(false)
  const [checkNote, setCheckNote] = useState<CheckNote>(null)

  useEffect(() => {
    const restore = (e: PageTransitionEvent) => {
      if (e.persisted) reset()
    }
    addEventListener('pageshow', restore)
    return () => removeEventListener('pageshow', restore)
  }, [reset])

  if (mode === 'local') return <SetupView kind="link" problem="elsewhere" />
  if (!token) return <SetupView kind="link" problem="missing" />
  if (info.isLoading || info.isUninitialized) return <SetupView kind="loading" />
  const data = info.data
  if (!data) {
    return setupGone(info.error) ? (
      <SetupView kind="link" problem="expired" />
    ) : (
      <SetupView kind="failed" error={info.error} onRetry={() => void info.refetch()} />
    )
  }
  if (creation.isError && failureOf(creation.error) === 'expired')
    return <SetupView kind="link" problem="expired" />

  if (checkNote === 'expired') return <SetupView kind="link" problem="expired" />
  const restarted = checkNote === 'restarted'
  const shown = restarted ? { ...data, state: 'done' as const, restartRequired: false } : data
  const draft = edit ?? initialDraft(data.org)
  const handoff: Handoff = creation.isLoading ? 'preparing' : creation.isSuccess ? 'opening' : 'idle'

  const go = (next: ActiveStep) => {
    setStep(next)
    setMoved(true)
  }
  const onCreate = async () => {
    const res = await create({ token, ownerType: draft.ownerType, owner: ownerToSend(draft) })
    if (res.data) openGithubWithManifest(res.data)
  }
  const onCheck = async () => {
    setMoved(true)
    const res = await info.refetch()
    const result: CheckResult = !res.isError
      ? { kind: 'answered', state: res.data?.state ?? data.state }
      : setupGone(res.error)
        ? { kind: 'gone', serverRunning: await serverRunning() }
        : { kind: 'failed' }
    setCheckNote(checkNoteOf(data.state, result))
  }

  return (
    <SetupView
      kind="ready"
      info={shown}
      step={step}
      draft={draft}
      showErrors={showErrors}
      notice={step === 'owner' ? setupErrorText(error) : null}
      handoff={handoff}
      createError={creation.isError ? creation.error : null}
      moved={moved}
      checking={info.asking}
      checkNote={checkNote}
      onType={(type) => setEdit(retype(draft, type, data.org))}
      onOwner={(owner) => setEdit({ ...draft, owner })}
      onNext={() => {
        const problem = ownerProblem(draft) !== undefined
        setShowErrors(problem)
        if (!problem) go('create')
      }}
      onBack={() => {
        reset()
        go('owner')
      }}
      onCreate={() => void onCreate()}
      onCheck={() => void onCheck()}
    />
  )
}

/** The first-run setup page: reads where the server is in the setup, walks the person through the owner and the GitHub App, and hands the manifest to GitHub. Help opens beside it, because the portal that holds it is not there yet. */
export const SetupPage = (props: Props) => (
  <>
    <FirstRun {...props} />
    <HelpLayer />
  </>
)
