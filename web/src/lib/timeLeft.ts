// foliate-js estimates reading time from text length (view.js's
// SectionProgress: 1600 bytes a minute) and reports what's left in minutes.

export function formatMinutes(minutes: number): string {
  const m = Math.round(minutes);
  if (m < 1) return "less than a minute";
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const rest = m % 60;
  return rest === 0 ? `${h} h` : `${h} h ${rest} min`;
}
