import type { ReactNode } from 'react';
import { Link } from '@/components/site-link';
import { cx, Icon } from '@/kit';

export type LinkRow = { id: string; to: string; name: string; say: ReactNode };

/** Rows with thin lines, each one a link to a page: its name, a sentence and a caret. A wide list puts the sentence beside the name. */
export function LinkRows({ rows, heading: Name = 'h3', className }: { rows: LinkRow[]; heading?: 'h3' | 'strong'; className?: string }) {
  return (
    <ul className={cx('rows', className)}>
      {rows.map(({ id, to, name, say }) => (
        <li key={id}>
          <Link to={to} className="row">
            <Name>{name}</Name>
            <p>{say}</p>
            <Icon name="caret-right" />
          </Link>
        </li>
      ))}
    </ul>
  );
}
