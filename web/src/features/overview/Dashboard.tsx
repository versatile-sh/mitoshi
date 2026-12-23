import { useMemo } from 'react'
import { Board } from '../board/Board'
import { useKeptBoard } from '../board/kept'
import { operatorBoard, usualBoard } from '../board/usual'
import type { PanelSpec } from './types'

/** The board of Home: the one an operator laid out under `dashboard.panels`, else the one Mitoshi comes with. */
export const Dashboard = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const base = useMemo(() => operatorBoard(panels) ?? usualBoard, [panels])
  const [root, change] = useKeptBoard(base)
  return <Board root={root} label="Dashboard" change={change} />
}
