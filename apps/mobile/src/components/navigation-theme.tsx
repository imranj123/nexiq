import type { ReactNode } from "react";

/** Android keeps its existing Material navigator configuration. */
export function NavigationTheme({ children }: { children: ReactNode }) {
  return <>{children}</>;
}
