import { lazy, Suspense, useState } from 'react';
import type { SharedProps } from 'fumadocs-ui/components/dialog/search';

const Dialog = lazy(() => import('./search-dialog'));

/** The search dialog: its code and the search index load on the first open, not with the page. */
export default function SearchDialog(props: SharedProps) {
  const [armed, setArmed] = useState(false);
  if (props.open && !armed) setArmed(true);
  return armed ? (
    <Suspense fallback={null}>
      <Dialog {...props} />
    </Suspense>
  ) : null;
}
