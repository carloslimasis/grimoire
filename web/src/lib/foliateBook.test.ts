import { describe, expect, it } from "vitest";
import { sniffFormat } from "./foliateBook";

function bytes(prefix: number[], length = 68): Uint8Array {
  const b = new Uint8Array(length);
  b.set(prefix);
  return b;
}

describe("sniffFormat", () => {
  it("recognises an EPUB by its ZIP signature", () => {
    expect(sniffFormat(bytes([0x50, 0x4b, 0x03, 0x04]))).toBe("epub");
  });

  it("recognises MOBI/AZW3 by the BOOKMOBI type at offset 60", () => {
    const header = bytes([]);
    header.set(new TextEncoder().encode("BOOKMOBI"), 60);
    expect(sniffFormat(header)).toBe("mobi");
  });

  it("rejects anything else, including PDFs and truncated files", () => {
    expect(sniffFormat(bytes([0x25, 0x50, 0x44, 0x46]))).toBeNull(); // %PDF
    expect(sniffFormat(new Uint8Array([0x50, 0x4b]))).toBeNull();
    expect(sniffFormat(new Uint8Array(10))).toBeNull();
  });
});
