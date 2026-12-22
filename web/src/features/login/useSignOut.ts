import { href } from '../../app/route'
import { useLogoutMutation } from './api'

const openLogin = () => {
  location.replace(href({ name: 'login' }))
  location.reload()
}

/** Ends the session on the server, then goes on to the sign-out of the provider, or opens the sign-in page on a fresh load. */
export const useSignOut = (): (() => void) => {
  const [logout] = useLogoutMutation()
  return () => {
    void logout()
      .unwrap()
      .then((next) => (next ? location.assign(next) : openLogin()), openLogin)
  }
}
