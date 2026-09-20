// Small, dependency-free "2h ago" / "yesterday" formatter for the
// "Recently opened" badge (BookCard) — real data from BookProgress.opened_at,
// never an invented figure.
export function formatRelativeTime(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return "";

  const diffMs = Date.now() - then;
  const minute = 60_000;
  const hour = 3_600_000;
  const day = 86_400_000;
  const week = day * 7;
  const month = day * 30;

  if (diffMs < minute) return "just now";
  if (diffMs < hour) return `${Math.floor(diffMs / minute)}m ago`;
  if (diffMs < day) return `${Math.floor(diffMs / hour)}h ago`;

  const days = Math.floor(diffMs / day);
  if (days === 1) return "yesterday";
  if (diffMs < week) return `${days} days ago`;

  const weeks = Math.floor(diffMs / week);
  if (diffMs < month) return weeks === 1 ? "1 week ago" : `${weeks} weeks ago`;

  const months = Math.floor(diffMs / month);
  return months === 1 ? "1 month ago" : `${months} months ago`;
}
