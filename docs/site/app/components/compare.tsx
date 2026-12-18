import { Inline, SectionHead } from '@/components/ui';
import { compare } from '@/lib/copy';

/** The local and team setups side by side, answering who looks, where, who manages access and what it costs, as a real table. */
export function Compare() {
  return (
    <section id="compare" className="section" aria-labelledby="compare-title">
      <div className="frame">
        <SectionHead id="compare-title" title={compare.title} lead={compare.lead} />
        <div className="table-scroll" role="region" aria-label="Comparison table, scrolls sideways on narrow screens" tabIndex={0}>
          <table className="compare">
            <thead>
              <tr>
                <th scope="col">
                  <span className="sr-only">Question</span>
                </th>
                <th scope="col">Local</th>
                <th scope="col">Team server</th>
              </tr>
            </thead>
            <tbody>
              {compare.rows.map((r) => (
                <tr key={r.q}>
                  <th scope="row">{r.q}</th>
                  <td>
                    <Inline text={r.local} />
                  </td>
                  <td>
                    <Inline text={r.team} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </section>
  );
}
