;(function () {
  var t = localStorage.getItem('mitoshi-theme')
  if (t !== 'light' && t !== 'dark') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  document.documentElement.dataset.theme = t
  document.documentElement.dataset.density = localStorage.getItem('mitoshi-density') === 'compact' ? 'compact' : 'comfortable'
})()
