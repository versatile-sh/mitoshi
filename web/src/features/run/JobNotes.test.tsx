import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { JobNotes, where } from './JobNotes'

describe('where', () => {
  it('names the file and its line range', () => {
    expect(where({ job_id: 1, level: 'failure', message: 'm', path: 'a.go', start_line: 3, end_line: 5 })).toBe(
      'a.go:3-5',
    )
    expect(where({ job_id: 1, level: 'failure', message: 'm', path: 'a.go', start_line: 3, end_line: 3 })).toBe(
      'a.go:3',
    )
    expect(where({ job_id: 1, level: 'notice', message: 'm', path: 'a.go' })).toBe('a.go')
    expect(where({ job_id: 1, level: 'notice', message: 'm' })).toBe('')
  })
})

describe('JobNotes', () => {
  const html = renderToStaticMarkup(
    <JobNotes
      job={7}
      notes={[
        {
          job_id: 1,
          level: 'warning',
          message: 'careful <b>',
          title: 'Heads up',
          path: 'a.go',
          start_line: 2,
          end_line: 2,
          url: 'https://github.com/o/r/blob/abc/a.go#L2',
        },
        { job_id: 1, level: 'failure', message: 'boom', url: 'javascript:alert(1)', path: 'b.go' },
      ]}
    />,
  )

  it('lists level, file:line, title and message with a link to the file', () => {
    expect(html).toContain('warning')
    expect(html).toContain('Heads up')
    expect(html).toContain('href="https://github.com/o/r/blob/abc/a.go#L2"')
    expect(html).toContain('>a.go:2<')
  })

  it('escapes the message and drops an unsafe link', () => {
    expect(html).toContain('careful &lt;b&gt;')
    expect(html).not.toContain('javascript:')
  })
})
