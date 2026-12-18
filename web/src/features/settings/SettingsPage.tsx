import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import type { AppConfig } from '../../model/types'
import { Badge, Cell, Empty, Page } from '../../ui'
import { ConfigGate } from './ConfigGate'
import { KeyValueList, type KeyValueItem } from './KeyValue'
import { readFeatures, readPanelRows, readRepos, readThresholds, type Json, type ThresholdRow } from './read'
import './settings.css'

const modeLabel: Record<AppConfig['mode'], string> = { local: 'Local', server: 'Team', demo: 'Demo' }

const NotExposed = ({ what }: { what: string }) => (
  <Empty title={`No ${what}`}>This server version does not expose {what}.</Empty>
)

const sessionItems = (c: AppConfig): KeyValueItem[] => [
  { key: 'mode', value: <Badge tone={c.mode === 'demo' ? 'accent' : 'info'}>{modeLabel[c.mode]}</Badge> },
  { key: 'user', value: c.user ? c.user : <span className="muted">Not signed in</span> },
  ...(c.user
    ? [
        {
          key: 'github link',
          value: (
            <Badge tone={c.linked === false ? 'warn' : 'ok'}>
              {c.linked === false ? 'Not linked' : 'Linked'}
            </Badge>
          ),
          hint: 'A team session reads repositories only after its GitHub login is linked.',
        },
      ]
    : []),
  { key: 'sampler', value: <Badge tone={c.sampler ? 'ok' : 'neutral'}>{c.sampler ? 'On' : 'Off'}</Badge> },
  ...(c.version ? [{ key: 'version', value: c.version }] : []),
]

const Repos = ({ repos }: { repos: string[] }) =>
  repos.length === 0 ? (
    <Empty title="No followed repositories">
      Start the server with <code>versatile-actions serve --repo owner/name</code>.
    </Empty>
  ) : (
    <ul className="st-list">
      {repos.map((r) => (
        <li key={r} title={r}>
          <a className="mono" href={href({ name: 'runs', repo: r })}>
            {r}
          </a>
        </li>
      ))}
    </ul>
  )

const thresholdItem = (r: ThresholdRow): KeyValueItem =>
  r.meaning ? { key: r.key, value: r.value, hint: r.meaning } : { key: r.key, value: r.value }

const Thresholds = ({ config }: { config: Json }) => {
  const rows = readThresholds(config)
  if (rows === null) return <NotExposed what="detector thresholds" />
  if (rows.length === 0) return <Empty title="Defaults in use">No threshold is overridden.</Empty>
  return <KeyValueList items={rows.map((r) => thresholdItem(r))} />
}

const Panels = ({ config }: { config: Json }) => {
  const rows = readPanelRows(config)
  if (rows === null) return <NotExposed what="dashboard panels" />
  if (rows.length === 0) return <Empty title="No panels">The home page uses its default panels.</Empty>
  return (
    <div className="dt-wrap">
      <table className="dt">
        <thead>
          <tr>
            <th scope="col">Id</th>
            <th scope="col">Type</th>
            <th scope="col" className="col-num">
              Span
            </th>
            <th scope="col">Repository or metric</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr key={p.id}>
              <td className="mono">{p.id}</td>
              <td>
                <Badge tone="neutral">{p.type}</Badge>
              </td>
              <td className="col-num mono">{p.span}</td>
              <td className="mono">{p.target || '–'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const Features = ({ config }: { config: Json }) => {
  const rows = readFeatures(config)
  if (rows === null) return <NotExposed what="feature flags" />
  return (
    <KeyValueList
      items={rows.map((f) => ({
        key: f.name,
        value: <Badge tone={f.enabled ? 'ok' : 'neutral'}>{f.enabled ? 'Enabled' : 'Disabled'}</Badge>,
      }))}
    />
  )
}

/** Read-only view of the configuration the server reports. */
export const SettingsPage = () => {
  const config = useConfig()
  return (
    <Page title="Settings" subtitle="What this server reports about itself. Read only." width="narrow">
      <Cell
        id="settings-session"
        title="Session"
        info="Who you are and how this dashboard is served."
        data={config}
      >
        <KeyValueList items={sessionItems(config)} />
      </Cell>
      <ConfigGate title="Configuration">
        {(raw) => (
          <>
            <Cell
              id="settings-repos"
              title="Followed repositories"
              info="Repositories this server polls or receives webhooks for."
              data={readRepos(raw) ?? config.repos}
            >
              <Repos repos={readRepos(raw) ?? config.repos} />
            </Cell>
            <Cell
              id="settings-thresholds"
              title="Detector thresholds"
              info="Limits the detectors compare a run against before they raise a finding."
              data={readThresholds(raw)}
            >
              <Thresholds config={raw} />
            </Cell>
            <Cell
              id="settings-panels"
              title="Dashboard panels"
              info="Panels the home page shows, in order. A span is a share of a 12 column grid."
              data={readPanelRows(raw)}
            >
              <Panels config={raw} />
            </Cell>
            <Cell
              id="settings-features"
              title="Features"
              info="Capabilities this server turned on."
              data={readFeatures(raw)}
            >
              <Features config={raw} />
            </Cell>
          </>
        )}
      </ConfigGate>
    </Page>
  )
}
