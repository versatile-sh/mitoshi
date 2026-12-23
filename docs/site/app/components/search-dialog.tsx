import './search-dialog.css';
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
import { useStaticSearch } from 'fumadocs-core/search/client';
import { useLocation } from 'react-router';
import { languageOf, searchFile } from '../../src/languages';

export default function DefaultSearchDialog(props: SharedProps) {
  const search = useStaticSearch({ from: searchFile(languageOf(useLocation().pathname)) });
  return (
    <SearchDialog {...search} {...props}>
      <SearchDialogOverlay className="search-scrim" />
      <SearchDialogContent>
        <SearchDialogHeader>
          <SearchDialogIcon />
          <SearchDialogInput />
          <SearchDialogClose />
        </SearchDialogHeader>
        <SearchDialogList />
      </SearchDialogContent>
    </SearchDialog>
  );
}
