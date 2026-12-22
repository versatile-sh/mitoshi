const find = (id) => document.getElementById(id)

find('rows').append(
  ...Array.from({ length: 60 }, (_, i) => {
    const li = document.createElement('li')
    li.id = `row-${i + 1}`
    li.textContent = `Row ${i + 1}`
    return li
  }),
)

class StatusCard extends HTMLElement {
  constructor() {
    super()
    const root = this.attachShadow({ mode: 'open' })
    const shared = new CSSStyleSheet()
    shared.replaceSync('b { color: rgb(0, 120, 0) }')
    root.adoptedStyleSheets = [shared]
    root.innerHTML =
      '<style>:host { display: block; padding: 8px; background: rgb(240, 240, 255) }</style><b>Status</b> <slot></slot> <button>Refresh</button>'
  }
}
customElements.define('status-card', StatusCard)

const added = document.createElement('style')
document.head.append(added)
added.sheet.insertRule('#sheeted { color: rgb(120, 0, 120) }')
for (const sheet of document.styleSheets)
  if (sheet.href?.endsWith('/gallery.css')) sheet.insertRule('h1 { color: rgb(1, 2, 3) }', 1)

const pen = find('canvas').getContext('2d')
pen.fillStyle = 'tomato'
pen.fillRect(0, 0, 80, 40)

find('more').addEventListener('click', () => {
  find('dialog').close()
})
console.log('ready', { rows: 60 })
console.info('\u001b[31mcoloured\u001b[0m <b>text</b>')
setTimeout(() => {
  throw new TypeError('late failure')
}, 0)
fetch('/api/nothing?token=abc123').then((r) => console.error('nothing here', r.status))
fetch('http://127.0.0.1:1/refused').catch((e) => console.warn(e.message))
