import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Annotation } from "../types";
import AnnotationsPanel from "./AnnotationsPanel";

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
    book: { title: "The Hidden Passage", authors: ["Ada Quill"] },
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

describe("AnnotationsPanel", () => {
  it("explains how to annotate when there's nothing yet", () => {
    renderPanel([]);
    expect(screen.getByText(/Select text to highlight it/)).toBeInTheDocument();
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

  it("copies the notes as Markdown", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    renderPanel([highlight]);
    fireEvent.click(screen.getByRole("button", { name: "Copy Markdown" }));
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining("> a hidden passage"));
    expect(await screen.findByRole("button", { name: "Copied" })).toBeInTheDocument();
  });

  it("closes on Escape, but not while typing a note", () => {
    const props = renderPanel([highlight], "h1");
    fireEvent.keyDown(screen.getByRole("textbox", { name: "Note" }), { key: "Escape" });
    expect(props.onClose).not.toHaveBeenCalled();
    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(props.onClose).toHaveBeenCalled();
  });
});
