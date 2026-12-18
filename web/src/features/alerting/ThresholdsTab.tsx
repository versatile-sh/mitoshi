import { Badge, Cell, Table } from '../../ui'
import { CodeBlock } from '../local/CodeBlock'
import { categoryLabel, overrides, tunable, unitText } from './derive'
import { ConfigHint } from './Item'
import type { AlertDetector, AlertingView } from './types'
import { GuidedEmpty, routeAction } from '../onboarding/empty'

const Detector = ({ d }: { d: AlertDetector }) => (
  <section className="al-section">
    <h3 className="al-h">
      <span className="mono">{d.id}</span> {d.title}{' '}
      <span className="muted al-cat">{categoryLabel[d.category]}</span>
    </h3>
    <Table>
      <thead>
        <tr>
          <th scope="col">Parameter</th>
          <th scope="col" className="col-num">
            Value
          </th>
          <th scope="col" className="col-num">
            Default
          </th>
          <th scope="col">What it does</th>
        </tr>
      </thead>
      <tbody>
        {d.params.map((p) => (
          <tr key={p.key}>
            <td className="mono al-nowrap">{p.key}</td>
            <td className="col-num mono">
              {unitText(p.value, p.unit)}{' '}
              {p.overridden ? (
                <Badge tone="accent" title="Set in your file">
                  yours
                </Badge>
              ) : null}
            </td>
            <td className="col-num mono muted">{unitText(p.default, p.unit)}</td>
            <td className="al-what">{p.meaning}</td>
          </tr>
        ))}
        {d.min_saving_s !== null ? (
          <tr>
            <td className="mono al-nowrap">min_saving_s</td>
            <td className="col-num mono">
              {unitText(d.min_saving_s, 's')}{' '}
              <Badge tone="accent" title="Set in your file">
                yours
              </Badge>
            </td>
            <td className="col-num mono muted">0s</td>
            <td className="al-what">Findings that would save less than this are not reported.</td>
          </tr>
        ) : null}
      </tbody>
    </Table>
    <details className="al-yaml">
      <summary>YAML snippet</summary>
      <CodeBlock code={d.yaml} label={`${d.id} thresholds YAML`} />
    </details>
  </section>
)

/** The numbers each detector compares against, with the default next to the value in use. */
export const ThresholdsTab = ({ view }: { view: AlertingView }) => {
  const rows = tunable(view.detectors)
  return (
    <Cell
      id="alerting-thresholds"
      title="Thresholds"
      info="Each detector compares a run against a few numbers. The value in use is the default unless your file sets it under thresholds:."
      meta={`${overrides(view.detectors)} set by you`}
      scroll
      data={rows.map((d) => ({ id: d.id, params: d.params, min_saving_s: d.min_saving_s }))}
    >
      <ConfigHint file={view.config_file} />
      {rows.length === 0 ? (
        <GuidedEmpty
          title="No detector has a threshold"
          why="The detectors on this server take no numbers to tune."
          action={routeAction({ name: 'settings', tab: 'detectors' }, 'Open detector settings')}
        />
      ) : (
        <div className="al-sections">
          {rows.map((d) => (
            <Detector key={d.id} d={d} />
          ))}
        </div>
      )}
    </Cell>
  )
}
