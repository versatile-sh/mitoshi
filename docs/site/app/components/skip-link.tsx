import { useText } from '@/lib/text';

/** The first focusable element of every page: moves focus to where its own text begins. */
export function SkipLink() {
  const { skip } = useText().page;
  return (
    <a
      className="skip-link"
      href="#main"
      onClick={(event) => {
        const main = document.getElementById('main');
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
