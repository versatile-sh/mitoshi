import type { ReactNode } from 'react'
import { RouteLink, Td } from '../../ui'
import { RowGo, RowTip } from './parts'

export type ListRowProps = {
  label: string
  icon?: ReactNode
  name: ReactNode
  to: string | null
  tip: ReactNode
  tipSaysMore?: boolean
  current?: boolean
  marks?: ReactNode
  place?: ReactNode
  code?: string
  end?: ReactNode
  endLabel?: string
}

/** One row of a list whose rows open beside it: its name with its marks, on a second line what belongs to it with a piece of `code`, and one figure at the end. Its tooltip speaks when the row is cut, or always when `tipSaysMore` than the row. */
export const ListRow = ({
  label,
  icon,
  name,
  to,
  tip,
  tipSaysMore = false,
  current = false,
  marks,
  place,
  code,
  end,
  endLabel,
}: ListRowProps) => (
  <tr className={current ? 'e2e-row-test is-open' : 'e2e-row-test'}>
    <Td label={label}>
      <span className="e2e-row-name">
        {icon}
        <span className="e2e-line">
          <span className="e2e-line-top">
            <RowTip tip={tip} always={tipSaysMore}>
              {(bind) =>
                to === null ? (
                  <span className="clip ln-name" tabIndex={0} {...bind}>
                    {name}
                  </span>
                ) : (
                  <RouteLink className="clip ln-name row-link" to={to} current={current} {...bind}>
                    {name}
                  </RouteLink>
                )
              }
            </RowTip>
            {marks ? <span className="e2e-signs">{marks}</span> : null}
          </span>
          {place ? (
            <span className={code ? 'e2e-line-place is-wrapping' : 'e2e-line-place'}>
              <span className="clip">{place}</span>
              {code ? <span className="clip mono">{code}</span> : null}
            </span>
          ) : null}
        </span>
        {to === null ? null : <RowGo />}
      </span>
    </Td>
    {end === undefined ? null : (
      <Td label={endLabel ?? ''} className="col-num mono">
        {end}
      </Td>
    )}
  </tr>
)
