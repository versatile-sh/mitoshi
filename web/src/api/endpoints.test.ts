import { beforeAll, describe, expect, it, vi } from 'vite-plus/test'

const LOADING_MS = 60_000

describe('endpoint names', () => {
  const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)

  beforeAll(async () => {
    const modules = import.meta.glob('../features/**/api.ts')
    await Promise.all(Object.values(modules).map((load) => load()))
  }, LOADING_MS)

  it('are unique across every feature api module', () => {
    expect(error).not.toHaveBeenCalled()
  })
})
