import { useMemo, useState } from 'react'
import { plural } from '../../lib/format'
import { Button } from '../../ui'
import { groupPlaces, type Place } from './places'
import '../diagnosis/diagnosis.css'

const FIRST = 12
const FEW = 4
const MORE = 40

/** Where a rule of a linter was broken, file by file, with what it said at each line. */
export const Places = ({ places }: { places: readonly Place[] }) => {
  const [most, setMost] = useState(FIRST)
  const left = places.length - most
  const hidden = left > FEW ? left : 0
  const groups = useMemo(() => groupPlaces(places.slice(0, places.length - hidden)), [places, hidden])
  return (
    <>
      <ul className="excerpt is-whole fail-places" aria-label="Places">
        {groups.map(({ head, rows }) => (
          <li key={head}>
            <b>{head}</b>
            <ul>
              {rows.map(({ at, said }) => (
                <li key={`${at} ${said}`}>
                  <span>{at}</span>
                  {said ? <span>{said}</span> : null}
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ul>
      {hidden > 0 ? (
        <Button onClick={() => setMost(most + MORE)}>
          {`Show ${plural(Math.min(hidden, MORE), 'more place')}`}
        </Button>
      ) : null}
    </>
  )
}
