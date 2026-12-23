import { useState } from 'react'
import { pendingPoll } from '../../api/api'
import { HeatGrid, Histogram, RankBars, TimeSeries, type AxisKind, type SeriesForm } from '../../lib/chart'
import { Cell, Empty, ErrorState, Skeleton, Table } from '../../ui'
import { useExtensionPanelQuery, type PanelAsk } from './api'
import { panelKind, panelText, unread } from './panel'
import type { ExtensionPanel, PageKind, PanelAnswer } from './types'
import { useExtensionParts } from './parts'
import './extensions.css'

const forms: Partial<Record<ExtensionPanel['chart'], SeriesForm>> = {
  line: 'line',
  area: 'area',
  bars: 'bars',
  stack: 'stack',
}

const colorOf = (i: number): string => `var(--viz-${(i % 8) + 1})`

const Drawing = ({ panel, a }: { panel: ExtensionPanel; a: PanelAnswer }) => {
  const kind: AxisKind = panelKind(a.unit)
  const form = forms[panel.chart]
  const first = a.values.map((row) => row[0] ?? null)
  if (form && a.time)
    return (
      <TimeSeries
        label={panel.title}
        axis={{ from: Date.parse(a.since), to: Date.parse(a.until) }}
        size={(a.step_s ?? 3600) * 1000}
        form={form}
        kind={kind}
        series={a.rows.map((r, i) => ({
          key: r || 'all',
          label: r || panel.title,
          color: colorOf(i),
          values: a.values[i] ?? [],
        }))}
      />
    )
  switch (panel.chart) {
    case 'heat':
      return <HeatGrid label={panel.title} rows={a.rows} cols={a.cols} values={a.values} kind={kind} />
    case 'histogram':
      return <Histogram label={panel.title} bins={a.bins ?? []} kind={kind} />
    case 'stat':
      return <p className="xp-stat">{panelText(first[0] ?? null, a.unit)}</p>
    case 'table':
      return (
        <Table>
          <thead>
            <tr>
              <th scope="col">Name</th>
              {(a.cols.length > 0 ? a.cols : ['Value']).map((c) => (
                <th scope="col" className="col-num" key={c}>
                  {c || 'Value'}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {a.rows.map((r, i) => (
              <tr key={r}>
                <td>{r}</td>
                {(a.values[i] ?? []).map((v, j) => (
                  <td className="col-num mono" key={a.cols[j] ?? j}>
                    {panelText(v, a.unit)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </Table>
      )
    default:
      return (
        <RankBars
          label={panel.title}
          kind={kind}
          rows={a.rows.flatMap((r, i) => {
            const value = first[i]
            return value == null ? [] : [{ id: r, label: r, value }]
          })}
        />
      )
  }
}

/** One panel of an extension with the answer to its question. */
export const Panel = ({ panel, ask }: { panel: ExtensionPanel; ask: Omit<PanelAsk, 'panel'> }) => {
  const [pending, setPending] = useState(0)
  const { data, isError, error, refetch } = useExtensionPanelQuery(
    { panel: panel.id, ...ask },
    pendingPoll(pending),
  )
  const left = unread(data)
  if (left !== pending) setPending(left)
  return (
    <Cell
      id={`x-${panel.id.replace(':', '-')}`}
      size="m"
      body="chart"
      title={panel.title}
      info={`Added by the extension ${panel.extension}.`}
      data={data}
      scroll={panel.chart === 'table'}
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : !data ? (
        <Skeleton lines={5} />
      ) : data.counted === 0 ? (
        <Empty title="Nothing to count here yet">
          No run in the range of this panel has what it asks for.
        </Empty>
      ) : (
        <div className="xp-chart">
          <Drawing panel={panel} a={data} />
        </div>
      )}
    </Cell>
  )
}

/** The panels that extensions add to one kind of page; nothing at all when there are none. */
export const ExtensionPanels = ({ on, ...ask }: { on: PageKind } & Omit<PanelAsk, 'panel'>) => {
  const panels = useExtensionParts().panels.filter((p) => p.on.includes(on))
  return panels.length > 0 ? (
    <div className="xp-grid fill-grid">
      {panels.map((p) => (
        <Panel key={p.id} panel={p} ask={ask} />
      ))}
    </div>
  ) : null
}
