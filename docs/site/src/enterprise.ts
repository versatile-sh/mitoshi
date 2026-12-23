/** The days a server keeps each kind of data until somebody changes them. */
export const keptDays = { runs: 365, audit: 365, e2e: 90, samples: 30, logs: 7 } as const;

/** Five repositories of the example company, and who says that Ana may open each one. */
export const repositories = [
  { name: 'web-shop', github: true, rules: false },
  { name: 'payments', github: true, rules: true },
  { name: 'refunds', github: true, rules: true },
  { name: 'invoices', github: false, rules: true },
  { name: 'payroll', github: false, rules: false },
] as const;

/** Five rows of the record of the example company, oldest first. */
export const record = [
  { at: '09:12', what: 'signIn' },
  { at: '09:13', what: 'opened' },
  { at: '09:40', what: 'refused' },
  { at: '10:05', what: 'changed' },
  { at: '10:06', what: 'exported' },
] as const;
