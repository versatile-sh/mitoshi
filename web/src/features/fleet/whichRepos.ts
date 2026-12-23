import { useVariables } from '../../app/variables'

/** How a sentence names what a page is narrowed to: the workflows that are picked, or its one repository, or all that it shows. */
export const useWhichRepos = ():
  | 'this workflow'
  | 'these workflows'
  | 'this repository'
  | 'these repositories' => {
  const { repo, workflow } = useVariables()
  if (workflow.length > 0) return workflow.length === 1 ? 'this workflow' : 'these workflows'
  return repo.length === 1 ? 'this repository' : 'these repositories'
}
