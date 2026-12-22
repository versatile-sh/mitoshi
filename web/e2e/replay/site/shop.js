const money = (cents) => `€${(cents / 100).toFixed(2)}`

const ask = async (path, options) => {
  const answer = await fetch(path, options)
  if (!answer.ok) throw new Error(`${path} answered ${answer.status}`)
  return answer.json()
}

const row = ({ name, note, picture, cents }) => {
  const li = document.createElement('li')
  const img = Object.assign(new Image(), { src: picture, alt: '' })
  const text = document.createElement('span')
  const small = document.createElement('small')
  const price = document.createElement('span')
  text.append(name, small)
  small.textContent = note
  price.className = 'price'
  price.textContent = money(cents)
  li.append(img, text, price)
  return li
}

const { items } = await ask('/api/cart')
document.querySelector('#items').replaceChildren(...items.map(row))
const total = items.reduce((sum, i) => sum + i.cents, 0)
document.querySelector('#subtotal').textContent = money(total)
document.querySelector('#total').textContent = money(total)
ask('/api/offers').catch((error) => console.warn('No offers today:', error.message))

const form = document.querySelector('#pay')
const status = document.querySelector('#status')

const tell = (text) => {
  status.hidden = false
  status.textContent = text
}

form.addEventListener('submit', async (event) => {
  event.preventDefault()
  form.querySelector('button').disabled = true
  tell('Payment pending')
  const { id } = await ask('/api/payments', { method: 'POST', body: JSON.stringify({ cents: total }) })
  console.info('Payment %s sent', id)
  for (let tries = 1; ; tries++) {
    await new Promise((done) => setTimeout(done, 900))
    try {
      const { state } = await ask(`/api/payments/${id}`)
      if (state === 'accepted') return tell('Payment accepted')
      console.warn(`Payment ${id} is still ${state} after ${tries} checks`)
    } catch (error) {
      console.error(error)
    }
  }
})
