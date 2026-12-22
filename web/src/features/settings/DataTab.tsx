import { useState } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { api } from '../../api/api'
import { toProblem } from '../../lib/problem'
import { Banner, Button, Cell, KeyValueList, Note, Table } from '../../ui'
import { useClearServerCacheMutation } from './api'
import type { SettingsDoc } from './model'

const keep = (days: number): string => (days === -1 ? 'Forever' : `${days} days`)

export const DataTab = ({ doc }: { doc: SettingsDoc }) => {
  const dispatch = useAppDispatch()
  const [clearServer, server] = useClearServerCacheMutation()
  const [notice, setNotice] = useState('')
  const { store, retention, caches } = doc.data
  const clearLocal = () => {
    dispatch(api.util.resetApiState())
    setNotice('The browser cache of API answers is cleared; pages load fresh data.')
  }
  const clearRemote = async () => {
    const res = await clearServer()
    if (!('error' in res)) setNotice('The server caches are cleared.')
  }
  return (
    <div className="st-cols fill-grid">
      <Cell size="grow" title="Store" info="Where runs, samples and analyses are kept.">
        <div className="st-stack">
          <KeyValueList
            items={[
              { key: 'kind', value: store.kind },
              {
                key: 'path',
                value: store.path || '–',
                hint: store.kind === 'memory' ? 'History is lost when the server stops.' : '',
              },
              ...(retention
                ? [
                    { key: 'run retention', value: keep(retention.runsDays) },
                    { key: 'sample retention', value: keep(retention.samplesDays) },
                    { key: 'log retention', value: keep(retention.logsDays) },
                    { key: 'audit retention', value: keep(retention.auditDays) },
                    ...(retention.e2eDays === 0
                      ? []
                      : [{ key: 'end-to-end test retention', value: keep(retention.e2eDays) }]),
                    { key: 'sweep', value: retention.enforced ? 'Enforced' : 'Not enforced' },
                  ]
                : [
                    {
                      key: 'retention',
                      value: 'Not exposed',
                      hint: 'This server keeps what its store keeps.',
                    },
                  ]),
            ]}
          />
        </div>
      </Cell>
      <Cell size="grow" title="Caches" info="Short-lived copies that spare the GitHub API.">
        <div className="st-stack">
          {server.error ? (
            <Banner tone="danger">
              {toProblem(server.error).detail || 'The server did not clear its caches.'}
            </Banner>
          ) : null}
          {notice ? <Note icon="check">{notice}</Note> : null}
          {caches.length === 0 ? null : (
            <Table>
              <thead>
                <tr>
                  <th scope="col">Cache</th>
                  <th scope="col" className="col-num">
                    Entries
                  </th>
                  <th scope="col" className="col-num">
                    Lifetime
                  </th>
                </tr>
              </thead>
              <tbody>
                {caches.map((c) => (
                  <tr key={c.name}>
                    <td>{c.name}</td>
                    <td className="col-num mono">{c.entries}</td>
                    <td className="col-num mono">{c.ttlS}s</td>
                  </tr>
                ))}
              </tbody>
            </Table>
          )}
          <div className="st-actions">
            <Button
              variant="secondary"
              icon="refresh"
              disabled={!doc.writable || server.isLoading}
              onClick={() => void clearRemote()}
            >
              Clear server caches
            </Button>
            <Button variant="secondary" icon="refresh" onClick={clearLocal}>
              Clear local cache
            </Button>
          </div>
        </div>
      </Cell>
    </div>
  )
}
