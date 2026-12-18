;(function () {
  var t = localStorage.getItem('va-theme')
  if (t !== 'light' && t !== 'dark') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  document.documentElement.dataset.theme = t
  document.documentElement.dataset.density = localStorage.getItem('va-density') === 'compact' ? 'compact' : 'comfortable'
})()
