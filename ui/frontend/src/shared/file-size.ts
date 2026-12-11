/**
 * File size formatting shared by the app UI and the theme runtime.
 *
 * Both surfaces must agree on one rule: 1024-based units, one decimal below 10
 * and none from 10 up, with the separators of the given locale. The theme
 * runtime is bundled on its own and cannot import `format.ts` (it pulls the UI
 * i18n and localStorage), so the rule lives in this dependency-free module.
 */
const UNITS = ["B", "KB", "MB", "GB", "TB"];

export function formatFileSize(bytes: number, locale: string): string {
  const value = Number(bytes) || 0;
  if (value <= 0) {
    return "";
  }
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < UNITS.length - 1) {
    size /= 1024;
    unit++;
  }
  const digits = size >= 10 || unit === 0 ? 0 : 1;
  const number = new Intl.NumberFormat(locale, {
    maximumFractionDigits: digits,
    minimumFractionDigits: digits,
  }).format(size);
  return `${number} ${UNITS[unit]}`;
}
