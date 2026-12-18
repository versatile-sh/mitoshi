import { Glyph } from './glyphs'

export type Crumb = { id: string; label: string; onClick: () => void }

export const Breadcrumb = ({ crumbs }: { crumbs: Crumb[] }) => (
  <nav className="cv-crumbs" aria-label="Drill-down path" data-cv-ui>
    <ol>
      {crumbs.map((c, i) => {
        const last = i === crumbs.length - 1
        return (
          <li key={c.id}>
            {i > 0 ? <Glyph name="chevron" size={12} /> : null}
            <button
              type="button"
              className="cv-crumb"
              aria-current={last ? 'location' : undefined}
              title={c.label}
              onClick={c.onClick}
            >
              {c.label}
            </button>
          </li>
        )
      })}
    </ol>
  </nav>
)
