import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import type { FullResult, Reporter, TestCase, TestResult } from '@playwright/test/reporter'
import type { LayoutResult, LayoutViolation } from './layoutChecks'

type Entry = LayoutResult & { id: string; theme: string; project: string; consoleErrors: string[] }

type Options = { outDir?: string }

class SummaryReporter implements Reporter {
  private readonly entries: Entry[] = []
  private readonly failedWithoutReport: string[] = []
  private readonly outDir: string

  constructor(options: Options = {}) {
    this.outDir = options.outDir ?? 'layout-report'
  }

  onTestEnd(test: TestCase, result: TestResult): void {
    const att = result.attachments.find((a) => a.name === 'layout' && a.body)
    if (att?.body) {
      this.entries.push(JSON.parse(att.body.toString('utf8')) as Entry)
      return
    }
    if (result.status === 'failed' || result.status === 'timedOut')
      this.failedWithoutReport.push(
        `${test.parent.project()?.name ?? ''} ${test.title}: ${result.error?.message?.split('\n')[0] ?? result.status}`,
      )
  }

  onEnd(_result: FullResult): void {
    mkdirSync(this.outDir, { recursive: true })
    const bad = this.entries.filter((e) => e.violations.length > 0 || e.consoleErrors.length > 0)
    const byCheck = new Map<string, number>()
    for (const e of bad) for (const v of e.violations) byCheck.set(v.check, (byCheck.get(v.check) ?? 0) + 1)
    const report = {
      generatedAt: new Date().toISOString(),
      scanned: this.entries.length,
      failing: bad.length,
      crashed: this.failedWithoutReport,
      byCheck: Object.fromEntries(byCheck),
      results: this.entries,
    }
    writeFileSync(join(this.outDir, 'layout-report.json'), `${JSON.stringify(report, null, 2)}\n`)
    const lines: string[] = [
      `# Layout integrity`,
      '',
      `${this.entries.length} page states checked, ${bad.length} with violations, ${this.failedWithoutReport.length} crashed before the audit.`,
      '',
    ]
    if (byCheck.size > 0) {
      lines.push('| check | count |', '| --- | --- |')
      for (const [k, n] of [...byCheck].toSorted((a, b) => b[1] - a[1])) lines.push(`| ${k} | ${n} |`)
      lines.push('')
    }
    for (const e of bad) {
      lines.push(`## ${e.id} · ${e.theme} · ${e.project}`)
      for (const v of e.violations as LayoutViolation[])
        lines.push(`- ${v.check} ${v.px}px \`${v.selector}\` "${v.text}": ${v.detail}`)
      for (const m of e.consoleErrors) lines.push(`- console: ${m}`)
      lines.push('')
    }
    for (const c of this.failedWithoutReport) lines.push(`- crashed: ${c}`)
    const text = `${lines.join('\n')}\n`
    writeFileSync(join(this.outDir, 'layout-summary.md'), text)
    process.stdout.write(`\n${text.split('\n').slice(0, 120).join('\n')}\n`)
  }
}

export default SummaryReporter
