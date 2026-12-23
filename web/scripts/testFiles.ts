import { globSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const REPLACES = /\bvi\.(?:mock|doMock|unmock|doUnmock|resetModules)\(/

/** The test files that replace or reload modules. Each needs a module graph of its own; the other files of a worker share one, which is what makes the run fast. */
export const replacesModules = (tests: string[], root: string): string[] =>
  globSync(tests, { cwd: root }).filter((file) => REPLACES.test(readFileSync(join(root, file), 'utf8')))
