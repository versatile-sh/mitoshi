const LOOPBACK = new Set(['localhost', '127.0.0.1', '[::1]'])

/** Whether only this machine reaches a server under this host name. */
export const isLoopback = (hostname: string): boolean => LOOPBACK.has(hostname)
