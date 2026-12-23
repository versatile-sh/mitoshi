/** True while a page has nothing to show and its answer is on its way: a skeleton belongs there, also after a failure or another choice, and never to a page that is read again. */
export const useFirstLoad = (isLoading: boolean, hasData: boolean): boolean => isLoading && !hasData
