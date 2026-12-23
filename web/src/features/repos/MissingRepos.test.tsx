import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { readFollowed, workspaceApi } from '../workspace/api'
import { MissingRepos } from './MissingRepos'

const shown = async (body: object): Promise<string> => {
  const store = createStore()
  await store.dispatch(workspaceApi.util.upsertQueryData('fleetRepos', undefined, readFollowed(body)))
  return renderToStaticMarkup(
    <Provider store={store}>
      <MissingRepos />
    </Provider>,
  )
}

describe('MissingRepos', () => {
  it('says how many organizations keep their repositories back, and leads to what helps', async () => {
    expect(await shown({ repos: [], left_out: 1 })).toContain(
      'The repositories of 1 organization are missing',
    )
    const two = await shown({ repos: ['ana/notes'], left_out: 2 })
    expect(two).toContain('The repositories of 2 organizations are missing')
    expect(two).toMatch(/troubleshooting\.md#the-single-sign-on[^>]*>How to allow the token</)
  })

  it('says how many the limit leaves out, and leads to the ways to choose', async () => {
    expect(await shown({ repos: ['ana/notes'], not_followed: 1 })).toContain(
      '1 more repository that your token can read',
    )
    const html = await shown({ repos: ['ana/notes'], not_followed: 100 })
    expect(html).toContain('100 more repositories that your token can read are left out')
    expect(html).toMatch(/repositories-appear\.md#choose-the-repositories[^>]*>Choose which ones</)
  })

  it('says nothing while nothing is missing', async () => {
    expect(readFollowed({ repos: ['ana/notes'] })).toMatchObject({ leftOut: 0, notFollowed: 0 })
    expect(await shown({ repos: ['ana/notes'] })).toBe('')
  })
})
