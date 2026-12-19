import { useEffect, useRef, useState } from "react";
import { getNotebook, pickVaultDir, saveVaultDir } from "../api/client";
import { useI18n } from "../i18n";
import { HIGHLIGHT_COLORS, sortAnnotations } from "../lib/annotations";
import type { Annotation, HighlightColor, NotebookView } from "../types";
import { BookmarkIcon } from "./icons";

const COLORS = Object.keys(HIGHLIGHT_COLORS) as HighlightColor[];

const smallButton =
  "rounded px-1.5 py-0.5 text-[11.5px] text-ink-500 transition hover:bg-parchment-200/70 hover:text-ink-900 dark:text-parchment-dark-500 dark:hover:bg-midnight-800 dark:hover:text-parchment-dark-100";

function AnnotationItem({
  a,
  editing,
  onEdit,
  onGo,
  onUpdate,
  onRemove,
}: {
  a: Annotation;
  editing: boolean;
  onEdit: (id: string | null) => void;
  onGo: (a: Annotation) => void;
  onUpdate: (id: string, patch: Partial<Annotation>) => void;
  onRemove: (id: string) => void;
}) {
  const [draft, setDraft] = useState(a.note ?? "");
  const ref = useRef<HTMLLIElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (!editing) return;
    setDraft(a.note ?? "");
    ref.current?.scrollIntoView?.({ block: "nearest" });
    textareaRef.current?.focus();
  }, [editing, a.note]);

  const { t: m } = useI18n();
  const t = m.annotations;
  const label = a.kind === "bookmark" ? t.bookmark : t.highlight;
  return (
    <li ref={ref} className="border-b border-parchment-200 px-4 py-3 dark:border-midnight-600">
      <button
        type="button"
        onClick={() => onGo(a)}
        aria-label={t.goTo(label, a.text ?? a.location)}
        className="flex w-full gap-2.5 text-left"
      >
        {a.kind === "highlight" ? (
          <span
            aria-hidden="true"
            className="mt-1 h-3 w-1 flex-none rounded-full"
            style={{ background: HIGHLIGHT_COLORS[a.color ?? "yellow"] }}
          />
        ) : (
          <BookmarkIcon
            filled
            className="mt-0.5 h-3.5 w-3.5 flex-none text-arcane-500 dark:text-arcane-300"
          />
        )}
        <span className="line-clamp-4 text-[13px] leading-snug text-ink-900 dark:text-parchment-dark-100">
          {a.text || (/^\d+$/.test(a.location) ? t.page(a.location) : label)}
        </span>
      </button>

      {editing ? (
        <div className="mt-2 flex flex-col gap-2">
          <textarea
            ref={textareaRef}
            aria-label={t.note}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            rows={3}
            placeholder={t.notePlaceholder}
            className="w-full resize-y rounded-lg border border-parchment-200 bg-white p-2 text-[13px] text-ink-900 focus:border-arcane-500 focus:outline-none dark:border-midnight-600 dark:bg-midnight-800 dark:text-parchment-dark-100"
          />
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={() => {
                onUpdate(a.id, { note: draft.trim() || undefined });
                onEdit(null);
              }}
              className="rounded-md bg-arcane-500 px-2.5 py-1 text-[12px] font-medium text-parchment-100 hover:bg-arcane-600 dark:bg-arcane-300 dark:text-midnight-900"
            >
              {t.saveNote}
            </button>
            <button type="button" onClick={() => onEdit(null)} className={smallButton}>
              {m.common.cancel}
            </button>
          </div>
        </div>
      ) : (
        a.note && (
          <p className="mt-1.5 whitespace-pre-wrap pl-3.5 text-[12.5px] text-ink-700 dark:text-parchment-dark-300">
            {a.note}
          </p>
        )
      )}

      <div className="mt-1.5 flex items-center gap-1 pl-3">
        {a.kind === "highlight" &&
          COLORS.map((c) => (
            <button
              key={c}
              type="button"
              aria-label={t.color(t.colors[c])}
              aria-pressed={a.color === c}
              onClick={() => onUpdate(a.id, { color: c })}
              className="h-3.5 w-3.5 rounded-full border border-black/10 aria-pressed:ring-2 aria-pressed:ring-arcane-500"
              style={{ background: HIGHLIGHT_COLORS[c] }}
            />
          ))}
        {!editing && (
          <button type="button" onClick={() => onEdit(a.id)} className={smallButton}>
            {a.note ? t.editNote : t.addNote}
          </button>
        )}
        <button
          type="button"
          onClick={() => onRemove(a.id)}
          aria-label={t.deleteKind(label)}
          className={smallButton}
        >
          {m.common.delete}
        </button>
      </div>
    </li>
  );
}

// Where the Book's Notebook goes (ADR-0008): choosing the Vault Folder in
// the user's Obsidian vault, and how the Notebook's copy there stands. The
// desktop app picks the folder with the OS's dialog; elsewhere (the dev
// server) the path is typed.
function VaultSection({
  vault,
  onChanged,
}: {
  vault: NotebookView["vault"];
  onChanged: () => void;
}) {
  const [typing, setTyping] = useState(false);
  const [path, setPath] = useState("");
  const [error, setError] = useState<string | null>(null);
  const t = useI18n().t.annotations;

  const save = async (dir: string) => {
    setError(null);
    try {
      await saveVaultDir(dir);
      setTyping(false);
      onChanged();
    } catch {
      setError(t.vaultFolderInvalid);
    }
  };
  const choose = async () => {
    if (!vault.can_pick) {
      setPath(vault.dir);
      setTyping(true);
      return;
    }
    try {
      const dir = await pickVaultDir();
      if (dir) await save(dir);
    } catch {
      setError(t.folderChooserFailed);
    }
  };

  return (
    <section
      aria-label={t.vault}
      className="border-t border-parchment-200 px-4 py-3 text-[12px] leading-relaxed text-ink-500 dark:border-midnight-600 dark:text-parchment-dark-500"
    >
      {vault.dir === "" ? (
        <p>{t.vaultIntro}</p>
      ) : (
        <>
          <p className="truncate" title={vault.dir}>
            {t.vaultFolder}{" "}
            <span className="text-ink-700 dark:text-parchment-dark-300">{vault.dir}</span>
          </p>
          {vault.error ? (
            <p role="alert" className="text-amber-700 dark:text-amber-400">
              {t.notebookNotUpdated(vault.error)}
            </p>
          ) : (
            <p className="truncate" title={vault.path}>
              {vault.path ? t.notebookAt(vault.path) : t.noNotebookYet}
            </p>
          )}
        </>
      )}
      {typing ? (
        <form
          className="mt-1.5 flex gap-1"
          onSubmit={(e) => {
            e.preventDefault();
            void save(path);
          }}
        >
          <input
            aria-label={t.vaultFolderPath}
            value={path}
            onChange={(e) => setPath(e.target.value)}
            placeholder={t.vaultFolderPlaceholder}
            className="min-w-0 flex-1 rounded border border-parchment-200 bg-transparent px-1.5 py-0.5 text-ink-900 dark:border-midnight-600 dark:text-parchment-dark-100"
          />
          <button type="submit" className={smallButton}>
            {t.save}
          </button>
          <button type="button" onClick={() => setTyping(false)} className={smallButton}>
            {t.cancel}
          </button>
        </form>
      ) : (
        <div className="mt-1 flex gap-1">
          <button type="button" onClick={choose} className={smallButton}>
            {vault.dir === "" ? t.chooseVaultFolder : t.changeVaultFolder}
          </button>
          {vault.dir !== "" && (
            <button type="button" onClick={() => void save("")} className={smallButton}>
              {t.turnOffVault}
            </button>
          )}
        </div>
      )}
      {error && (
        <p role="alert" className="mt-1 text-amber-700 dark:text-amber-400">
          {error}
        </p>
      )}
    </section>
  );
}

// The book's bookmarks, highlights and notes as a drawer over the right edge
// of the reading area, in reading order and grouped by chapter. "Copy
// Markdown" and "Download .md" give the Book's Notebook — the same file the
// Reader keeps in the Vault Folder, generated by the server and fetched again
// after every save (`saved`). `focusId` opens one entry's note for editing (a
// click on a highlight in the text, or "Add note" from the selection menu).
export default function AnnotationsPanel({
  bookId,
  saved,
  annotations,
  focusId,
  onFocus,
  onGo,
  onUpdate,
  onRemove,
  onClose,
}: {
  bookId: string;
  saved: number;
  annotations: Annotation[];
  focusId: string | null;
  onFocus: (id: string | null) => void;
  onGo: (a: Annotation) => void;
  onUpdate: (id: string, patch: Partial<Annotation>) => void;
  onRemove: (id: string) => void;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const { t: m } = useI18n();
  const t = m.annotations;
  const [notebook, setNotebook] = useState<NotebookView | null>(null);
  const [vaultChanged, setVaultChanged] = useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: saved and vaultChanged are refresh triggers
  useEffect(() => {
    let cancelled = false;
    getNotebook(bookId)
      .then((view) => {
        if (!cancelled) setNotebook(view);
      })
      .catch(() => {
        // No Notebook (annotations unavailable): the export buttons stay off.
      });
    return () => {
      cancelled = true;
    };
  }, [bookId, saved, vaultChanged]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !(e.target as HTMLElement | null)?.closest?.("textarea")) onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const copy = async () => {
    if (!notebook) return;
    try {
      await navigator.clipboard.writeText(notebook.markdown);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard refused (no permission): Download still works.
    }
  };
  const download = () => {
    if (!notebook) return;
    const url = URL.createObjectURL(new Blob([notebook.markdown], { type: "text/markdown" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = notebook.filename;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  const sorted = sortAnnotations(annotations);
  let chapter: string | undefined;

  return (
    <aside
      aria-label={m.reader.annotations}
      className="absolute inset-y-0 right-0 z-20 flex w-96 max-w-[90vw] flex-col border-l border-parchment-200 bg-white shadow-xl dark:border-midnight-600 dark:bg-midnight-700"
    >
      <div className="flex items-center justify-between gap-2 border-b border-parchment-200 px-4 py-3 dark:border-midnight-600">
        <span className="text-[13px] font-semibold text-ink-900 dark:text-parchment-dark-100">
          {t.title}
        </span>
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={copy}
            disabled={!notebook?.highlights}
            className={smallButton}
          >
            {copied ? t.copied : t.copyMarkdown}
          </button>
          <button
            type="button"
            onClick={download}
            disabled={!notebook?.highlights}
            className={smallButton}
          >
            {t.downloadMarkdown}
          </button>
          <button type="button" onClick={onClose} className={smallButton}>
            {m.common.close}
          </button>
        </div>
      </div>
      {sorted.length === 0 ? (
        <p className="px-4 py-4 text-[13px] leading-relaxed text-ink-500 dark:text-parchment-dark-500">
          {t.emptyBefore} <kbd className="font-sans font-semibold">B</kbd> {t.emptyAfter}
        </p>
      ) : (
        <ul className="flex-1 overflow-y-auto">
          {sorted.map((a) => {
            const heading = a.chapter && a.chapter !== chapter ? a.chapter : null;
            if (heading) chapter = heading;
            return [
              heading && (
                <li
                  key={`h-${a.id}`}
                  className="bg-parchment-100 px-4 py-1.5 text-[11px] font-semibold uppercase tracking-[0.12em] text-ink-500 dark:bg-midnight-800 dark:text-parchment-dark-500"
                >
                  {heading}
                </li>
              ),
              <AnnotationItem
                key={a.id}
                a={a}
                editing={focusId === a.id}
                onEdit={onFocus}
                onGo={onGo}
                onUpdate={onUpdate}
                onRemove={onRemove}
              />,
            ];
          })}
        </ul>
      )}
      {notebook && (
        <VaultSection vault={notebook.vault} onChanged={() => setVaultChanged((n) => n + 1)} />
      )}
    </aside>
  );
}
