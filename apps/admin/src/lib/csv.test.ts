import { describe, expect, it } from "vitest";
import { toCSV } from "./csv";

describe("toCSV", () => {
  const cols = [
    { header: "Name", value: (r: { name: string; n?: number }) => r.name },
    { header: "Count", value: (r: { name: string; n?: number }) => r.n },
  ];

  it("writes a header and CRLF rows", () => {
    expect(toCSV([{ name: "Lobby", n: 3 }], cols)).toBe("Name,Count\r\nLobby,3\r\n");
  });

  it("quotes commas, quotes and newlines", () => {
    expect(toCSV([{ name: 'Menu, "big"\nboard' }], cols)).toBe(
      'Name,Count\r\n"Menu, ""big""\nboard",\r\n',
    );
  });

  it("defuses spreadsheet formulas", () => {
    for (const s of ["=1+1", "+1", "-1", "@SUM(A1)"]) {
      expect(toCSV([{ name: s }], cols).split("\r\n")[1]).toBe(`'${s},`);
    }
  });
});
