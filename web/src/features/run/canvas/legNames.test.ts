import { describe, expect, it } from 'vite-plus/test'
import { legNames } from './legNames'

const legs = (names: string[]) => legNames(names).legs

describe('the names inside a matrix', () => {
  it('are the one value that differs', () => {
    expect(legNames(['race (0)', 'race (1)'])).toEqual({ shared: 'race', legs: ['0', '1'] })
    expect(legs(['e2e (1, 5)', 'e2e (2, 5)'])).toEqual(['1', '2'])
  })

  it('are the fewest values that tell every job apart, words first', () => {
    expect(
      legs([
        'port (macos-15-intel, darwin, 3, 0)',
        'port (macos-15-intel, darwin, 3, 1)',
        'port (windows-latest, windows, 4, 0)',
      ]),
    ).toEqual(['darwin 0', 'darwin 1', 'windows 0'])
  })

  it('keep two words when both are needed', () => {
    expect(legs(['cross (linux, arm64)', 'cross (linux, amd64)', 'cross (darwin, arm64)'])).toEqual([
      'linux arm64',
      'linux amd64',
      'darwin arm64',
    ])
  })

  it('drop the caller of a shared workflow', () => {
    expect(legNames(['deploy / build', 'deploy / push'])).toEqual({
      shared: 'deploy',
      legs: ['build', 'push'],
    })
  })

  it('count when nothing differs', () => {
    expect(legs(['a (1)', 'a (1)'])).toEqual(['1', '2'])
    expect(legs(['same', 'same'])).toEqual(['1', '2'])
  })

  it('stay whole when the jobs share no name', () => {
    expect(legNames(['lint', 'unit'])).toEqual({ shared: '', legs: ['lint', 'unit'] })
  })
})
