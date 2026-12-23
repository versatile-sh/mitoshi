import { useState } from 'react'
import type { CostBy, CostList } from '../../../app/performance'
import { useFirstLoad } from '../../../ui'
import { CostOverTime } from '../../cost/CostOverTime'
import { Figures } from '../../cost/CostPage'
import { CostTable } from '../../cost/CostTable'
import { LostPanel } from '../../cost/LostPanel'
import { useCostMonth, useCostWindow } from '../../cost/windowApi'
import { panelOf } from '../known'
import { isUnread, NotRead, useOneRef, useOneRepo, useOneWorkflow, type PanelProps } from './parts'

const fixed = { allowed: false, open: () => undefined }

const lists: Readonly<Record<string, CostList>> = {
  'cost-repositories': 'repositories',
  'cost-workflows': 'workflows',
  'cost-runners': 'runners',
  'cost-jobs': 'jobs',
}

const OfMonth = ({ panel }: PanelProps) => {
  const repo = useOneRepo()
  const workflow = useOneWorkflow()
  const ref = useOneRef()
  const month = useCostMonth(repo, ...(panelOf(panel)?.whole ? [] : [workflow, ref]))
  const { data, isLoading, error, refetch } = month
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(month)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const shared = { data: undefined, month: data, first, size: 'fill' } as const
  switch (panel) {
    case 'cost-month':
      return <Figures data={undefined} month={data} />
    case 'cost-budgets':
      return <CostTable {...shared} firstMonth={first} list="budgets" edit={fixed} />
    default:
      return <CostOverTime {...shared} by="repositories" chart="month" />
  }
}

const OfRange = ({ panel }: PanelProps) => {
  const [stackedBy, setStackedBy] = useState<CostBy>('repositories')
  const cost = useCostWindow(useOneRepo(), useOneWorkflow(), useOneRef())
  const { data, isLoading, error, refetch } = cost
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(cost)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  const shared = { data, month: undefined, first, size: 'fill' } as const
  const list = lists[panel]
  if (list) return <CostTable {...shared} firstMonth={false} list={list} edit={fixed} />
  switch (panel) {
    case 'cost-days':
      return <CostOverTime {...shared} by={stackedBy} chart="days" onBy={setStackedBy} />
    case 'cost-why-lost':
      return <LostPanel data={data} first={first} size="fill" />
    default:
      return <Figures data={data} month={undefined} />
  }
}

const monthly: ReadonlySet<string> = new Set(['cost-month', 'cost-budgets', 'cost-forecast'])

/** The panels of the page about cost, each alone in its place on a board. */
export const CostPanel = ({ panel }: PanelProps) =>
  monthly.has(panel) ? <OfMonth panel={panel} /> : <OfRange panel={panel} />
