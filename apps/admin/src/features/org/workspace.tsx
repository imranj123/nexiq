import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";

// The workspace the console is narrowed to, remembered per browser. The
// organization's host keeps it apart from other organizations.
const KEY = "nexiq_workspace";

function read(): string | null {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

const Ctx = createContext<{
  workspaceId: string | null;
  setWorkspaceId: (id: string | null) => void;
} | null>(null);

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const [workspaceId, set] = useState<string | null>(read);
  const setWorkspaceId = useCallback((id: string | null) => {
    try {
      if (id) localStorage.setItem(KEY, id);
      else localStorage.removeItem(KEY);
    } catch {
      // Remembering is a convenience.
    }
    set(id);
  }, []);
  const value = useMemo(() => ({ workspaceId, setWorkspaceId }), [workspaceId, setWorkspaceId]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

// eslint-disable-next-line react-refresh/only-export-components
export function useWorkspace() {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useWorkspace must be used within WorkspaceProvider");
  return ctx;
}
