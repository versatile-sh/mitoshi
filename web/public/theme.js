;(function () {
  var t = localStorage.getItem('mitoshi-theme')
  if (t !== 'light' && t !== 'dark') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  document.documentElement.dataset.theme = t
  document.documentElement.dataset.density = localStorage.getItem('mitoshi-density') === 'compact' ? 'compact' : 'comfortable'
})()
;(function () {
  var again = 'mitoshi:again'
  var loads = false
  function sheet(link) {
    var tries = Number(link.dataset.tries || 0)
    if (tries > 2) return
    setTimeout(function () {
      var next = link.cloneNode()
      next.dataset.tries = String(tries + 1)
      link.replaceWith(next)
    }, [400, 1600, 5000][tries])
  }
  function script() {
    if (loads) return
    if (Date.now() - Number(sessionStorage.getItem(again) || 0) > 60000) {
      loads = true
      sessionStorage.setItem(again, String(Date.now()))
      setTimeout(function () { location.reload() }, 400)
      return
    }
    var text = document.querySelector('.boot-text')
    if (text) text.textContent = 'The connection dropped before Mitoshi arrived. Reload the page to try again.'
  }
  addEventListener('error', function (e) {
    var t = e.target
    if (!t || !t.getAttribute || t.getAttribute('fetchpriority') !== 'low') return
    if (t.tagName === 'LINK') sheet(t)
    if (t.tagName === 'SCRIPT') script()
  }, true)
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
