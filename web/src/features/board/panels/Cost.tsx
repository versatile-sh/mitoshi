import { useState } from 'react'
import type { CostBy } from '../../../app/performance'
import { useFirstLoad } from '../../../ui'
import { Breakdown, Budgets, Days, Figures, Jobs, Lost, Month } from '../../cost/CostPage'
import { useCostMonth, useCostWindow } from '../../cost/windowApi'
import { isUnread, NotRead, useOneRepo, type PanelProps } from './parts'

const fixed = { allowed: false, open: () => undefined }

const split: Readonly<Record<string, CostBy>> = {
  'cost-repositories': 'repositories',
  'cost-workflows': 'workflows',
  'cost-runners': 'runners',
}

const OfMonth = ({ panel }: PanelProps) => {
  const month = useCostMonth(useOneRepo())
  const { data, isLoading, error, refetch } = month
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(month)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  switch (panel) {
    case 'cost-month':
      return <Figures data={undefined} month={data} />
    case 'cost-budgets':
      return <Budgets month={data} first={first} edit={fixed} />
    default:
      return <Month month={data} first={first} />
  }
}

const OfRange = ({ panel }: PanelProps) => {
  const [stackedBy, setStackedBy] = useState<CostBy>('repositories')
  const cost = useCostWindow(useOneRepo())
  const { data, isLoading, error, refetch } = cost
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(cost)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const by = split[panel]
  if (by) return <Breakdown data={data} by={by} first={first} />
  switch (panel) {
    case 'cost-days':
      return <Days data={data} by={stackedBy} first={first} onBy={setStackedBy} />
    case 'cost-why-lost':
      return <Lost data={data} first={first} />
    case 'cost-jobs':
      return <Jobs data={data} first={first} />
    default:
      return <Figures data={data} month={undefined} />
  }
}

const monthly: ReadonlySet<string> = new Set(['cost-month', 'cost-budgets', 'cost-forecast'])

/** The panels of the page about cost, each alone in its place on a board. */
export const CostPanel = ({ panel }: PanelProps) =>
  monthly.has(panel) ? <OfMonth panel={panel} /> : <OfRange panel={panel} />
