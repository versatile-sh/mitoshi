const chosen = 'theme';

/** Runs before the first paint: the root is dark when the reader chose it or, without a choice, when the system is, and follows both from then on. */
export const themeScript = `(() => {
  const system = matchMedia('(prefers-color-scheme: dark)');
  const follow = () => {
    let theme;
    try {
      theme = localStorage.getItem('${chosen}');
    } catch {}
    document.documentElement.classList.toggle('dark', theme === 'dark' || (theme !== 'light' && system.matches));
  };
  follow();
  system.addEventListener('change', follow);
  addEventListener('storage', follow);
})();`;

/** Turns the page to its other theme and keeps the choice, where the browser lets a page keep something. */
export function switchTheme() {
  const dark = document.documentElement.classList.toggle('dark');
  try {
    localStorage.setItem(chosen, dark ? 'dark' : 'light');
  } catch {}
}
