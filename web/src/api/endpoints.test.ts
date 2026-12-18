import { describe, expect, it, vi } from 'vite-plus/test'

describe('endpoint names', () => {
  it('are unique across every feature api module', async () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const modules = import.meta.glob('../features/**/api.ts')
    await Promise.all(Object.values(modules).map((load) => load()))
    expect(error).not.toHaveBeenCalled()
    error.mockRestore()
  })
})
