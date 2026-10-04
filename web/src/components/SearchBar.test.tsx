import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import SearchBar from "./SearchBar";

// A bare vi.fn() onChange never updates SearchBar's controlled `value`
// prop, so each keystroke would be typed against the same stale value and
// collapse to just the last character. This small stateful wrapper mirrors
// how the component is actually used (e.g. LibraryPage), so typing behaves
// like it does in the real app.
function ControlledSearchBar({ onChange }: { onChange: (value: string) => void }) {
  const [value, setValue] = useState("");
  return (
    <SearchBar
      value={value}
      onChange={(v) => {
        setValue(v);
        onChange(v);
      }}
    />
  );
}

describe("SearchBar", () => {
  it("renders the current value", () => {
    render(<SearchBar value="dragon" onChange={vi.fn()} />);
    expect(screen.getByRole("searchbox", { name: "Search your library" })).toHaveValue("dragon");
  });

  it("calls onChange with each typed value", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<ControlledSearchBar onChange={onChange} />);

    await user.type(screen.getByRole("searchbox"), "go");

    expect(onChange).toHaveBeenLastCalledWith("go");
  });
});
