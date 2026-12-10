import { createContext, useContext } from "react";

/** Context reaches routes through the navigator's StaticContainer without remounting them. */
export const PaletteRevisionContext = createContext(0);

export function usePaletteRevision(): number {
  return useContext(PaletteRevisionContext);
}
