// Decides when a reading position is worth persisting.
//
// Saves are debounced so every page turn doesn't hit the server, but leaving
// must not drop the last page turns: flush() sends whatever is pending
// immediately (with keepalive, so it survives navigation and tab close)
// instead of the pending save being cancelled with the page. Re-reports of
// the position the book was opened at aren't saved.
//
// (Resize-induced position drift used to be handled here too; foliate-js
// anchors its layout across resizes itself, and EpubReaderPage skips the
// re-anchoring relocations — see ADR-0005.)

/** What the Shelf says about a location. */
export interface Place {
  /** How far through the book it is, 0–1. */
  fraction?: number;
  /** The chapter it's in. */
  chapter?: string;
  /** Whole minutes of reading left in that chapter. */
  minutesLeft?: number;
}

export type SaveFn = (location: string, opts: { keepalive: boolean } & Place) => void;

const DEFAULT_DEBOUNCE_MS = 1000;

export class ProgressSaver {
  private pending: { location: string; place: Place } | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private anchorLocation: string | null;

  constructor(
    private readonly save: SaveFn,
    initialLocation: string | null,
    private readonly opts: {
      debounceMs?: number;
    } = {},
  ) {
    this.anchorLocation = initialLocation;
  }

  /** The last position the reader actually navigated to. */
  get anchor(): string | null {
    return this.anchorLocation;
  }

  /**
   * Call on every location the renderer reports, with what is known of it.
   */
  onLocation(location: string, place: Place = {}): void {
    // Re-reports of where the reader already is (e.g. the very first location
    // after opening at the saved position) aren't progress.
    if (location === this.anchorLocation && this.pending === null) return;
    this.anchorLocation = location;
    this.pending = { location, place };
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.send(false), this.opts.debounceMs ?? DEFAULT_DEBOUNCE_MS);
  }

  /** Persist any pending position right now (on leave / tab hide). */
  flush(): void {
    clearTimeout(this.timer);
    this.send(true);
  }

  /** Stop all timers without saving (component teardown after flush). */
  dispose(): void {
    clearTimeout(this.timer);
  }

  private send(keepalive: boolean): void {
    if (this.pending === null) return;
    const { location, place } = this.pending;
    this.pending = null;
    this.save(location, { keepalive, ...place });
  }
}
