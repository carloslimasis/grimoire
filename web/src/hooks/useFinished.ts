import { useCallback, useEffect, useRef, useState } from "react";
import { setFinished } from "../api/client";

/**
 * A reader's view of its Book's Finished state (ADR-0009). init() takes the
 * state the book loaded with; reachedEnd() marks it on the last page, once,
 * with a notice to undo; mark() is the manual toggle.
 */
export function useFinished(id: string) {
  // null until the book's state is known: nothing is marked before then.
  const [finished, setState] = useState<boolean | null>(null);
  const [notice, setNotice] = useState(false);
  const finishedRef = useRef(finished);
  finishedRef.current = finished;
  // After an undo, reaching the end again in this visit doesn't re-mark it.
  const undone = useRef(false);

  // biome-ignore lint/correctness/useExhaustiveDependencies: reset per book
  useEffect(() => {
    setState(null);
    setNotice(false);
    undone.current = false;
  }, [id]);

  const mark = useCallback(
    (value: boolean) => {
      setState(value);
      setFinished(id, value).catch(() => setState(!value));
    },
    [id],
  );

  const reachedEnd = useCallback(() => {
    if (finishedRef.current !== false || undone.current) return;
    mark(true);
    setNotice(true);
  }, [mark]);

  const undo = useCallback(() => {
    undone.current = true;
    setNotice(false);
    mark(false);
  }, [mark]);

  const dismissNotice = useCallback(() => setNotice(false), []);

  return { finished, init: setState, mark, reachedEnd, notice, undo, dismissNotice };
}
