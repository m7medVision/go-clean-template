const KEY = "gct.theme";

export type Theme = "light" | "dark";

export function storedTheme(): Theme | null {
  const value = localStorage.getItem(KEY);

  return value === "light" || value === "dark" ? value : null;
}

export function preferredTheme(): Theme {
  const stored = storedTheme();
  if (stored) return stored;

  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

export function applyTheme(theme: Theme) {
  document.documentElement.classList.toggle("dark", theme === "dark");
}

export function setTheme(theme: Theme) {
  localStorage.setItem(KEY, theme);
  applyTheme(theme);
}

export function initTheme() {
  applyTheme(preferredTheme());
}
