import { useState, type ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { toggleFavourite } from '../../app/workspaceSlice'
import { plural } from '../../lib/format'
import { Button, ClipLink, Input, SearchField } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { FOLLOW_COMMAND } from '../onboarding/snippets'
import { ChooseRepos, overLimit } from '../repos/MissingRepos'
import { useFleetReposQuery } from '../workspace/api'
import { REPO_EXAMPLE, useFollow } from './FollowForm'
import type { SettingsDoc } from './model'
import { Setting } from './Setting'
import { Group, Sheet } from './Sheet'
import { useSave, type Saver } from './useSave'

const FIXED_LIST = 'The configuration file of this server sets the list.'
const SEARCH_FROM = 8

/** The repositories whose name holds every word of the search, by name. */
export const reposNamed = (repos: readonly string[], query: string): string[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return repos
    .filter((r) => words.every((w) => r.toLowerCase().includes(w)))
    .toSorted((a, b) => a.localeCompare(b))
}

type Gone = { repo: string; undo: () => void }

const FollowRow = ({
  saver,
  locked,
  gone,
  onFollow,
}: {
  saver: Saver
  locked: string
  gone: Gone | null
  onFollow: () => void
}) => {
  const { name, setName, submit, error } = useFollow(saver)
  const waiting = saver.saving && name !== ''
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        onFollow()
        submit()
      }}
    >
      <Setting
        id="follow"
        label="Follow a repository"
        help="Its name or its address. The server first checks that its token can read it, then reads its latest runs."
        htmlFor="follow-name"
        aside={
          error ? (
            <span className="field-error" role="alert">
              {error}
            </span>
          ) : saver.problem ? (
            <span className="field-error" role="alert">
              {saver.problem}
            </span>
          ) : gone ? (
            <>
              <span role="status">Stopped following {gone.repo}.</span>
              <Button variant="ghost" className="st-back" onClick={gone.undo}>
                Undo
              </Button>
            </>
          ) : null
        }
      >
        <span className="st-control st-follow">
          <Input
            mono
            id="follow-name"
            value={name}
            placeholder={REPO_EXAMPLE}
            disabled={locked !== '' || saver.saving}
            aria-invalid={error ? true : undefined}
            autoCapitalize="none"
            onChange={(e) => setName(e.target.value)}
          />
          <Button
            variant="primary"
            type="submit"
            disabled={locked !== '' || saver.saving || name.trim() === ''}
          >
            {waiting ? 'Checking' : 'Follow'}
          </Button>
        </span>
      </Setting>
    </form>
  )
}

const RepoRow = ({
  repo,
  favourite,
  children,
}: {
  repo: string
  favourite: boolean
  children: ReactNode
}) => {
  const dispatch = useAppDispatch()
  return (
    <li>
      <div className="st-row">
        <ClipLink className="mono st-repo goes" to={href({ name: 'repo', repo, tab: 'overview' })} tip={repo}>
          {repo}
        </ClipLink>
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
          {children}
        </div>
      </div>
    </li>
  )
}

type RepoGroupProps = {
  id?: string
  title: string
  repos: readonly string[]
  /** What else there is to know about them, after how many they are. */
  about?: ReactNode
  /** What a row offers beside the favourite. */
  act?: (repo: string) => ReactNode
}

/** Some of the followed repositories by name, with a search of their own once they are many. */
const RepoGroup = ({ id, title, repos, about, act }: RepoGroupProps) => {
  const favourites = useAppSelector((s) => s.workspace.prefs.favourites)
  const [query, setQuery] = useState('')
  const starred = new Set(favourites.map((f) => f.toLowerCase()))
  const shown = reposNamed(repos, query)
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
            <RepoRow key={r} repo={r} favourite={starred.has(r.toLowerCase())}>
              {act?.(r)}
            </RepoRow>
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
  const [gone, setGone] = useState<Gone | null>(null)
  const { repos, found, canFollow } = doc.general
  const locked = doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'
  const off = locked || (canFollow ? '' : FIXED_LIST)
  const follow = (repo: string) => {
    setGone(null)
    void saver.save({ general: { repos: { add: [repo] } } })
  }
  const remove = async (repo: string) => {
    setGone(null)
    if (await saver.save({ general: { repos: { remove: [repo] } } }))
      setGone({ repo, undo: () => follow(repo) })
  }
  return (
    <Sheet tab="general" locked={off}>
      <Group title="Follow">
        <FollowRow saver={saver} locked={off} gone={gone} onFollow={() => setGone(null)} />
      </Group>
      {repos.length > 0 ? (
        <RepoGroup
          id="repos"
          title={found.length > 0 ? 'Followed by name' : 'Followed'}
          repos={repos}
          act={(repo) => (
            <Button
              variant="ghost"
              icon="x"
              aria-label={`Stop following ${repo}`}
              disabled={off !== '' || saver.saving}
              onClick={() => void remove(repo)}
            >
              Unfollow
            </Button>
          )}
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
          {...(repos.length === 0 ? { id: 'repos' } : {})}
          title="Followed through your token"
          repos={found}
          about={<AboutFound />}
        />
      ) : null}
    </Sheet>
  )
}
