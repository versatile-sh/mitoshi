import { ArrowRight } from '@/components/icons';
import { Link } from '@/components/site-link';
import { CopyCommand } from '@/components/ui';
import { button } from '@/lib/skin';
import { closing } from '@/lib/copy';
import { installCommand, repoUrl } from '@/lib/shared';
import { docRoutes } from '../../src/nav';

/** The last call to action: the install command again, the deploy path and the source. */
export function Closing() {
  return (
    <section className="closing" aria-labelledby="closing-title">
      <div className="frame closing-grid">
        <div>
          <h2 id="closing-title">{closing.title}</h2>
          <p className="lead">{closing.lead}</p>
        </div>
        <div className="closing-actions">
          <CopyCommand command={installCommand} />
          <div className="closing-buttons">
            <Link className={button({ variant: 'secondary' })} to={docRoutes.deploy}>
              Deploy
              <ArrowRight aria-hidden="true" />
            </Link>
            <a className={button({ variant: 'quiet' })} href={repoUrl}>
              View source
            </a>
          </div>
        </div>
      </div>
    </section>
  );
}
