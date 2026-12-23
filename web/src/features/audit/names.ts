/** The same words with a capital letter at the start. */
export const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

const BARE_ID = /^[^/@]*\d[^/@]*$/

const LONGEST_ID = 14

/** An id that fits a sentence: a long one loses its end. */
export const shortId = (id: string): string =>
  id.length > LONGEST_ID ? `${id.slice(0, LONGEST_ID - 4)}…` : id

/** The login behind the id of the provider, as the person writes it, or what stands before the `@` of an address. An id alone is called an account. */
export const loginIn = (id: string): string => {
  if (BARE_ID.test(id)) return `the account ${shortId(id)}`
  const login = id.slice(id.lastIndexOf('/') + 1) || id
  return login.includes('@') ? login.slice(0, login.indexOf('@')) || login : login
}

/** The name to call a person by in a sentence: the login with a capital letter, or the account of an id alone. */
export const nameIn = (id: string): string => (BARE_ID.test(id) ? loginIn(id) : capital(loginIn(id)))
