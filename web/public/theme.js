;(function () {
  var t = localStorage.getItem('mitoshi-theme')
  if (t !== 'light' && t !== 'dark') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  document.documentElement.dataset.theme = t
  document.documentElement.dataset.density = localStorage.getItem('mitoshi-density') === 'compact' ? 'compact' : 'comfortable'
})()
;(function () {
  var asked = false
  var typed = ''
  function hear(e) {
    var key = e.key || ''
    var held = e.ctrlKey || e.metaKey
    if (held && key.toLowerCase() === 'k') asked = true
    else if (!asked || held || e.altKey || e.target !== document.body) return
    else if (key === 'Escape') asked = false
    else if (key === 'Backspace') typed = typed.slice(0, -1)
    else if (key.length === 1) typed += key
    else return
    if (!asked) typed = ''
    e.preventDefault()
  }
  addEventListener('keydown', hear)
  addEventListener('takekeys', function (e) {
    removeEventListener('keydown', hear)
    if (asked) e.detail(typed)
  }, { once: true })
})()
