import { memo, useId } from 'react'
import { INKS } from './ink'
import { MARKS } from './heldRows'

const Paths = ({ live }: { live: boolean }) =>
  INKS.map((ink) =>
    (ink === 'live') === live ? <path key={ink} className={`ink is-${ink}`} data-ink={ink} /> : null,
  )

/** The empty drawing of a timeline: the states of its rows beside their names, its bars, one path for each colour, and the names of the steps. The stage fills it. The sheet of what runs breathes only while something is `live`. */
export const TimePlot = memo(({ live }: { live: boolean }) => {
  const stripes = useId()
  return (
    <>
      <svg className="tl-marks" aria-hidden>
        {MARKS.map((tone) => (
          <path key={tone} className={`tl-mark is-${tone}`} data-mark={tone} />
        ))}
      </svg>
      <div className="tl-plot is-lanes" aria-hidden style={{ ['--stripes' as string]: `url("#${stripes}")` }}>
        <svg className="tl-ink">
          <pattern
            id={stripes}
            width="5"
            height="5"
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(45)"
          >
            <rect className="ink-pale" width="5" height="5" />
            <rect className="ink is-hit" width="3" height="5" />
          </pattern>
          <Paths live={false} />
          <rect className="tl-around" data-around rx="3" />
        </svg>
        <svg className={live ? 'tl-ink is-live' : 'tl-ink'}>
          <Paths live />
        </svg>
        <div className="tl-words" data-words />
      </div>
    </>
  )
})
