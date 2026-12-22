import { useEffect } from 'react'
import { panelParam } from '../../lib/panelLink'
import { Button, Cell, Meter } from '../../ui'
import { useRepoList } from '../fleet/api'
import { closeSetup, dismissSetup, openSetup, useSetupState } from './setupState'
import { SetupSteps } from './SetupSteps'
import { progressOf } from './steps'
import { useSetup } from './useSetup'
import './onboarding.css'

const Dismiss = () => (
  <Button
    variant="ghost"
    icon="x"
    aria-label="Dismiss the setup guide. Reopen it from Help."
    onClick={dismissSetup}
  />
)

/** Whether this is a first start: there is no repository yet, so the guide is all that Home has to say. */
export const useFirstStart = (): boolean => {
  const { dismissed } = useSetupState()
  const repos = useRepoList()
  return !dismissed && repos.length === 0
}

/** The guide as the whole content of Home on a first start, with one scroll of its own. */
export const FirstSetup = () => {
  const setup = useSetup()
  const { done, total } = progressOf(setup.steps)
  return (
    <Cell
      id="setup-guide"
      size="fill"
      title="Set up Mitoshi"
      meta={`${done} of ${total} done`}
      info="Five short steps from a first start to your own runs, with your AI attached. Each step checks itself against the API. Reopen this guide any time from Help."
      actions={<Dismiss />}
    >
      <SetupSteps setup={setup} onFinish={dismissSetup} />
    </Cell>
  )
}

/** One line on Home while the setup is not finished: how far it is, and the guide in a drawer beside the page. */
export const SetupGuide = () => {
  const { dismissed } = useSetupState()
  const linked = panelParam() === 'setup-guide'
  useEffect(
    function openTheLinkedGuide() {
      if (!linked) return undefined
      openSetup()
      return closeSetup
    },
    [linked],
  )
  return dismissed ? null : <Progress />
}

const Progress = () => {
  const { steps } = useSetup()
  const { done, total } = progressOf(steps)
  return (
    <div className="su-compact" id="setup-guide">
      <Button variant="ghost" icon="flag" aria-haspopup="dialog" onClick={openSetup}>
        Set up Mitoshi
      </Button>
      <span className="mono">
        {done} of {total} done
      </span>
      <Meter value={(100 * done) / total} label="Setup progress" tone="ok" />
      <Dismiss />
    </div>
  )
}
