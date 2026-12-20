export type StackId =
  | 'go'
  | 'dotnet'
  | 'jest'
  | 'vitest'
  | 'node'
  | 'pytest'
  | 'nextest'
  | 'libtest'
  | 'maven'
  | 'gradle'
  | 'phpunit'
  | 'swift'

export type Stack = {
  id: StackId
  label: string
  record: string
  format: string
  run: string
}

/** The native test command of each stack Mitoshi reads, with the `progress-format` that reads its file. */
export const STACKS: readonly Stack[] = [
  { id: 'go', label: 'Go', record: 'go test -json ./... | tee test.json', format: 'gojson', run: 'go test ./...' },
  {
    id: 'dotnet',
    label: '.NET',
    record: 'dotnet test --logger "trx;LogFileName=test.trx"',
    format: 'trx',
    run: 'dotnet test',
  },
  {
    id: 'jest',
    label: 'JS/TS · Jest',
    record: 'jest --json --outputFile=test.json',
    format: 'jest',
    run: 'npx jest',
  },
  {
    id: 'vitest',
    label: 'JS/TS · Vitest',
    record: 'vitest run --reporter=json --outputFile=test.json',
    format: 'jest',
    run: 'npx vitest run',
  },
  {
    id: 'node',
    label: 'JS/TS · node --test',
    record: 'node --test --test-reporter=tap | tee test.tap',
    format: 'tap',
    run: 'node --test',
  },
  { id: 'pytest', label: 'Python', record: 'pytest --junitxml=test.xml', format: 'junit', run: 'pytest' },
  {
    id: 'nextest',
    label: 'Rust · nextest',
    record: 'cargo nextest run --profile ci',
    format: 'junit',
    run: 'cargo nextest run',
  },
  {
    id: 'libtest',
    label: 'Rust · libtest',
    record: 'cargo test -- -Z unstable-options --format json | tee test.jsonl',
    format: 'libtest',
    run: 'cargo test',
  },
  {
    id: 'maven',
    label: 'Java · Maven',
    record: 'mvn test',
    format: 'junit',
    run: 'mvn test',
  },
  {
    id: 'gradle',
    label: 'Java · Gradle',
    record: 'gradle test',
    format: 'junit',
    run: 'gradle test',
  },
  { id: 'phpunit', label: 'PHP', record: 'phpunit --log-junit test.xml', format: 'junit', run: 'phpunit' },
  { id: 'swift', label: 'Swift', record: 'swift test --xunit-output test.xml', format: 'junit', run: 'swift test' },
]

const NOTES: Partial<Record<StackId, string>> = {
  nextest: 'Enable a JUnit report for the ci profile in .config/nextest.toml; the file is target/nextest/ci/junit.xml.',
  libtest: 'Needs a nightly toolchain, or RUSTC_BOOTSTRAP=1.',
  maven: 'Surefire writes JUnit XML to target/surefire-reports/*.xml on its own.',
  gradle: 'Gradle writes JUnit XML to build/test-results/test/*.xml on its own.',
  vitest: 'Use --reporter=junit instead to write JUnit XML (progress-format: junit).',
}

/** A short extra instruction for a stack, or an empty string. */
export const noteOf = (id: StackId): string => NOTES[id] ?? ''

/** The stack with this id, or the first one. */
export const stackOf = (id: string): Stack => STACKS.find((s) => s.id === id) ?? STACKS[0]!
