// Back and forward after a jump (ROADMAP item 12), shared by both readers.
//
// It mirrors foliate-js's own History (view.js), so the EPUB reader can swap
// it in for view.history: foliate pushes a state on every jump (goTo,
// goToFraction, link clicks) and replaces the current one as the reader turns
// pages, so "back" returns to where the reader actually was. foliate's copy
// keeps its entries private; this one can also say where back and forward
// lead, for the "Back to …" control. The PDF reader drives it with page
// numbers.

type Same<T> = (a: T, b: T) => boolean;

// foliate's rule: the same value, or two {fraction} states at the same point.
function sameState<T>(a: T, b: T): boolean {
  if (a === b) return true;
  const fa = (a as { fraction?: unknown } | null)?.fraction;
  const fb = (b as { fraction?: unknown } | null)?.fraction;
  return typeof fa === "number" && fa === fb;
}

export class ReadingHistory<T> extends EventTarget {
  #entries: T[] = [];
  #index = -1;
  #same: Same<T>;

  constructor(same: Same<T> = sameState) {
    super();
    this.#same = same;
  }

  /** Records a jump to x, dropping anything ahead of the current entry. */
  pushState(x: T) {
    const current = this.#entries[this.#index];
    if (this.#index >= 0 && this.#same(current as T, x)) return;
    this.#entries[++this.#index] = x;
    this.#entries.length = this.#index + 1;
    this.dispatchEvent(new Event("index-change"));
  }

  /** Updates where the reader is now, as they turn pages. */
  replaceState(x: T) {
    if (this.#index >= 0) this.#entries[this.#index] = x;
  }

  back() {
    if (!this.canGoBack) return;
    this.#move(-1);
  }

  forward() {
    if (!this.canGoForward) return;
    this.#move(1);
  }

  get canGoBack(): boolean {
    return this.#index > 0;
  }

  get canGoForward(): boolean {
    return this.#index < this.#entries.length - 1;
  }

  /** Where back would lead, if anywhere. */
  peekBack(): T | undefined {
    return this.canGoBack ? this.#entries[this.#index - 1] : undefined;
  }

  /** Where forward would lead, if anywhere. */
  peekForward(): T | undefined {
    return this.canGoForward ? this.#entries[this.#index + 1] : undefined;
  }

  clear() {
    this.#entries = [];
    this.#index = -1;
    this.dispatchEvent(new Event("index-change"));
  }

  #move(step: 1 | -1) {
    this.#index += step;
    const state = this.#entries[this.#index];
    this.dispatchEvent(new CustomEvent("popstate", { detail: { state } }));
    this.dispatchEvent(new Event("index-change"));
  }
}
