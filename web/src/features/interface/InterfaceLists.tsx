import { plural } from '../../lib/format'
import { Badge, Table, Th } from '../../ui'
import { ListRow } from '../e2e/ListRow'
import { usePaged } from '../e2e/parts'
import {
  controlTitle,
  countText,
  linkedFrom,
  markOf,
  placeText,
  roleText,
  shareOf,
  shareText,
} from './derive'
import { MarkKey, tipOf, ViewName } from './parts'
import type { ControlRow, Count, Unopened, ViewRow } from './types'

const Share = ({ count }: { count: Count }) => {
  const share = shareOf(count)
  return (
    <span className="ui-share">
      <span>{shareText(share)}</span>
      <span className="ui-share-track" aria-hidden>
        <span style={{ ['--fill' as string]: (share ?? 0) / 100 }} />
      </span>
    </span>
  )
}

const usedText = ({ used, controls }: Count): string => `${used} of ${controls} used`

const ViewFacts = ({ view: v }: { view: ViewRow }) => (
  <>
    {v.untested ? (
      <>
        <span className="ui-need">{v.untested} new without a test</span>
        {' · '}
      </>
    ) : null}
    {usedText(v)}
    {v.problems ? ` · ${plural(v.problems, 'problem')}` : ''}
  </>
)

/** What tells the new view from the others: the tests of the base run did not open it. */
export const NewView = ({ view }: { view: Pick<ViewRow, 'state'> | undefined }) =>
  view?.state === 'new' ? (
    <Badge tone="info" title="The tests of the base run did not open this view.">
      New
    </Badge>
  ) : null

const Heads = ({ name, end }: { name: string; end: string }) => (
  <>
    <colgroup>
      <col />
      <col className="e2e-w-none" />
    </colgroup>
    <thead className="visually-hidden">
      <tr>
        <Th>{name}</Th>
        <Th num>{end}</Th>
      </tr>
    </thead>
  </>
)

const Group = ({ children }: { children: string }) => (
  <tr className="dt-group">
    <td colSpan={2}>{children}</td>
  </tr>
)

const REST = 'Filter the list, or save all of it as CSV.'

type ViewListProps = {
  views: readonly ViewRow[]
  shared: Count | null
  unopened: readonly Unopened[]
  open: string | undefined
  to: (view: string) => string
  toShared: string
}

/** The views of the application, the one that needs a test most first, then what several of them share and what no test opened. */
export const ViewList = ({ views, shared, unopened, open, to, toShared }: ViewListProps) => {
  const { shown, more } = usePaged(views, REST)
  return (
    <>
      <Table className="ln-table e2e-table ui-list ui-views" label="Views that the tests opened">
        <Heads name="View" end="In use" />
        <tbody>
          {shown.map((v) => (
            <ListRow
              key={v.view}
              label="View"
              name={<ViewName view={v.view} />}
              to={to(v.view)}
              tip={tipOf(v.view, `${countText(v)} used, opened by ${plural(v.tests, 'test')}`)}
              current={v.view === open}
              marks={v.state === 'new' ? <NewView view={v} /> : undefined}
              place={<ViewFacts view={v} />}
              end={<Share count={v} />}
              endLabel="In use"
            />
          ))}
        </tbody>
        {shared ? (
          <tbody>
            <Group>On several views, counted once</Group>
            <ListRow
              label="View"
              name="Header, navigation, tabs and other shared parts"
              to={toShared}
              tip="List the controls that several views share"
              place={usedText(shared)}
              end={<Share count={shared} />}
              endLabel="In use"
            />
          </tbody>
        ) : null}
        {unopened.length > 0 ? (
          <tbody>
            <Group>Never opened by a test, though a link leads there</Group>
            {unopened.map((u) => (
              <ListRow
                key={u.view}
                label="View"
                name={<ViewName view={u.view} />}
                to={null}
                tip={tipOf(u.view, linkedFrom(u))}
                place={linkedFrom(u)}
              />
            ))}
          </tbody>
        ) : null}
      </Table>
      {more}
    </>
  )
}

/** The name of a control; one without a name is called by where it leads, whose end tells it from the others. */
export const ControlName = ({ control: c }: { control: ControlRow }) =>
  !c.name && c.to ? <ViewName view={c.to} /> : controlTitle(c)

const signsOf = (c: ControlRow): string[] => [
  ...(c.state === 'new' ? ['New'] : []),
  ...(c.lost ? ['Lost its test'] : []),
]

/** What sets a control apart: it is new, or the test that used it does not any more. */
export const ControlSigns = ({ control: c }: { control: ControlRow }) => (
  <>
    {signsOf(c).map((s) => (
      <Badge key={s} tone={c.tests > 0 ? 'neutral' : 'warn'}>
        {s}
      </Badge>
    ))}
  </>
)

type ControlListProps = {
  controls: readonly ControlRow[]
  rest: string | null
  open: string | undefined
  to: (c: ControlRow) => string | null
}

/** The controls of the application, the one that needs a test most first; a row opens its view with the control picked out. */
export const ControlList = ({ controls, rest, open, to }: ControlListProps) => {
  const { shown, more } = usePaged(controls, rest ?? REST)
  return (
    <>
      <Table className="ln-table e2e-table ui-list" label="Controls that the tests had in front of them">
        <Heads name="Control" end="Tests" />
        <tbody>
          {shown.map((c) => {
            const role = roleText(c.role)
            const where = c.view || plural(c.views, 'view')
            const signs = signsOf(c)
            return (
              <ListRow
                key={c.id}
                label="Control"
                icon={<MarkKey mark={markOf(c)} />}
                name={<ControlName control={c} />}
                to={to(c)}
                tip={tipOf(`${controlTitle(c)}, ${role}`, `${where}, in ${placeText(c)}`)}
                current={c.id === open}
                marks={signs.length > 0 ? <ControlSigns control={c} /> : undefined}
                place={
                  <span className="ui-where">
                    <span>{role} · </span>
                    {c.view ? <ViewName view={c.view} /> : <span>{where}</span>}
                  </span>
                }
                end={c.tests > 0 ? plural(c.tests, 'test') : undefined}
                endLabel="Tests"
              />
            )
          })}
        </tbody>
      </Table>
      {more}
    </>
  )
}
