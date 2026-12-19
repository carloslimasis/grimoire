import { useEffect, useRef, useState } from "react";
import { useI18n } from "../i18n";

// A book image, enlarged over the page. It opens fitted to the screen; a click
// on the image toggles its natural size (scrollable), and Escape, the close
// button or a click on the backdrop dismisses it.
export default function ImageLightbox({
  src,
  alt,
  onClose,
}: {
  src: string;
  alt: string;
  onClose: () => void;
}) {
  const [actualSize, setActualSize] = useState(false);
  const closeRef = useRef<HTMLButtonElement>(null);
  const { t } = useI18n();

  // Focus moves into the dialog (out of the book's frame, if it was there).
  useEffect(() => closeRef.current?.focus(), []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    // biome-ignore lint/a11y/useKeyWithClickEvents: Escape closes it (above); the backdrop click is a mouse convenience.
    <div
      role="dialog"
      aria-modal="true"
      aria-label={alt ? t.image.labelWithAlt(alt) : t.image.label}
      onClick={onClose}
      className={`absolute inset-0 z-40 flex bg-black/85 p-6 ${
        actualSize ? "items-start justify-start overflow-auto" : "items-center justify-center"
      }`}
    >
      <button
        ref={closeRef}
        type="button"
        onClick={onClose}
        className="absolute right-4 top-4 z-10 rounded-full bg-white/15 px-3 py-1.5 text-[12.5px] font-medium text-white hover:bg-white/25"
      >
        {t.common.close}
      </button>
      <button
        type="button"
        aria-label={actualSize ? t.image.fit : t.image.actualSize}
        onClick={(e) => {
          e.stopPropagation();
          setActualSize((v) => !v);
        }}
        className={actualSize ? "m-auto cursor-zoom-out" : "cursor-zoom-in"}
      >
        <img
          src={src}
          alt={alt}
          className={
            actualSize ? "max-w-none" : "max-h-[calc(100vh-6rem)] max-w-full object-contain"
          }
        />
      </button>
    </div>
  );
}
