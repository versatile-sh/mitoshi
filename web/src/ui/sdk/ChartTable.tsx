import { teller, type ChartSource } from '../../lib/chart/source'
import { usePrefs } from '../../lib/prefs'
import { Table } from '../Table'

/** The most rows of a chart its table shows; the file has them all. */
export const TABLE_MAX = 500

const sideOf = (kind: ChartSource['columns'][number]['kind']): { className?: string } =>
  kind === 'text' || kind === 'time' ? {} : { className: 'col-num' }

/** The data of one chart as a table, the first column of a named row as its head. */
export const ChartTable = ({ source, titled }: { source: ChartSource; titled: boolean }) => {
  const { timezone } = usePrefs()
  const { label, columns, rows } = source
  const tell = columns.map((c, i) =>
    teller(
      c,
      rows.map((r) => r[i] ?? null),
      timezone,
    ),
  )
  return (
    <section data-slot="chart-table">
      {titled ? <h3>{label}</h3> : null}
      <Table label={label} bleed={false} density="tight">
        <thead>
          <tr>
            {columns.map((c, i) => (
              <th key={i} scope="col" {...sideOf(c.kind)}>
                {c.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.slice(0, TABLE_MAX).map((row, r) => (
            <tr key={r}>
              {columns.map((c, i) => (
                <td key={i} {...sideOf(c.kind)}>
                  {tell[i]?.(row[i])}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </Table>
      {rows.length > TABLE_MAX ? (
        <p data-slot="chart-table-rest">{`The first ${TABLE_MAX} of ${rows.length} rows. The CSV has them all.`}</p>
      ) : null}
    </section>
  )
}
