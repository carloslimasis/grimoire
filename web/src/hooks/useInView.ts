import { useEffect, useRef, useState, type RefObject } from "react";

// useInView reports once an element has scrolled near the viewport, and
// then stops observing — used to defer PDF thumbnail generation (real
// work: a pdf.js page render) until a card is actually about to be seen,
// rather than doing it for every book in a library on first paint.
export function useInView<T extends Element>(): [RefObject<T | null>, boolean] {
  const ref = useRef<T | null>(null);
  const [inView, setInView] = useState(false);

  useEffect(() => {
    if (inView) return;
    const el = ref.current;
    if (!el) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setInView(true);
        }
      },
      { rootMargin: "200px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [inView]);

  return [ref, inView];
}
