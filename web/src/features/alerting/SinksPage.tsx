import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Cell, Empty, Page } from '../../ui'
import { ConfigGate } from '../settings/ConfigGate'
import { ReadOnlyNote } from './ReadOnlyNote'
import { readSinks, type SinkRow } from './read'
import './alerting.css'

const Delivery = ({ sink }: { sink: SinkRow }) => {
  const now = useNow()
  if (!sink.last) return <span className="muted">Never</span>
  return (
    <span className="al-delivery" title={sink.last.at}>
      <Badge tone={sink.last.ok ? 'ok' : 'danger'}>{sink.last.ok ? 'Delivered' : 'Failed'}</Badge>
      <span className="muted mono">{relative(sink.last.at, now)}</span>
    </span>
  )
}

/** Notification sinks read from the server configuration. */
export const SinksPage = () => (
  <Page title="Notification sinks" subtitle="Where findings are delivered." width="wide">
    <ConfigGate title="Sinks">
      {(config) => {
        const rows = readSinks(config)
        return (
          <Cell
            id="alerting-sinks"
            title="Sinks"
            info="A sink receives the findings of a run: a job summary, a pull request comment, a webhook or a file."
            meta={rows ? `${rows.filter((r) => r.enabled).length} of ${rows.length} enabled` : undefined}
            data={rows}
          >
            <ReadOnlyNote />
            {rows === null ? (
              <Empty title="No sinks">This server version does not expose its notification sinks.</Empty>
            ) : rows.length === 0 ? (
              <Empty title="No sinks">The server has no notification sink configured.</Empty>
            ) : (
              <div className="al-table dt-wrap">
                <table className="dt">
                  <thead>
                    <tr>
                      <th scope="col">Sink</th>
                      <th scope="col">Kind</th>
                      <th scope="col">Target</th>
                      <th scope="col">State</th>
                      <th scope="col">Last delivery</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((s) => (
                      <tr key={s.id}>
                        <td className="mono al-nowrap">{s.id}</td>
                        <td className="al-nowrap">{s.kindText}</td>
                        <td className="al-what mono" title={s.target}>
                          {s.target || '–'}
                        </td>
                        <td>
                          <Badge tone={s.enabled ? 'ok' : 'neutral'}>
                            {s.enabled ? 'Enabled' : 'Disabled'}
                          </Badge>
                        </td>
                        <td className="al-nowrap">
                          <Delivery sink={s} />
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
