import { Badge, Cell, KeyValueList, Table } from '../../ui'
import { ConfigGate } from './ConfigGate'
import { readFeatures, readPanelRows } from './read'
import type { Json } from '../../model/read'
import { GuidedEmpty, docsAction } from '../onboarding/empty'

const Panels = ({ config }: { config: Json }) => {
  const rows = readPanelRows(config)
  if (rows === null || rows.length === 0)
    return (
      <GuidedEmpty
        title="Default panels"
        why={
          <>
            The home page uses its default panels; set <code>dashboard.panels</code> in the configuration file
            to change them.
          </>
        }
        action={docsAction('CONFIG.md', 'Read the dashboard settings', '#dashboard-and-features')}
      />
    )
  return (
    <Table>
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
    </Table>
  )
}

const Features = ({ config }: { config: Json }) => {
  const rows = readFeatures(config)
  if (rows === null) return null
  return (
    <KeyValueList
      items={rows.map((f) => ({
        key: f.name,
        code: true,
        value: <Badge tone={f.enabled ? 'ok' : 'neutral'}>{f.enabled ? 'Enabled' : 'Disabled'}</Badge>,
      }))}
    />
  )
}

/** Dashboard panels and feature flags, which only the configuration file changes. */
export const ConfigPanels = () => (
  <ConfigGate title="Dashboard">
    {(raw) => (
      <Cell title="Dashboard and features" info="Set in the configuration file; shown here read only."
        size="flow"
        reason="A settings card shows all of its rows; the page scrolls, never the card."
      >
        <div className="st-stack">
          <Features config={raw} />
          <Panels config={raw} />
        </div>
      </Cell>
    )}
  </ConfigGate>
)
