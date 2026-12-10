import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { emptyHistory, record, redo, seal, undo, type History } from "./history";

/**
 * Undo and redo for a value the parent owns. `commit` changes it; changes with
 * the same key are one step until `seal`. `checkpoint` records the present
 * before a change the parent makes itself.
 */
export function useHistory<T>(value: T, onChange: (next: T) => void) {
  const [history, setHistory] = useState<History<T>>(emptyHistory);
  const latest = useRef({ history, value, onChange });
  useLayoutEffect(() => {
    latest.current = { history, value, onChange };
  });

  const commit = useCallback((next: T, key: string | null = null) => {
    const { history: h, value: present, onChange: apply } = latest.current;
    const recorded = record(h, present, key);
    latest.current.history = recorded;
    latest.current.value = next;
    setHistory(recorded);
    apply(next);
  }, []);

  const checkpoint = useCallback(() => {
    const { history: h, value: present } = latest.current;
    const recorded = record(h, present);
    latest.current.history = recorded;
    setHistory(recorded);
  }, []);

  const sealStep = useCallback(() => {
    const sealed = seal(latest.current.history);
    if (sealed === latest.current.history) return;
    latest.current.history = sealed;
    setHistory(sealed);
  }, []);

  const step = useCallback((back: boolean) => {
    const { history: h, value: present, onChange: apply } = latest.current;
    const out = back ? undo(h, present) : redo(h, present);
    if (!out) return false;
    latest.current.history = out.history;
    latest.current.value = out.value;
    setHistory(out.history);
    apply(out.value);
    return true;
  }, []);

  return {
    commit,
    checkpoint,
    seal: sealStep,
    undo: useCallback(() => step(true), [step]),
    redo: useCallback(() => step(false), [step]),
    canUndo: history.past.length > 0,
    canRedo: history.future.length > 0,
  };
}
