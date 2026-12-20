import { useCallback, useRef, useState } from "react";
import type { HistoryStop } from "../components/HistoryNav";
import type { ReadingHistory } from "../lib/readingHistory";

// Page turns after a jump before the "Back to …" control steps aside: by
// then the reader is reading where they landed. The shortcut still works.
const TURNS_BEFORE_HIDING = 3;

/**
 * Where back and forward lead, for HistoryNav. attach() follows a reader's
 * ReadingHistory; onTurn() counts page turns, so the control shows after a
 * jump and hides once the reader has read on.
 */
export function useHistoryNav<T>(describe: (state: T) => HistoryStop) {
  const [stops, setStops] = useState<{ back?: HistoryStop; forward?: HistoryStop }>({});
  const [visible, setVisible] = useState(false);
  const turns = useRef(0);
  const describeRef = useRef(describe);
  describeRef.current = describe;

  const attach = useCallback((history: ReadingHistory<T>) => {
    const onChange = () => {
      const back = history.peekBack();
      const forward = history.peekForward();
      setStops({
        back: history.canGoBack ? describeRef.current(back as T) : undefined,
        forward: history.canGoForward ? describeRef.current(forward as T) : undefined,
      });
      turns.current = 0;
      setVisible(true);
    };
    history.addEventListener("index-change", onChange);
    return () => history.removeEventListener("index-change", onChange);
  }, []);

  const onTurn = useCallback(() => {
    turns.current += 1;
    if (turns.current >= TURNS_BEFORE_HIDING) setVisible(false);
  }, []);

  return {
    back: visible ? stops.back : undefined,
    forward: visible ? stops.forward : undefined,
    attach,
    onTurn,
  };
}
