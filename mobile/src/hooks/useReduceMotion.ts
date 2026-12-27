import { useEffect, useState } from 'react';
import { AccessibilityInfo } from 'react-native';

let cachedReduceMotion = false;
let initialized = false;
const subscribers = new Set<(enabled: boolean) => void>();

function notifyAll(enabled: boolean): void {
  if (cachedReduceMotion === enabled) return;
  cachedReduceMotion = enabled;
  subscribers.forEach((fn) => fn(enabled));
}

function ensureInitialized(): void {
  if (initialized) return;
  initialized = true;
  AccessibilityInfo.isReduceMotionEnabled()
    .then((enabled) => notifyAll(Boolean(enabled)))
    .catch(() => {});
  AccessibilityInfo.addEventListener('reduceMotionChanged', (enabled) => {
    notifyAll(Boolean(enabled));
  });
}

/** Baca nilai sinkron terkini (default false sampai query async pertama selesai). */
export function getReduceMotionSnapshot(): boolean {
  return cachedReduceMotion;
}

/**
 * Hook ringan berbasis singleton untuk menghormati preferensi sistem Reduce Motion.
 * Panggil di level screen/input bar (mis. ChatScreen & ChatInputBar), lalu teruskan sebagai prop
 * `reduceMotion` ke item FlatList agar tidak mendaftarkan banyak subscriber.
 */
export function useReduceMotion(): boolean {
  const [reduceMotion, setReduceMotion] = useState<boolean>(() => {
    ensureInitialized();
    return cachedReduceMotion;
  });

  useEffect(() => {
    ensureInitialized();
    setReduceMotion(cachedReduceMotion);
    subscribers.add(setReduceMotion);
    return () => {
      subscribers.delete(setReduceMotion);
    };
  }, []);

  return reduceMotion;
}
