import { useState } from 'react'
import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { readStored, writeStored } from '../../app/persist'
import { sessionOf } from '../../shell/session'
import { Banner, RouteLink } from '../../ui'
import { useOrgsQuery } from '../settings/orgsApi'
import { needsChoice } from '../settings/orgsModel'

export const ORG_PROMPT_KEY = 'mitoshi-orgs-prompt'

export const promptDismissed = (): boolean => readStored(ORG_PROMPT_KEY) === 'dismissed'

export const dismissPrompt = (): void => writeStored(ORG_PROMPT_KEY, 'dismissed')

/** The prompt text and its link, shown while `count` owners are visible and none was chosen. */
export const OrgScopePromptView = ({ count, onDismiss }: { count: number; onDismiss: () => void }) => (
  <Banner tone="info" icon="info" onDismiss={onDismiss}>
    Your token sees {count} organizations.{' '}
    <RouteLink to={href({ name: 'settings', tab: 'orgs' })} onNavigate={onDismiss}>
      Choose which ones to show
    </RouteLink>
    .
  </Banner>
)

const Prompt = () => {
  const { data } = useOrgsQuery()
  const [dismissed, setDismissed] = useState(promptDismissed)
  if (dismissed || !data || !needsChoice(data)) return null
  return (
    <OrgScopePromptView
      count={data.owners.length}
      onDismiss={() => {
        dismissPrompt()
        setDismissed(true)
      }}
    />
  )
}

/** One-time Home prompt, for administrators outside the demo, that points at Settings, Organizations while several owners are visible and none was chosen; it never opens a repository. */
export const OrgScopePrompt = () => {
  const config = useConfig()
  return config.mode !== 'demo' && sessionOf(config).isAdmin ? <Prompt /> : null
}
