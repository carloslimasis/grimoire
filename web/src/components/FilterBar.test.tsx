import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import FilterBar from "./FilterBar";

describe("FilterBar", () => {
  it("renders an 'All platforms' chip plus one per platform and format", () => {
    render(
      <FilterBar
        platforms={["manning", "leanpub"]}
        formats={["epub", "pdf"]}
        activePlatform={null}
        onPlatformChange={vi.fn()}
        activeFormat={null}
        onFormatChange={vi.fn()}
      />,
    );

    expect(screen.getByRole("button", { name: "All platforms" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Manning" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Leanpub" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "EPUB" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "PDF" })).toBeInTheDocument();
  });

  it("calls onPlatformChange with the clicked platform", async () => {
    const onPlatformChange = vi.fn();
    render(
      <FilterBar
        platforms={["manning"]}
        formats={["epub", "pdf"]}
        activePlatform={null}
        onPlatformChange={onPlatformChange}
        activeFormat={null}
        onFormatChange={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Manning" }));
    expect(onPlatformChange).toHaveBeenCalledWith("manning");
  });

  it("clicking the already-active platform clears the filter", () => {
    const onPlatformChange = vi.fn();
    render(
      <FilterBar
        platforms={["manning"]}
        formats={["epub", "pdf"]}
        activePlatform="manning"
        onPlatformChange={onPlatformChange}
        activeFormat={null}
        onFormatChange={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Manning" }));
    expect(onPlatformChange).toHaveBeenCalledWith(null);
  });

  it("clicking 'All platforms' clears the platform filter", () => {
    const onPlatformChange = vi.fn();
    render(
      <FilterBar
        platforms={["manning"]}
        formats={["epub", "pdf"]}
        activePlatform="manning"
        onPlatformChange={onPlatformChange}
        activeFormat={null}
        onFormatChange={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "All platforms" }));
    expect(onPlatformChange).toHaveBeenCalledWith(null);
  });

  it("toggles the format filter", () => {
    const onFormatChange = vi.fn();
    render(
      <FilterBar
        platforms={[]}
        formats={["epub", "pdf"]}
        activePlatform={null}
        onPlatformChange={vi.fn()}
        activeFormat="epub"
        onFormatChange={onFormatChange}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "EPUB" }));
    expect(onFormatChange).toHaveBeenCalledWith(null);

    fireEvent.click(screen.getByRole("button", { name: "PDF" }));
    expect(onFormatChange).toHaveBeenCalledWith("pdf");
  });
});
