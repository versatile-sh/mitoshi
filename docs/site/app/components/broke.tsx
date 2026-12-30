import { Shot } from '@/components/shot';
import { Link } from '@/components/site-link';
import { Part } from '@/kit';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

/** The one test that broke, as the dashboard shows it: the page it expected beside the page it got. */
export function Broke() {
  const text = useText().broke;
  return (
    <Part
      id="why"
      className="k-wide broke"
      title={text.title}
      say={
        <>
          {text.text} <Link to={docRoutes.diagnosis}>{text.more}</Link>.
        </>
      }
    >
      <div className="frame">
        <Shot id="test" alt={text.view} sizes="min(91.2vw, 84rem)" />
      </div>
    </Part>
  );
}
