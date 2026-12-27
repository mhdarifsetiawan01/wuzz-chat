import type { Message } from '../api/types';

/** Konstanta animasi masuk gelembung chat (dipakai dengan useNativeDriver: true). */
export const BUBBLE_ENTER_ANIMATION = {
  initialTranslateY: 18,
  initialScale: 0.94,
  opacityDurationMs: 150,
  springDamping: 22,
  springStiffness: 260,
  springMass: 0.8,
} as const;

/** Konstanta micro-pop ikon status receipt saat status berubah (useNativeDriver: true). */
export const STATUS_ICON_ANIMATION = {
  initialScale: 0.78,
  initialOpacity: 0.65,
  durationMs: 160,
} as const;

/** Konstanta press feedback tombol kirim di ChatInputBar (useNativeDriver: true). */
export const SEND_BUTTON_ANIMATION = {
  pressedScale: 0.88,
  revealInitialScale: 0.86,
  revealDurationMs: 140,
  springFriction: 7,
  springTension: 180,
} as const;

/**
 * Mengembalikan React key stabil untuk FlatList ChatScreen.
 * Menggunakan `client_key` bila ada (pesan optimistik yang belum/baru menerima ACK), fallback ke `id`.
 */
export function getStableMessageKey(
  msg: Pick<Message, 'id' | 'client_key'> | null | undefined
): string {
  if (!msg) return '';
  if (typeof msg.client_key === 'string' && msg.client_key.length > 0) {
    return msg.client_key;
  }
  return msg.id || '';
}

/**
 * Menentukan `client_key` yang harus dipertahankan saat pesan riwayat server (`reconcileHistory`)
 * dicocokkan terhadap pesan lokal yang sudah ada di memori.
 * - Mengembalikan `existingMsg.client_key` jika sudah ada (mis. pesan optimistik yang sudah kena ACK).
 * - Mengembalikan `existingMsg.id` jika cocok lewat `request_id` dan ID server berbeda dari ID lokal.
 * - Mengembalikan `undefined` untuk pesan riwayat biasa agar tidak menambah field tidak perlu.
 */
export function resolveReconciledClientKey(
  existingMsg: Pick<Message, 'id' | 'client_key'> | null | undefined,
  serverMsgId: string
): string | undefined {
  if (!existingMsg) return undefined;
  if (typeof existingMsg.client_key === 'string' && existingMsg.client_key.length > 0) {
    return existingMsg.client_key;
  }
  if (existingMsg.id && existingMsg.id !== serverMsgId) {
    return existingMsg.id;
  }
  return undefined;
}

export interface NewMessageAnimationTracker {
  /** Tandai kunci pesan sebagai pesan baru yang boleh dianimasikan sekali. */
  markNew: (key: string | null | undefined) => void;
  /** True hanya jika key ada di antrean pending dan belum pernah ditandai selesai. */
  shouldAnimate: (key: string | null | undefined) => boolean;
  /** Tandai animasi masuk key ini sudah selesai / dikonsumsi agar scroll recycle tidak mengulang. */
  markDone: (key: string | null | undefined) => void;
  /** Bersihkan seluruh state (wajib dipanggil saat berpindah roomId). */
  clear: () => void;
  /** Jumlah entri yang sedang dilacak (untuk keperluan uji unit / diagnostik). */
  getCounts: () => { pending: number; done: number };
}

function trimSetFIFO(set: Set<string>, maxEntries: number): void {
  while (set.size > maxEntries) {
    const oldest = set.values().next().value;
    if (oldest === undefined) break;
    set.delete(oldest);
  }
}

/**
 * Pelacak ringan untuk memastikan HANYA pesan baru (terkirim atau masuk real-time di dasar chat)
 * yang memutar animasi masuk, tepat 1 kali per pesan.
 * - Riwayat awal, load older, dan FlatList scroll recycle TIDAK pernah memanggil markNew().
 * - Ukuran dibatasi (default 120) agar penggunaan memori tetap O(1) pada sesi chat panjang.
 */
export function createNewMessageAnimationTracker(
  maxEntries = 120
): NewMessageAnimationTracker {
  const cap = Number.isFinite(maxEntries) && maxEntries > 0 ? Math.floor(maxEntries) : 120;
  const pending = new Set<string>();
  const done = new Set<string>();

  return {
    markNew(key) {
      if (!key) return;
      if (done.has(key) || pending.has(key)) return;
      pending.add(key);
      trimSetFIFO(pending, cap);
    },
    shouldAnimate(key) {
      if (!key) return false;
      return pending.has(key) && !done.has(key);
    },
    markDone(key) {
      if (!key) return;
      pending.delete(key);
      done.add(key);
      trimSetFIFO(done, cap);
    },
    clear() {
      pending.clear();
      done.clear();
    },
    getCounts() {
      return { pending: pending.size, done: done.size };
    },
  };
}
