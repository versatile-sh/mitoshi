import { Badge, Cell, Empty, Page, SeverityBadge } from '../../ui'
import { ConfigGate } from '../settings/ConfigGate'
import { ReadOnlyNote } from './ReadOnlyNote'
import { readRules } from './read'
import './alerting.css'

/** Detector rules read from the server configuration. */
export const RulesPage = () => (
  <Page title="Alerting rules" subtitle="The detectors that turn a run into findings." width="wide">
    <ConfigGate title="Rules">
      {(config) => {
        const rows = readRules(config)
        return (
          <Cell
            id="alerting-rules"
            title="Rules"
            info="Each rule is a detector. Its threshold comes from the detector thresholds in Settings."
            meta={rows ? `${rows.filter((r) => r.enabled).length} of ${rows.length} enabled` : undefined}
            data={rows}
          >
            <ReadOnlyNote />
            {rows === null ? (
              <Empty title="No rules">This server version does not expose its detector rules.</Empty>
            ) : rows.length === 0 ? (
              <Empty title="No rules">The server has no detector rule configured.</Empty>
            ) : (
              <div className="al-table dt-wrap">
                <table className="dt">
                  <thead>
                    <tr>
                      <th scope="col">Rule</th>
                      <th scope="col">What it detects</th>
                      <th scope="col">Severity</th>
                      <th scope="col">Threshold</th>
                      <th scope="col">State</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((r) => (
                      <tr key={r.id}>
                        <td className="al-nowrap">
                          <span className="mono">{r.id}</span>
                          {r.name ? <span className="muted al-sub">{r.name}</span> : null}
                        </td>
                        <td className="al-what" title={r.description}>
                          {r.description || '–'}
                        </td>
                        <td>{r.severity ? <SeverityBadge severity={r.severity} /> : '–'}</td>
                        <td className="mono al-nowrap">{r.threshold || '–'}</td>
                        <td>
                          <Badge tone={r.enabled ? 'ok' : 'neutral'}>
                            {r.enabled ? 'Enabled' : 'Disabled'}
                          </Badge>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Cell>
        )
      }}
    </ConfigGate>
  </Page>
)
