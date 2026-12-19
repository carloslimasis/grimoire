import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DEFAULT_TYPOGRAPHY, MAX_FONT_SIZE } from "../lib/readerSettings";
import type { Typography } from "../types";
import ReaderSettingsPanel from "./ReaderSettingsPanel";

function renderPanel(typography: Partial<Typography> = {}) {
  const onChange = vi.fn();
  const onClose = vi.fn();
  render(
    <ReaderSettingsPanel
      typography={{ ...DEFAULT_TYPOGRAPHY, ...typography }}
      onChange={onChange}
      onClose={onClose}
    />,
  );
  return { onChange, onClose };
}

describe("ReaderSettingsPanel", () => {
  it("reflects the current settings as checked radios", () => {
    renderPanel({ font: "sans", theme: "sepia" });
    expect(screen.getByRole("radio", { name: "Sans" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Sepia" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Serif" })).not.toBeChecked();
  });

  it("reports each choice as a patch", () => {
    const { onChange } = renderPanel();
    fireEvent.click(screen.getByRole("radio", { name: "Dark" }));
    expect(onChange).toHaveBeenLastCalledWith({ theme: "dark" });
    fireEvent.click(screen.getByRole("radio", { name: "Justified" }));
    expect(onChange).toHaveBeenLastCalledWith({ justify: true });
    fireEvent.click(screen.getByRole("radio", { name: "Relaxed" }));
    expect(onChange).toHaveBeenLastCalledWith({ line_height: 2 });
    fireEvent.click(screen.getByRole("radio", { name: "Scroll" }));
    expect(onChange).toHaveBeenLastCalledWith({ flow: "scrolled" });
  });

  it("steps the text size and stops at the bounds", () => {
    const { onChange } = renderPanel({ font_size: 100 });
    fireEvent.click(screen.getByRole("button", { name: "Larger text" }));
    expect(onChange).toHaveBeenLastCalledWith({ font_size: 110 });
    expect(screen.getByText("100%")).toBeInTheDocument();
  });

  it("disables 'Larger text' at the maximum", () => {
    renderPanel({ font_size: MAX_FONT_SIZE });
    expect(screen.getByRole("button", { name: "Larger text" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Smaller text" })).toBeEnabled();
  });

  it("offers pages per screen only in paginated layout", () => {
    renderPanel({ flow: "scrolled" });
    expect(screen.queryByRole("radio", { name: "One page" })).toBeNull();
  });

  it("closes on Escape and on a click outside, but not inside", () => {
    const { onClose } = renderPanel();
    fireEvent.pointerDown(screen.getByRole("radio", { name: "Sans" }));
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.pointerDown(document.body);
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
