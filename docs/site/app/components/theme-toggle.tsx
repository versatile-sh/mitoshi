import { Moon, Sun } from '@/components/icons';
import { useTheme } from 'next-themes';

/** The theme switch: one button that sets the other theme; the icon follows the root class. */
export function ThemeToggle() {
  const { setTheme } = useTheme();
  return (
    <button
      type="button"
      className="icon-button theme-toggle"
      aria-label="Switch the theme"
      title="Switch the theme"
      onClick={() => setTheme(document.documentElement.classList.contains('dark') ? 'light' : 'dark')}
    >
      <Sun className="sun" aria-hidden="true" />
      <Moon className="moon" aria-hidden="true" />
    </button>
  );
}
