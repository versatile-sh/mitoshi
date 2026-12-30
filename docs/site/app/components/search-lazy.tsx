import { lazy, Suspense, useState } from 'react';
import type { SharedProps } from 'fumadocs-ui/components/dialog/search';

const loadSearch = () => import('./search-dialog');
const SearchDialog = lazy(loadSearch);

/** Starts fetching the search dialog before the first click. */
export const preloadSearch = () => void loadSearch();

/** Mounts the search dialog, and so fetches its code and index client, only once it has been opened. */
export default function LazySearchDialog(props: SharedProps) {
  const [wanted, setWanted] = useState(false);
  if (props.open && !wanted) setWanted(true);
  if (!wanted) return null;
  return (
    <Suspense fallback={null}>
      <SearchDialog {...props} />
    </Suspense>
  );
}
