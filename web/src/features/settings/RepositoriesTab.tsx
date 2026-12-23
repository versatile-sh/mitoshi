import { useState, type ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { toggleFavourite } from '../../app/workspaceSlice'
import { plural } from '../../lib/format'
import { Button, ClipLink, Input, SearchField } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty } from '../onboarding/empty'
import { FOLLOW_COMMAND } from '../onboarding/snippets'
import { ChooseRepos, overLimit } from '../repos/MissingRepos'
import { useFleetReposQuery } from '../workspace/api'
import { useSettingsQuery } from './api'
import { REPO_EXAMPLE, useFollow } from './FollowForm'
import type { SettingsDoc } from './model'
import { Setting } from './Setting'
import { Group, Sheet } from './Sheet'
import { useSwitches, type Switches } from './switches'
import { useChange, useSave, type Saver } from './useSave'

const FIXED_LIST = 'The configuration file of this server sets the list.'
const SEARCH_FROM = 8
const NONE: readonly string[] = []

/** The repositories whose name holds every word of the search, by name. */
export const reposNamed = (repos: readonly string[], query: string): string[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return repos
    .filter((r) => words.every((w) => r.toLowerCase().includes(w)))
    .toSorted((a, b) => a.localeCompare(b))
}

const FollowRow = ({ saver, locked }: { saver: Saver; locked: string }) => {
  const { name, setName, submit, error } = useFollow(saver)
  const refusal = error ?? saver.problem
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <Setting
        id="follow"
        label="Follow a repository"
        help="Its name or its address. The server first checks that its token can read it, then reads its latest runs."
        htmlFor="follow-name"
        aside={
          refusal ? (
            <span className="field-error" role="alert">
              {refusal}
            </span>
          ) : (
            <span role="status">{saver.notice ? 'Followed. It stands in the list below.' : ''}</span>
          )
        }
      >
        <span className="st-control st-follow">
          <Input
            mono
            id="follow-name"
            value={name}
            placeholder={REPO_EXAMPLE}
            disabled={locked !== ''}
            aria-invalid={error ? true : undefined}
            autoCapitalize="none"
            onChange={(e) => setName(e.target.value)}
          />
          <Button
            variant="primary"
            type="submit"
            busy={saver.saving}
            busyLabel="Checking"
            disabled={locked !== '' || (!saver.saving && name.trim() === '')}
          >
            Follow
          </Button>
        </span>
      </Setting>
    </form>
  )
}

type ByName = { switches: Switches; found: readonly string[]; off: boolean }

const FollowSwitch = ({
  repo,
  on,
  off,
  turn,
}: {
  repo: string
  on: boolean
  off: boolean
  turn: () => void
}) => (
  <Button
    variant="ghost"
    icon={on ? 'x' : 'undo'}
    aria-label={on ? `Stop following ${repo}` : `Follow ${repo} again`}
    disabled={off}
    onClick={turn}
  >
    {on ? 'Unfollow' : 'Undo'}
  </Button>
)

type RepoRowProps = {
  repo: string
  favourite: boolean
  followed: boolean
  /** How to follow it by name or not; without it that cannot be changed for this one alone. */
  byName: ByName | undefined
}

const RepoRow = ({ repo, favourite, followed, byName }: RepoRowProps) => {
  const dispatch = useAppDispatch()
  const { on, refusal } = byName?.switches.at(repo, followed) ?? { on: true, refusal: '' }
  return (
    <li>
      <div className="st-row">
        {on ? (
          <ClipLink
            className="mono st-repo goes"
            to={href({ name: 'repo', repo, tab: 'overview' })}
            tip={repo}
          >
            {repo}
          </ClipLink>
        ) : (
          <span className="st-repo st-gone">
            <ClipText className="mono" tabbable={false}>
              {repo}
            </ClipText>
            <span role="status">
              {byName?.found.includes(repo) ? 'Now followed through your token' : 'No longer followed'}
            </span>
          </span>
        )}
        <div className="st-control">
          <Button
            variant="ghost"
            icon="star"
            className={favourite ? 'is-starred' : ''}
            aria-pressed={favourite}
            aria-label={favourite ? `Remove ${repo} from favourites` : `Add ${repo} to favourites`}
            onClick={() => dispatch(toggleFavourite(repo))}
          >
            Favourite
          </Button>
          {byName ? (
            <FollowSwitch repo={repo} on={on} off={byName.off} turn={() => byName.switches.turn(repo, !on)} />
          ) : null}
        </div>
        {refusal ? (
          <div className="st-aside">
            <span className="field-error" role="alert">
              {refusal}
            </span>
          </div>
        ) : null}
      </div>
    </li>
  )
}

type RepoGroupProps = {
  id?: string
  title: string
  repos: readonly string[]
  /** The ones that were unfollowed a moment ago and keep their place in the list. */
  gone?: readonly string[]
  /** What else there is to know about them, after how many they are. */
  about?: ReactNode
  byName?: ByName
}

/** Some of the followed repositories by name, with a search of their own once they are many. One that was unfollowed a moment ago keeps its place, with the way back. */
export const RepoGroup = ({ id, title, repos, gone = NONE, about, byName }: RepoGroupProps) => {
  const favourites = useAppSelector((s) => s.workspace.prefs.favourites)
  const [query, setQuery] = useState('')
  const starred = new Set(favourites.map((f) => f.toLowerCase()))
  const shown = reposNamed([...repos, ...gone], query)
  const all = plural(repos.length, 'repository', 'repositories')
  return (
    <Group
      {...(id ? { id } : {})}
      title={title}
      note={
        <>
          {query.trim() ? `${shown.length} of ${all}` : all}
          {about}
        </>
      }
      {...(repos.length >= SEARCH_FROM
        ? {
            tools: (
              <SearchField
                label={`${title}: search by name`}
                placeholder="Search by name"
                value={query}
                onChange={setQuery}
              />
            ),
          }
        : {})}
    >
      {shown.length === 0 ? (
        <p className="st-row muted">No followed repository has that name.</p>
      ) : (
        <ul className="st-list" aria-label={title}>
          {shown.map((r) => (
            <RepoRow
              key={r}
              repo={r}
              favourite={starred.has(r.toLowerCase())}
              followed={!gone.includes(r)}
              byName={byName}
            />
          ))}
        </ul>
      )}
    </Group>
  )
}

const AboutFound = () => {
  const { over } = useFleetReposQuery(undefined, {
    selectFromResult: ({ data }) => ({ over: data?.notFollowed ?? 0 }),
  })
  return (
    <>
      . {over > 0 ? `${overLimit(over)} ` : ''}
      <ChooseRepos />
    </>
  )
}

/** The repositories this server reads: one form to follow another, those that somebody named and those that it follows because its token can read them. */
export const RepositoriesTab = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const change = useChange()
  const { refetch } = useSettingsQuery(undefined, { selectFromResult: () => ({}) })
  const [left, setLeft] = useState<readonly string[]>([])
  const { repos, found, canFollow } = doc.general
  const locked = doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'
  const off = locked || (canFollow ? '' : FIXED_LIST)
  const switches = useSwitches(async (repo, on) => {
    if (!on) setLeft((all) => [...all.filter((r) => r !== repo), repo])
    const refusal = await change({ general: { repos: on ? { add: [repo] } : { remove: [repo] } } })
    if (refusal !== '') void refetch()
    return refusal
  })
  const gone = left.filter((r) => !repos.includes(r))
  return (
    <Sheet tab="general" locked={off}>
      <Group title="Follow">
        <FollowRow saver={saver} locked={off} />
      </Group>
      {repos.length + gone.length > 0 ? (
        <RepoGroup
          id="repos"
          title={found.length > 0 ? 'Followed by name' : 'Followed'}
          repos={repos}
          gone={gone}
          byName={{ switches, found, off: off !== '' }}
        />
      ) : found.length === 0 ? (
        <Group id="repos" title="Followed" note={plural(0, 'repository', 'repositories')}>
          <div className="st-blank">
            <GuidedEmpty
              title="No repository is followed"
              why={off ? off : 'Follow one above, or start the server with a repository.'}
              action={{ kind: 'command', code: FOLLOW_COMMAND, label: 'serve command' }}
            />
          </div>
        </Group>
      ) : null}
      {found.length > 0 ? (
        <RepoGroup
          {...(repos.length + gone.length === 0 ? { id: 'repos' } : {})}
          title="Followed through your token"
          repos={found}
          about={<AboutFound />}
        />
      ) : null}
    </Sheet>
  )
}
