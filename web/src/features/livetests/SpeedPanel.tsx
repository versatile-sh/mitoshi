import { href, type SpeedList, type SpeedRoute } from '../../app/route'
import { count as countText } from '../../lib/format'
import { Cell, Empty } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { speedKey } from './derive'
import { aboutSpeed } from './speedLists'
import { PackageRows, SpeedRows } from './SpeedRows'
import type { TestProfile } from './types'

/** The list of a panel that stands alone, by the id of the panel. */
export const speedOf: Readonly<Record<string, SpeedList>> = {
  'profile-slowest': 'slowest',
  'profile-variable': 'variable',
  'profile-regressions': 'regressions',
  'profile-failing': 'failing',
  'profile-packages': 'packages',
}

type SpeedPanelProps = { id: string; list: SpeedList; data: TestProfile; repo: string }

const Rows = ({ list, data, repo }: Omit<SpeedPanelProps, 'id'>) => {
  const { label, none } = aboutSpeed[list]
  const page: SpeedRoute = { name: 'profile', ...(repo ? { only: repo } : {}), tab: list }
  if (data.tests === 0)
    return (
      <GuidedEmpty
        title="No test times yet"
        why="The Speed page of Tests says how the runs send them."
        action={{ kind: 'link', href: href(page), label: 'Open Speed' }}
      />
    )
  const count = data[list].length
  if (count === 0) return <Empty title={none} />
  return list === 'packages' ? (
    <PackageRows packages={data.packages} label={label} fleet={!repo} note={{ count: countText(count) }} />
  ) : (
    <SpeedRows
      rows={data[list]}
      list={list}
      label={label}
      fleet={!repo}
      to={(r) => href({ ...page, open: speedKey(r) })}
      open={undefined}
      note={{ count: countText(count) }}
    />
  )
}

/** One list of the speed of the tests in a panel that stands alone; a row opens the test beside its list. */
export const SpeedPanel = ({ id, list, data, repo }: SpeedPanelProps) => (
  <Cell id={id} size="fill" body="list" scroll title={aboutSpeed[list].label} info={aboutSpeed[list].about}>
    <Rows list={list} data={data} repo={repo} />
  </Cell>
)
