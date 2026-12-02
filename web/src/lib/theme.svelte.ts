// Light, dark, or as the system says. The choice is kept per browser and
// applied before the app renders (main.ts), so there is no flash.

export type ThemeChoice = "system" | "dark" | "light";
const KEY = "specola:theme";

function saved(): ThemeChoice {
  try {
    const v = localStorage.getItem(KEY);
    return v === "dark" || v === "light" ? v : "system";
  } catch {
    return "system";
  }
}

export const theme = $state({ choice: saved() });

export function applyTheme() {
  const root = document.documentElement;
  if (theme.choice === "system") root.removeAttribute("data-theme");
  else root.dataset.theme = theme.choice;
  const dark = theme.choice === "dark" || (theme.choice === "system" && !matchMedia("(prefers-color-scheme: light)").matches);
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", dark ? "#0c0c0d" : "#fbfbfa");
}

export function setTheme(c: ThemeChoice) {
  theme.choice = c;
  try {
    if (c === "system") localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, c);
  } catch {
    // Not kept: the system's next time.
  }
  applyTheme();
}

if (typeof window !== "undefined") matchMedia("(prefers-color-scheme: light)").addEventListener("change", applyTheme);
