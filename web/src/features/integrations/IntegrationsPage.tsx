import { useState } from 'react'
import { poll } from '../../api/api'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import { RouteLink } from '../../ui'
import { newHref } from '../alerting/openAt'
import { useLock } from '../settings/lock'
import { Notice } from '../settings/Notice'
import { Fact } from '../settings/Setting'
import { Group, Sheet } from '../settings/Sheet'
import { AiClients } from './AiClients'
import { useIntegrationsQuery, useWebhooksQuery } from './api'
import { GithubLink } from './GithubLink'
import type { IntegrationsDoc } from './read'
import { RepoReadings } from './RepoReadings'
import type { WebhooksDoc } from './webhooks'
import './integrations.css'

const POLL_MS = 15_000

const Sinks = ({ sinks }: { sinks: IntegrationsDoc['sinks'] }) => {
  const silent = sinks.filter((s) => !s.urlConfigured).length
  return (
    <Fact id="sinks" label="Destinations" help="Slack, Microsoft Teams and other places that hear of a run.">
      {sinks.length === 0 ? (
        <>
          None, so nothing is sent.{' '}
          <RouteLink className="goes" to={newHref('sinks')}>
            Connect Slack or another destination
          </RouteLink>
        </>
      ) : (
        <>
          {plural(sinks.length, 'destination')}
          {silent > 0 ? `, ${silent} without an address` : ''}.{' '}
          <RouteLink className="goes" to={href({ name: 'alerting', tab: 'sinks' })}>
            Open the destinations
          </RouteLink>
        </>
      )}
    </Fact>
  )
}

/** The section once its answers are here. */
export const IntegrationsBody = ({ doc, hooks }: { doc: IntegrationsDoc; hooks: WebhooksDoc | null }) => {
  const [address, setAddress] = useState('')
  return (
    <Sheet tab="integrations" locked={useLock()}>
      <AiClients doc={doc} />
      <GithubLink doc={doc} hooks={hooks} address={address} onAddress={setAddress} />
      <Group title="Alerts">
        <Sinks sinks={doc.sinks} />
      </Group>
      <RepoReadings sources={doc.sources} hooks={hooks} address={address} />
    </Sheet>
  )
}

/** What is connected to this server: AI clients, GitHub, the places that hear of a run, and how each repository is read. */
export const IntegrationsPage = () => {
  const { data, isLoading, isError, error, refetch } = useIntegrationsQuery(undefined, poll(POLL_MS))
  const hooks = useWebhooksQuery(undefined, poll(POLL_MS))
  if (data && !hooks.isLoading) return <IntegrationsBody doc={data} hooks={hooks.data ?? null} />
  if (isLoading || hooks.isLoading) return <Notice tab="integrations" loading />
  if (isError) return <Notice tab="integrations" error={error} onRetry={() => void refetch()} />
  return (
    <Notice
      tab="integrations"
      title="Integrations are not available"
      why="This version of the server does not say what is connected to it. Update it to see that here."
    />
  )
}
