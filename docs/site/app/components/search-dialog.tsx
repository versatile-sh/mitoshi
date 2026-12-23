import './search-dialog.css';
import { useEffect } from 'react';
import {
  SearchDialog,
  SearchDialogClose,
  SearchDialogContent,
  SearchDialogHeader,
  SearchDialogIcon,
  SearchDialogInput,
  SearchDialogList,
  SearchDialogOverlay,
  type SharedProps,
} from 'fumadocs-ui/components/dialog/search';
import { staticClient, useStaticSearch } from 'fumadocs-core/search/client/orama-static';
import { useLocation } from 'react-router';
import { useText } from '@/lib/text';
import { languageOf, searchFile } from '../../src/languages';

/** The window of the search: it fetches the index of its language while the first word is typed, and says so until the index is there. */
export default function DefaultSearchDialog(props: SharedProps) {
  const { docs } = useText();
  const from = searchFile(languageOf(useLocation().pathname));
  const search = useStaticSearch({ from });
  const { data, isLoading } = search;
  useEffect(() => void Promise.resolve(staticClient({ from }).search('')).catch(() => undefined), [from]);
  return (
    <SearchDialog {...search} {...props}>
      <SearchDialogOverlay className="search-scrim" />
      <SearchDialogContent>
        <SearchDialogHeader>
          <SearchDialogIcon />
          <SearchDialogInput />
          <SearchDialogClose />
        </SearchDialogHeader>
        <SearchDialogList
          items={data?.items ?? (isLoading ? [] : null)}
          Empty={() => (
            <p role="status" className="search-status">
              {data ? docs.nothing : docs.searching}
            </p>
          )}
        />
      </SearchDialogContent>
    </SearchDialog>
  );
}
