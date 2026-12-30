import { createContext, use, useEffect } from 'react';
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

const Said = createContext('');

function Status() {
  return (
    <p role="status" className="search-status">
      {use(Said)}
    </p>
  );
}

/** The window of the search: it fetches the index of its language while the first word is typed, and says so until the index is there. */
export default function DefaultSearchDialog(props: SharedProps) {
  const { docs } = useText();
  const from = searchFile(languageOf(useLocation().pathname));
  const search = useStaticSearch({ from });
  const { data, isLoading } = search;
  useEffect(
    function fetchTheIndexAhead() {
      void Promise.resolve(staticClient({ from }).search('')).catch(() => undefined);
    },
    [from],
  );
  return (
    <SearchDialog {...search} {...props}>
      <SearchDialogOverlay className="k-veil" />
      <SearchDialogContent className="k-search">
        <SearchDialogHeader>
          <SearchDialogIcon />
          <SearchDialogInput />
          <SearchDialogClose />
        </SearchDialogHeader>
        <Said value={data ? docs.nothing : docs.searching}>
          <SearchDialogList items={data?.items ?? (isLoading ? [] : null)} Empty={Status} />
        </Said>
      </SearchDialogContent>
    </SearchDialog>
  );
}
