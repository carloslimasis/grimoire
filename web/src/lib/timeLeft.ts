// foliate-js estimates reading time from text length (view.js's
// SectionProgress: 1600 bytes a minute) and reports what's left in minutes.

import en, { type Messages } from "../i18n/en";

// "min" and "h" read the same in both Interface Languages.
export function formatMinutes(minutes: number, t: Messages["time"] = en.time): string {
  const m = Math.round(minutes);
  if (m < 1) return t.lessThanAMinute;
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const rest = m % 60;
  return rest === 0 ? `${h} h` : `${h} h ${rest} min`;
}
