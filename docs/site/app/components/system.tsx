import { Shot } from '@/components/shot';
import { Card, Part } from '@/kit';
import { Panes } from '@/kit/segmented';
import { screens, type Screen } from '@/lib/shot-files';
import { useText } from '@/lib/text';

const names: Record<Screen, string> = { pipeline: 'Pipeline', failures: 'Failures', insights: 'Insights', home: 'Home' };

/** The dashboard itself: four of its screens in one card, each behind its tab. */
export function System() {
  const text = useText().system;
  return (
    <Part id="system" className="k-wide system" title={text.title}>
      <Card className="system-card">
        <Panes
          className="system-views"
          label={text.choose}
          panes={screens.map((id) => ({
            value: id,
            label: names[id],
            pane: (
              <div className="window">
                <Shot id={id} alt={text.views[id]} />
              </div>
            ),
          }))}
        />
      </Card>
    </Part>
  );
}
