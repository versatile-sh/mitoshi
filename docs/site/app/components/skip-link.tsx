import { useLocation } from 'react-router';
import { useText } from '@/lib/text';
import { plainPath } from '../../src/languages';

/** The first focusable element of every page: moves focus to the main landmark. */
export function SkipLink() {
  const { skip } = useText().page;
  const docs = /^\/docs(\/|$)/.test(plainPath(useLocation().pathname));
  return (
    <a
      className="skip-link"
      href={docs ? '#nd-page' : '#main'}
      onClick={(event) => {
        const main = document.getElementById('main') ?? document.getElementById('nd-page') ?? document.querySelector('main');
        if (!main) return;
        event.preventDefault();
        main.setAttribute('tabindex', '-1');
        main.focus();
      }}
    >
      {skip}
    </a>
  );
}
