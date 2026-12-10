import { useMemo } from "react";
import { palette } from "./material";
import { resolvedScheme } from "./appearance";
import { usePaletteRevision } from "./palette-revision";

/** A new value per theme revision lets React Compiler invalidate color props. */
export function usePalette(publishedRevision?: number) {
  const contextRevision = usePaletteRevision();
  const revision = publishedRevision ?? contextRevision;
  // The native roles are updated before the provider publishes this revision.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  return useMemo(() => ({ ...palette, scheme: resolvedScheme() }), [revision]);
}
