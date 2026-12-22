import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Field } from './Field'

const idsOf = (html: string) => ({
  htmlFor: /<label[^>]*for="([^"]+)"/.exec(html)?.[1],
  controlId: /<input[^>]*id="([^"]+)"/.exec(html)?.[1],
  describedBy: /aria-describedby="([^"]+)"/.exec(html)?.[1],
  noteId: /<span id="([^"]+)" class="field-(?:error|hint)/.exec(html)?.[1],
})

describe('Field', () => {
  it('links the label to the control and keeps the note out of the label', () => {
    const html = renderToStaticMarkup(
      <Field label="Name" hint="Shown to your team">
        <input />
      </Field>,
    )
    const ids = idsOf(html)
    expect(ids.htmlFor).toBeDefined()
    expect(ids.htmlFor).toBe(ids.controlId)
    expect(ids.describedBy).toBe(ids.noteId)
    expect(/<label[^>]*>[^<]*Shown/.test(html)).toBe(false)
  })

  it('keeps a hidden label as the name of its control', () => {
    const html = renderToStaticMarkup(
      <Field hideLabel label="linux multiplier">
        <input />
      </Field>,
    )
    const ids = idsOf(html)
    expect(html).toContain('<label class="visually-hidden"')
    expect(ids.htmlFor).toBe(ids.controlId)
  })

  it('marks the control invalid and describes it by the error', () => {
    const html = renderToStaticMarkup(
      <Field label="Name" error="Required">
        <input />
      </Field>,
    )
    expect(html).toContain('aria-invalid="true"')
    expect(html).toContain('role="alert"')
    expect(idsOf(html).describedBy).toBe(idsOf(html).noteId)
  })
})
