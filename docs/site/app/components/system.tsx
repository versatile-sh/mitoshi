import { Shot } from '@/components/shot';
import { screens, type Screen } from '@/lib/shot-files';
import { useText } from '@/lib/text';

const names: Record<Screen, string> = { pipeline: 'Pipeline', failures: 'Failures', insights: 'Insights', home: 'Home' };

/** The dashboard itself: four of its screens in one window, chosen by a row of tabs that works before any script runs. */
export function System() {
  const text = useText().system;
  return (
    <div id="system" className="system">
      <h2 className="sr-only">{text.title}</h2>
      <fieldset className="views">
        <legend className="sr-only">{text.choose}</legend>
        <div className="view-tabs">
          {screens.map((id, index) => (
            <label key={id}>
              <input type="radio" name="view" value={id} defaultChecked={index === 0} />
              {names[id]}
            </label>
          ))}
        </div>
        <div className="window">
          {screens.map((id) => (
            <div key={id} className="view" data-view={id}>
              <Shot id={id} alt={text.views[id]} />
            </div>
          ))}
        </div>
      </fieldset>
    </div>
  );
}
