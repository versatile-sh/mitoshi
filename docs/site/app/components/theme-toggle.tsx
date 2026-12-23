import { useTheme } from 'next-themes';
import { Moon, Sun } from '@/components/icons';
import { useText } from '@/lib/text';

/** The theme switch: one button that sets the other theme; the icon follows the root class. */
export function ThemeToggle() {
  const { setTheme } = useTheme();
  const label = useText().header.theme;
  return (
    <button
      type="button"
      className="icon-button theme-toggle"
      aria-label={label}
      title={label}
      onClick={() => setTheme(document.documentElement.classList.contains('dark') ? 'light' : 'dark')}
    >
      <Sun className="sun" />
      <Moon className="moon" />
    </button>
  );
}
