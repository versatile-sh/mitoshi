import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { languageOf, tokenize } from '../../lib/highlight/tokenize'
import { WorkflowText } from './WorkflowFile'

const file = {
  path: '.github/workflows/ci.yml',
  sha: 'a'.repeat(40),
  text: 'name: ci\non: [push] # trigger\n',
  truncated: false,
}

describe('WorkflowText', () => {
  it('numbers the lines and colors yaml keys and comments', () => {
    const html = renderToStaticMarkup(<WorkflowText file={file} highlighter={{ languageOf, tokenize }} />)
    expect(html).toContain('<span class="wf-no" aria-hidden="true">2</span>')
    expect(html).not.toContain('>3</span>')
    expect(html).toContain('<span class="syn syn-type">name</span>')
    expect(html).toContain('<span class="syn syn-comment"># trigger</span>')
  })

  it('shows plain text before the highlighter loads and never as markup', () => {
    const html = renderToStaticMarkup(
      <WorkflowText file={{ ...file, text: 'run: echo "<script>x</script>"' }} highlighter={null} />,
    )
    expect(html).not.toContain('<script')
    expect(html).toContain('&lt;script&gt;')
    expect(html).not.toContain('syn-')
  })
})
