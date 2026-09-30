import { useCallback } from "react";
import { useSearchParams } from "react-router-dom";

/**
 * A dialog's open state kept in the URL (?name=1), so ⌘K and Quick create
 * can open it from anywhere, and Back closes it.
 */
export function useQueryFlag(name: string): [boolean, (open: boolean) => void] {
  const [params, setParams] = useSearchParams();
  const set = useCallback(
    (open: boolean) =>
      setParams(
        (p) => {
          if (open) p.set(name, "1");
          else p.delete(name);
          return p;
        },
        { replace: !open },
      ),
    [name, setParams],
  );
  return [params.get(name) === "1", set];
}
