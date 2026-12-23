import { Moon, Sun } from '@/components/icons';
import { useText } from '@/lib/text';
import { switchTheme } from '../../src/theme';

/** The theme switch: one button that sets the other theme; the icon follows the root class. */
export function ThemeToggle() {
  const label = useText().header.theme;
  return (
    <button type="button" className="icon-button theme-toggle" aria-label={label} title={label} onClick={switchTheme}>
      <Sun className="sun" />
      <Moon className="moon" />
    </button>
  );
}
