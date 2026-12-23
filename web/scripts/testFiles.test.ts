import { join } from 'node:path'
import { describe, expect, it } from 'vite-plus/test'
import { replacesModules } from './testFiles'

const root = join(import.meta.dirname, '..')
const tests = ['src/**/*.test.ts', 'src/**/*.test.tsx', 'scripts/**/*.test.ts']

describe('the test files that run alone', () => {
  const alone = replacesModules(tests, root)

  it('are those that replace a module, which every other file of the worker would see', () => {
    expect(alone).toContain('src/ui/CodeBlock.test.tsx')
    expect(alone).not.toContain('src/ui/tokens.test.ts')
  })

  it('stay few: the others share one module graph per worker, which keeps the run short', () => {
    expect(alone.length).toBeLessThan(80)
  })
})
