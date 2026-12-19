import { clock } from '../../lib/format'
import { isGithubName, type OwnerType, type SetupInfo } from './read'

export type OwnerDraft = { ownerType: OwnerType; owner: string }

/** The two steps a person walks through before GitHub; the third, finishing, is reached on the way back. */
export type ActiveStep = 'owner' | 'create'

export type StepId = ActiveStep | 'finish'
export type StepStatus = 'done' | 'current' | 'todo'
export type StepMark = { id: StepId; label: string; status: StepStatus }

const LABELS: Record<StepId, string> = {
  owner: 'Choose the owner',
  create: 'Create the GitHub App',
  finish: 'Finish',
}

const ORDER: StepId[] = ['owner', 'create', 'finish']

/** What the app asks GitHub for, as the manifest the server sends declares it. */
export const APP_ACCESS = 'Read-only: Actions, Checks, Pull requests, Metadata'

/** The owner the form starts with: the organization the server is set up for, or a personal account when there is none. */
export const initialDraft = (org: string): OwnerDraft =>
  org ? { ownerType: 'org', owner: org } : { ownerType: 'user', owner: '' }

/** The draft after the owner type changed: an organization starts from the server's, a personal account from nothing. */
export const retype = (draft: OwnerDraft, type: OwnerType, org: string): OwnerDraft =>
  type === draft.ownerType ? draft : { ownerType: type, owner: type === 'org' ? org : '' }

/** The text that names what the owner field holds. */
export const ownerLabel = (type: OwnerType): string => (type === 'org' ? 'Organization' : 'GitHub username')

/** What is wrong with the owner, or undefined when it can be sent. */
export const ownerProblem = ({ ownerType, owner }: OwnerDraft): string | undefined => {
  const name = owner.trim()
  const what = ownerType === 'org' ? 'organization' : 'GitHub username'
  if (!name) return `Enter the ${what}.`
  if (!isGithubName(name)) return 'Use letters, digits and single hyphens, up to 39 characters.'
  return undefined
}

type Stage = Pick<SetupInfo, 'state' | 'restartRequired'>

/** True when nothing is left: the app is installed and the server no longer has to restart. */
export const isFinished = ({ state, restartRequired }: Stage): boolean => state === 'done' && !restartRequired

/** The step the person is on: the server state wins once the app exists, otherwise the step they chose. */
export const currentStep = (state: SetupInfo['state'], chosen: ActiveStep): StepId =>
  state === 'needs_app' ? chosen : 'finish'

/** The three steps with their status for the progress bar; the last one is current until the setup is finished. */
export const stepMarks = (stage: Stage, chosen: ActiveStep): StepMark[] => {
  const now = ORDER.indexOf(currentStep(stage.state, chosen))
  const finished = isFinished(stage)
  return ORDER.map((id, i) => ({
    id,
    label: LABELS[id],
    status: finished || i < now ? 'done' : i === now ? 'current' : 'todo',
  }))
}

/** "Step 2 of 3: Create the GitHub App", or "Setup finished" once nothing is left. */
export const stepCaption = (marks: StepMark[]): string => {
  const at = marks.findIndex((m) => m.status === 'current')
  const mark = marks[at]
  return mark ? `Step ${at + 1} of ${marks.length}: ${mark.label}` : 'Setup finished'
}

/** When the link stops working, as a clock time, or an empty text when the server did not say. */
export const expiryNote = (expiresAt: string): string =>
  expiresAt ? `This setup link works until ${clock(expiresAt)}.` : ''
