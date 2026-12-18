// Decides when an EPUB reading position is worth persisting.
//
// Two problems this solves (both reproduced in the usability review):
//
//  1. Layout changes are not reading. When the window resizes, epub.js
//     re-paginates and re-displays the *start* of the current page, which in
//     the new layout lands on an earlier page; each resize step walks the
//     position backwards, and the old code saved every step — so reopening the
//     book landed at the start of the chapter. While a resize is settling,
//     reported locations are ignored and the last position the reader actually
//     navigated to (the anchor) is kept; the caller re-displays the anchor once
//     the layout is stable.
//
//  2. Leaving must not drop the last page turns. Saves are debounced, and the
//     old code cancelled the pending save on unmount. flush() sends whatever is
//     pending immediately (with keepalive, so it survives navigation and tab
//     close).

export type SaveFn = (location: string, opts: { keepalive: boolean }) => void;

const DEFAULT_DEBOUNCE_MS = 1000;
const DEFAULT_SETTLE_MS = 500;

export class ProgressSaver {
  private pending: string | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private settleTimer: ReturnType<typeof setTimeout> | undefined;
  private suppressUntil = 0;
  private anchorLocation: string | null;

  constructor(
    private readonly save: SaveFn,
    initialLocation: string | null,
    private readonly opts: {
      debounceMs?: number;
      settleMs?: number;
      now?: () => number;
    } = {},
  ) {
    this.anchorLocation = initialLocation;
  }

  /** The last position the reader actually navigated to. */
  get anchor(): string | null {
    return this.anchorLocation;
  }

  /** Call on every location the renderer reports. */
  onLocation(location: string): void {
    if (this.now() < this.suppressUntil) return;
    // Re-reports of where the reader already is (e.g. the very first location
    // after opening at the saved position) aren't progress.
    if (location === this.anchorLocation && this.pending === null) return;
    this.anchorLocation = location;
    this.pending = location;
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.send(false), this.opts.debounceMs ?? DEFAULT_DEBOUNCE_MS);
  }

  /**
   * Call on every window resize. Locations reported until the layout has been
   * stable for settleMs are ignored; onSettled then runs once, so the caller
   * can re-display the anchor (and the re-display's own location report is
   * ignored too, via the extra settle window).
   */
  onResize(onSettled: (anchor: string | null) => void): void {
    const settleMs = this.opts.settleMs ?? DEFAULT_SETTLE_MS;
    this.suppressUntil = this.now() + settleMs * 2;
    clearTimeout(this.settleTimer);
    this.settleTimer = setTimeout(() => {
      this.suppressUntil = this.now() + settleMs;
      onSettled(this.anchorLocation);
    }, settleMs);
  }

  /** Persist any pending position right now (on leave / tab hide). */
  flush(): void {
    clearTimeout(this.timer);
    this.send(true);
  }

  /** Stop all timers without saving (component teardown after flush). */
  dispose(): void {
    clearTimeout(this.timer);
    clearTimeout(this.settleTimer);
  }

  private send(keepalive: boolean): void {
    if (this.pending === null) return;
    const location = this.pending;
    this.pending = null;
    this.save(location, { keepalive });
  }

  private now(): number {
    return (this.opts.now ?? Date.now)();
  }
}
