"use client";

import { useSyncExternalStore } from "react";
import { serverNow } from "@/lib/api";

const listeners = new Set<() => void>();
let timer: ReturnType<typeof setInterval> | undefined;
let now = 0;

function subscribe(listener: () => void) {
  listeners.add(listener);
  timer ??= setInterval(() => {
    now = serverNow();
    for (const l of listeners) l();
  }, 500);
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) {
      clearInterval(timer);
      timer = undefined;
      now = 0;
    }
  };
}

const snapshot = () => (now ||= serverNow());

// Sisa milidetik menuju suatu waktu. Bernilai null saat halaman masih disusun di
// server, karena jam server dan browser tidak mungkin persis sama.
export function useTimeLeft(iso: string | undefined): number | null {
  const current = useSyncExternalStore(subscribe, snapshot, () => null);
  return current === null || !iso ? null : Math.max(0, Date.parse(iso) - current);
}
