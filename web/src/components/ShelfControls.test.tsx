import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import ShelfControls, { type ShelfFilters } from "./ShelfControls";

function renderControls({
  platforms = ["leanpub", "manning"],
  formats = ["epub", "pdf"],
  filters = {},
}: {
  platforms?: string[];
  formats?: string[];
  filters?: Partial<ShelfFilters>;
} = {}) {
  const onFilter = vi.fn();
  const onView = vi.fn();
  render(
    <ShelfControls
      platforms={platforms}
      formats={formats}
      filters={{ status: "all", platform: null, format: null, ...filters }}
      onFilter={onFilter}
      sort="recent"
      group="none"
      onView={onView}
    />,
  );
  return { onFilter, onView };
}

const openFilter = () => fireEvent.click(screen.getByRole("button", { name: /^Filter/ }));

describe("ShelfControls", () => {
  it("reports each filter as a patch, and 'all' as none", () => {
    const { onFilter } = renderControls({ filters: { platform: "manning", format: "pdf" } });
    fireEvent.click(screen.getByRole("radio", { name: "Unread" }));
    expect(onFilter).toHaveBeenLastCalledWith({ status: "unread" });
    fireEvent.change(screen.getByRole("combobox", { name: "Platform" }), {
      target: { value: "leanpub" },
    });
    expect(onFilter).toHaveBeenLastCalledWith({ platform: "leanpub" });
    fireEvent.change(screen.getByRole("combobox", { name: "Platform" }), { target: { value: "" } });
    expect(onFilter).toHaveBeenLastCalledWith({ platform: null });
    openFilter();
    fireEvent.click(screen.getByRole("radio", { name: "EPUB" }));
    expect(onFilter).toHaveBeenLastCalledWith({ format: "epub" });
  });

  it("reports sort and grouping together, as they are saved", () => {
    const { onView } = renderControls();
    fireEvent.change(screen.getByRole("combobox", { name: "Sort by" }), {
      target: { value: "title" },
    });
    expect(onView).toHaveBeenLastCalledWith({ sort: "title", group: "none" });
    openFilter();
    fireEvent.click(screen.getByRole("radio", { name: "By platform" }));
    expect(onView).toHaveBeenLastCalledWith({ sort: "recent", group: "platform" });
  });

  it("names the format filter that is on while the menu is closed", () => {
    renderControls({ filters: { format: "pdf" } });
    expect(screen.getByRole("button", { name: "Filter PDF" })).toBeInTheDocument();
  });

  it("doesn't offer a choice of one", () => {
    renderControls({ platforms: ["manning"], formats: ["epub"] });
    expect(screen.queryByRole("combobox", { name: "Platform" })).toBeNull();
    openFilter();
    expect(screen.queryByRole("radio", { name: "EPUB" })).toBeNull();
  });

  it("closes the menu on Escape and on a click outside", () => {
    renderControls();
    openFilter();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("group", { name: "Filter" })).toBeNull();
    openFilter();
    fireEvent.pointerDown(document.body);
    expect(screen.queryByRole("group", { name: "Filter" })).toBeNull();
  });
});
