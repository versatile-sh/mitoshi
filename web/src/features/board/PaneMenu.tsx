import { useMemo, useState } from 'react'
import { changed, folded, paneOf, without, type Node } from '../../lib/board'
import { nameOf } from '../../lib/repo'
import { Icon, Menu, MenuItem, PickerList, Popover, type PickerOption } from '../../ui'
import { useAllRepos } from '../workspace/org'
import { nameOfPane, saidOfSize } from './say'
import { redraft } from './session'
import type { Stage } from './stage'
import { added, reordered, resized } from './steps'

const ALL = ''
const STEP = 1.25

const heldTo = (root: Node, id: string, repo: string): Node =>
  changed(root, id, ({ repo: _was, hidden: _kept, ...p }) => (repo === ALL ? p : { ...p, repo }))

const twice = (root: Node, id: string): Node => {
  const pane = paneOf(root, id)
  if (!pane) return root
  const { folded: _was, ...open } = pane
  return added(root, open)
}

const resize = (stage: Stage, id: string, by: number): void =>
  redraft(
    (root) => resized(root, id, by, stage.laid()),
    (root) => saidOfSize(stage, root, id),
  )

const focusBeside = (id: string): void => {
  const grips = [...document.querySelectorAll<HTMLElement>('.board-grip')]
  const at = grips.findIndex((g) => g.dataset['pane'] === id)
  const next = grips[at + 1] ?? grips[at - 1]
  if (next) requestAnimationFrame(() => next.focus({ preventScroll: true }))
}

/** Takes a panel off the board that is edited; the keyboard goes on with the one after it. */
export const removePane = (id: string): void => {
  focusBeside(id)
  redraft(
    (root) => without(root, id),
    (_, before) => `${nameOfPane(before, id)} removed`,
  )
}

/** Moves a panel one place up or down in the one column of a narrow screen. */
export const reorder = (id: string, title: string, later: boolean): void =>
  redraft(
    (root) => reordered(root, id, later),
    () => `${title} moved ${later ? 'down' : 'up'}`,
  )

type PaneMenuProps = {
  id: string
  title: string
  repo: string | undefined
  isHidden: boolean
  isEverywhere: boolean
  stage: Stage
  isFolded: boolean
  oneColumn: boolean
}

type Closing = { close: () => void }

type ChoiceProps = Pick<PaneMenuProps, 'id' | 'title' | 'repo' | 'isHidden'> & Closing

const RepoChoice = ({ id, title, repo, isHidden, close }: ChoiceProps) => {
  const repos = useAllRepos()
  const options = useMemo<PickerOption[]>(
    () => [{ value: ALL, text: 'All repositories' }, ...repos.map((r) => ({ value: r, text: r }))],
    [repos],
  )
  return (
    <PickerList
      open
      label={`Repository of ${title}`}
      placeholder="Search repositories"
      options={options}
      value={isHidden ? '?' : (repo ?? ALL)}
      searchable
      onSelect={(picked) => {
        redraft(
          (root) => heldTo(root, id, picked),
          () => `${title} shows ${picked === ALL ? 'all repositories' : picked}`,
        )
        close()
      }}
    />
  )
}

const Items = ({ close, ...pane }: PaneMenuProps & Closing) => {
  const { id, title, repo, isHidden, isEverywhere, stage, isFolded, oneColumn } = pane
  const [choosing, setChoosing] = useState(false)
  if (choosing) return <RepoChoice id={id} title={title} repo={repo} isHidden={isHidden} close={close} />
  const then = (act: () => void) => () => {
    act()
    close()
  }
  return (
    <Menu label={`Change ${title}`}>
      {oneColumn ? (
        <>
          <MenuItem icon="arrow-up" onSelect={() => reorder(id, title, false)}>
            Move up
          </MenuItem>
          <MenuItem icon="arrow-down" onSelect={() => reorder(id, title, true)}>
            Move down
          </MenuItem>
        </>
      ) : null}
      {isEverywhere ? null : (
        <MenuItem
          icon="repo"
          trailing={<span className="board-now">{isHidden ? 'Hidden' : repo ? nameOf(repo) : 'All'}</span>}
          onSelect={() => setChoosing(true)}
        >
          Repository
        </MenuItem>
      )}
      {isFolded ? (
        <MenuItem icon="expand" onSelect={then(() => redraft((root) => folded(root, id, false)))}>
          Open
        </MenuItem>
      ) : oneColumn ? null : (
        <>
          <MenuItem icon="plus" onSelect={() => resize(stage, id, STEP)}>
            Bigger
          </MenuItem>
          <MenuItem icon="minus" onSelect={() => resize(stage, id, 1 / STEP)}>
            Smaller
          </MenuItem>
        </>
      )}
      {isHidden ? null : (
        <MenuItem
          icon="copy"
          onSelect={then(() =>
            redraft(
              (root) => twice(root, id),
              () => `${title} is there twice`,
            ),
          )}
        >
          Duplicate
        </MenuItem>
      )}
      <MenuItem icon="x" onSelect={then(() => removePane(id))}>
        Remove
      </MenuItem>
    </Menu>
  )
}

/** What can be done with a panel while the board is edited. */
export const PaneMenu = (props: PaneMenuProps) => (
  <Popover
    label={`Change ${props.title}`}
    trigger={<Icon name="more" />}
    triggerClassName="btn btn-ghost btn-icon"
    placement="end"
    caret={false}
  >
    {(close) => <Items {...props} close={close} />}
  </Popover>
)
