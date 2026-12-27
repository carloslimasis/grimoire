import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import BookMenu from "./BookMenu";

function renderMenu() {
  const first = vi.fn();
  const last = vi.fn();
  render(
    <BookMenu
      label="More"
      items={[
        { label: "First", onSelect: first },
        { label: "Last", shortcut: "F", onSelect: last },
      ]}
      buttonClassName=""
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  return { first, last };
}

describe("BookMenu", () => {
  it("focuses the first item and moves with the arrow keys, wrapping round", () => {
    renderMenu();
    const [a, b] = screen.getAllByRole("menuitem");
    expect(a).toHaveFocus();
    fireEvent.keyDown(a, { key: "ArrowDown" });
    expect(b).toHaveFocus();
    fireEvent.keyDown(b, { key: "ArrowDown" });
    expect(a).toHaveFocus();
    fireEvent.keyDown(a, { key: "End" });
    expect(b).toHaveFocus();
  });

  it("keeps its keys from the page behind it", () => {
    renderMenu();
    const onKey = vi.fn();
    document.addEventListener("keydown", onKey);
    fireEvent.keyDown(screen.getAllByRole("menuitem")[0], { key: "ArrowRight" });
    document.removeEventListener("keydown", onKey);
    expect(onKey).not.toHaveBeenCalled();
  });

  it("runs the chosen item and closes", () => {
    const { first, last } = renderMenu();
    // The key hint is not part of the item's name.
    fireEvent.click(screen.getByRole("menuitem", { name: "Last" }));
    expect(last).toHaveBeenCalledOnce();
    expect(first).not.toHaveBeenCalled();
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("closes on Escape, giving the focus back to its button", () => {
    renderMenu();
    fireEvent.keyDown(screen.getAllByRole("menuitem")[0], { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(screen.getByRole("button", { name: "More" })).toHaveFocus();
  });
});
