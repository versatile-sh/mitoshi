import { LinkRows } from '@/components/link-rows';
import { Inline } from '@/components/ui';
import { useText } from '@/lib/text';
import { starts } from '../../src/nav';

/** The six starting points of the docs home: each is a direct path to a result you can check. */
export function StartCards() {
  const text = useText().docs.starts;
  return <LinkRows className="not-prose" heading="strong" rows={starts.map(([id, to]) => ({ id, to, name: text[id].name, say: <Inline text={text[id].text} /> }))} />;
}
