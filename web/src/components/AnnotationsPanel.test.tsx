import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { getNotebook, pickVaultDir, saveVaultDir } from "../api/client";
import type { Annotation, NotebookView } from "../types";
import AnnotationsPanel from "./AnnotationsPanel";

vi.mock("../api/client", () => ({
  getNotebook: vi.fn(),
  pickVaultDir: vi.fn(),
  saveVaultDir: vi.fn(),
}));

function notebook(highlights: number, vault: Partial<NotebookView["vault"]> = {}): NotebookView {
  return {
    markdown: highlights
      ? "# The Hidden Passage\n\n> a hidden passage\n"
      : "# The Hidden Passage\n",
    filename: "The Hidden Passage.md",
    highlights,
    vault: { dir: "", can_pick: false, ...vault },
  };
}

beforeEach(() => {
  vi.mocked(getNotebook).mockReset().mockResolvedValue(notebook(1));
  vi.mocked(pickVaultDir).mockReset();
  vi.mocked(saveVaultDir).mockReset().mockResolvedValue(undefined);
});

const at = "2026-12-19T10:00:00Z";
const highlight: Annotation = {
  id: "h1",
  kind: "highlight",
  location: "epubcfi(/6/4!/4/2,/1:0,/1:5)",
  text: "a hidden passage",
  color: "yellow",
  chapter: "Chapter One",
  created_at: at,
  updated_at: at,
};
const bookmark: Annotation = {
  id: "b1",
  kind: "bookmark",
  location: "3",
  created_at: at,
  updated_at: at,
};

function renderPanel(annotations: Annotation[], focusId: string | null = null) {
  const props = {
    bookId: "manning/The_Hidden_Passage.epub",
    saved: 0,
    annotations,
    focusId,
    onFocus: vi.fn(),
    onGo: vi.fn(),
    onUpdate: vi.fn(),
    onRemove: vi.fn(),
    onClose: vi.fn(),
  };
  render(<AnnotationsPanel {...props} />);
  return props;
}

function renderPropsFor(saved: number) {
  return {
    bookId: "manning/The_Hidden_Passage.epub",
    saved,
    annotations: [highlight],
    focusId: null,
    onFocus: vi.fn(),
    onGo: vi.fn(),
    onUpdate: vi.fn(),
    onRemove: vi.fn(),
    onClose: vi.fn(),
  };
}

describe("AnnotationsPanel", () => {
  it("explains how to annotate when there's nothing yet", async () => {
    vi.mocked(getNotebook).mockResolvedValue(notebook(0));
    renderPanel([]);
    expect(screen.getByText(/Select text to highlight it/)).toBeInTheDocument();
    await screen.findByText(/Keep this book's highlights/);
    expect(screen.getByRole("button", { name: "Copy Markdown" })).toBeDisabled();
  });

  it("lists entries under their chapter and goes to one on click", () => {
    const props = renderPanel([highlight, bookmark]);
    expect(screen.getByText("Chapter One")).toBeInTheDocument();
    expect(screen.getByText("Page 3")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Go to highlight: a hidden passage/ }));
    expect(props.onGo).toHaveBeenCalledWith(highlight);
  });

  it("edits a focused entry's note", () => {
    const props = renderPanel([highlight], "h1");
    const note = screen.getByRole("textbox", { name: "Note" });
    expect(note).toHaveFocus();
    fireEvent.change(note, { target: { value: "  Mira finds it  " } });
    fireEvent.click(screen.getByRole("button", { name: "Save note" }));
    expect(props.onUpdate).toHaveBeenCalledWith("h1", { note: "Mira finds it" });
    expect(props.onFocus).toHaveBeenCalledWith(null);
  });

  it("recolours and deletes", () => {
    const props = renderPanel([highlight]);
    fireEvent.click(screen.getByRole("button", { name: "Color blue" }));
    expect(props.onUpdate).toHaveBeenCalledWith("h1", { color: "blue" });
    fireEvent.click(screen.getByRole("button", { name: "Delete highlight" }));
    expect(props.onRemove).toHaveBeenCalledWith("h1");
  });

  it("copies the Book's Notebook as Markdown", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    renderPanel([highlight]);
    const button = screen.getByRole("button", { name: "Copy Markdown" });
    await waitFor(() => expect(button).toBeEnabled());
    fireEvent.click(button);
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining("> a hidden passage"));
    expect(await screen.findByRole("button", { name: "Copied" })).toBeInTheDocument();
  });

  it("fetches the Notebook again after each save", async () => {
    const { rerender } = render(<AnnotationsPanel {...renderPropsFor(0)} />);
    await waitFor(() => expect(getNotebook).toHaveBeenCalledTimes(1));
    rerender(<AnnotationsPanel {...renderPropsFor(1)} />);
    await waitFor(() => expect(getNotebook).toHaveBeenCalledTimes(2));
  });

  it("chooses the Vault Folder with the native chooser", async () => {
    vi.mocked(getNotebook).mockResolvedValue(notebook(1, { can_pick: true }));
    vi.mocked(pickVaultDir).mockResolvedValue("/Users/me/Vault/Books");
    renderPanel([highlight]);
    fireEvent.click(await screen.findByRole("button", { name: "Choose Vault Folder…" }));
    await waitFor(() => expect(saveVaultDir).toHaveBeenCalledWith("/Users/me/Vault/Books"));
    await waitFor(() => expect(getNotebook).toHaveBeenCalledTimes(2));
  });

  it("asks for the path as text without a native chooser", async () => {
    renderPanel([highlight]);
    fireEvent.click(await screen.findByRole("button", { name: "Choose Vault Folder…" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Vault Folder path" }), {
      target: { value: "/Users/me/Vault" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(saveVaultDir).toHaveBeenCalledWith("/Users/me/Vault"));
  });

  it("shows where the Notebook is, or why it wasn't updated, and turns off", async () => {
    vi.mocked(getNotebook).mockResolvedValue(
      notebook(1, { dir: "/Vault/Books", path: "The Hidden Passage.md" }),
    );
    renderPanel([highlight]);
    expect(await screen.findByText("Notebook: The Hidden Passage.md")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Turn off" }));
    await waitFor(() => expect(saveVaultDir).toHaveBeenCalledWith(""));
  });

  it("reports a Notebook that couldn't be written", async () => {
    vi.mocked(getNotebook).mockResolvedValue(
      notebook(1, { dir: "/Vault/Books", error: "markers are missing" }),
    );
    renderPanel([highlight]);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Notebook not updated: markers are missing",
    );
  });

  it("closes on Escape, but not while typing a note", () => {
    const props = renderPanel([highlight], "h1");
    fireEvent.keyDown(screen.getByRole("textbox", { name: "Note" }), { key: "Escape" });
    expect(props.onClose).not.toHaveBeenCalled();
    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(props.onClose).toHaveBeenCalled();
  });
});
