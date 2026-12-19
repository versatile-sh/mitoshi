import { useState } from 'react'
import { BUDGET_DOC, haltLine, type Halt } from '../features/fleet/budget'
import { useHalt } from '../features/fleet/useHalt'
import { Banner } from '../ui'

export type HaltNoticeViewProps = { halt: Halt; onDismiss?: () => void }

/** The notice for a held fetch: what happened, when it resumes, and where the setting is documented. */
export const HaltNoticeView = ({ halt, onDismiss }: HaltNoticeViewProps) => (
  <Banner tone="warn" {...(onDismiss ? { onDismiss } : {})}>
    {haltLine(halt)}{' '}
    <a href={BUDGET_DOC} target="_blank" rel="noreferrer">
      About the GitHub budget
    </a>
  </Banner>
)

export const HaltNotice = () => {
  const { halt } = useHalt()
  const [dismissed, setDismissed] = useState<string | null>(null)
  if (halt === null) return null
  const key = `${halt.kind}:${halt.until.getTime()}`
  if (dismissed === key) return null
  return <HaltNoticeView halt={halt} onDismiss={() => setDismissed(key)} />
}
