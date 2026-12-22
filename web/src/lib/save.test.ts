import { describe, expect, it } from 'vite-plus/test'
import { fileName } from './save'

const NOW = Date.parse('2026-01-02T03:04:05.678Z')

describe('fileName', () => {
  it('names the panel and the moment', () => {
    expect(fileName('Run duration', 'csv', NOW)).toBe('mitoshi-run-duration-2026-01-02T03-04-05Z.csv')
  })

  it('holds nothing that a file system or a path takes for more than a name', () => {
    expect(fileName('../../etc/passwd: "x"', 'png', NOW)).toBe(
      'mitoshi-etc-passwd-x-2026-01-02T03-04-05Z.png',
    )
  })

  it('stays short, and never without a name', () => {
    expect(fileName('a'.repeat(500), 'svg', NOW)).toHaveLength(
      'mitoshi-'.length + 60 + '-2026-01-02T03-04-05Z.svg'.length,
    )
    expect(fileName('日本', 'svg', NOW)).toBe('mitoshi-chart-2026-01-02T03-04-05Z.svg')
  })
})
