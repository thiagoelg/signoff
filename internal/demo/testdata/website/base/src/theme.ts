export type Theme = "light";

export function applyTheme(theme: Theme): void {
  document.documentElement.dataset.theme = theme;
}
