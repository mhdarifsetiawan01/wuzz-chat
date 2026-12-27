# Implementation Plan — Polish UI/UX Gelembung Chat (Mobile Only)

> **Dirancang untuk:** Eksekusi deterministik oleh model standar/menengah (Gemini Hydrogen Medium) tanpa menebak tipe, kontrak, atau letak kode.  
> **Aturan Kerja:** Eksekusi task secara berurutan **Task 1 → Task 6**. Jalankan perintah verifikasi di akhir **setiap task** sebelum lanjut ke task berikutnya.

---

## Arsitektur & Aliran Data

```text
ChatScreen (1x useReduceMotion, 1x animTrackerRef)
  ├── handleSendMessage / handleSendAudio
  │     ├── optimisticMsg.client_key = msgId
  │     └── animTrackerRef.current.markNew(msgId)
  ├── WS 'message' listener (roomId aktif && !sourceMode && isNearBottom)
  │     └── animTrackerRef.current.markNew(incomingId)   [jika belum pernah di-track]
  ├── messageKeyExtractor(item) => getStableMessageKey(item)  // item.client_key || item.id
  │     ▲ client_key dipertahankan saat ACK / receipt / mergeOptimisticWithServer / reconcileHistory
  └── renderMessageItem
        └── <MessageBubble
              enterAnimationKey={stableKey}
              animateEnter={!reduceMotion && animTrackerRef.current.shouldAnimate(stableKey)}
              reduceMotion={reduceMotion}
              onEnterAnimated={handleBubbleEnterAnimated}   // panggil animTrackerRef.current.markDone(key)
            />
              ├── Outer Animated.View  -> opacity + translateY + scale (entrance, 1x on mount)
              ├── Inner Animated.View  -> translateX: panX (swipe-to-reply eksisting, tidak disentuh)
              └── Footer               -> <MessageStatusIcon status={message.status} reduceMotion={reduceMotion} />

ChatInputBar (1x useReduceMotion)
  └── Send Button Animated.View -> scale press feedback (0.88 <-> 1.0) & subtle reveal saat isSendActive
```

---

## Task 1: Fondasi Tipe `client_key`, Utilitas Murni `chatBubbleAnimation.ts`, & Unit Test

**Scope:** Small (3 file: 1 edit kecil, 2 file baru) · **Dependencies:** None

### 1.1 Edit `mobile/src/api/types.ts`
Di dalam `export interface Message` (tepat di bawah `id: string;`, sekitar baris 144), tambahkan **1 field opsional non-persisten**:
```ts
  /**
   * Kunci lokal stabil di memori untuk React FlatList keyExtractor.
   * Menjaga MessageBubble tidak unmount/remount saat id optimistik diganti server_id.
   * Tidak dikirim ke wire/backend dan tidak wajib disimpan ke SQLite.
   */
  client_key?: string;
```

### 1.2 Buat File Baru `mobile/src/utils/chatBubbleAnimation.ts`
**ATURAN KERAS:** **DILARANG** mengimpor `react-native` di file ini (hanya TypeScript murni + `import type { Message } from '../api/types';`) agar 100% bisa dimuat oleh `mobile/scripts/test/_harness.js`.

**Kontrak & Export Eksak:**
```ts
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
```

### 1.3 Buat File Baru `mobile/scripts/test/chat-bubble-animation.test.js`
Ikuti pola exact `mobile/scripts/test/optimistic-merge.test.js` memakai `loadFresh`:
- Uji `getStableMessageKey`:
  - `{ id: 'srv-1', client_key: 'tmp-1' }` → `'tmp-1'`
  - `{ id: 'srv-1' }` → `'srv-1'`
  - `{ id: 'srv-1', client_key: '' }` → `'srv-1'`
  - `null` / `undefined` → `''`
- Uji `createNewMessageAnimationTracker`:
  - Pesan lama yang tidak pernah di-`markNew` → `shouldAnimate('old-1') === false`.
  - `markNew('m1')` → `shouldAnimate('m1') === true`.
  - `markDone('m1')` → `shouldAnimate('m1') === false`.
  - `markNew('m1')` lagi setelah `markDone('m1')` → tetap `false` (anti re-animasi saat WS echo / scroll recycle!).
  - `clear()` mengosongkan `pending` & `done` (simulasi pindah room).
  - Bounded FIFO cap (mis. `maxEntries = 3`): memasukkan 5 item menjaga `pending <= 3` dan `done <= 3`.
- Uji konstanta numerik `BUBBLE_ENTER_ANIMATION`, `STATUS_ICON_ANIMATION`, `SEND_BUTTON_ANIMATION` valid dan positif.

### Acceptance Criteria & Verification (Task 1)
- [ ] `mobile/src/utils/chatBubbleAnimation.ts` tidak mengimpor `react-native`.
- [ ] Jalankan:
  ```bash
  cd mobile && npx tsc --noEmit && node scripts/test/chat-bubble-animation.test.js
  ```
- [ ] Hasil: 0 error TypeScript, seluruh assertion test lulus.

---

## Task 2: Preservasi `client_key` pada Jalur Optimistik → Server

**Scope:** Medium (5 file: 3 source kecil + 2 unit test eksisting) · **Dependencies:** Task 1

### 2.1 Edit `mobile/src/utils/optimisticMerge.ts`
Di `mergeOptimisticWithServer(optimistic: Message, server: Message): Message`:
- Pertahankan `stableClientKey = optimistic.client_key || optimistic.id`.
- Sertakan `...(stableClientKey ? { client_key: stableClientKey } : {})` pada objek hasil return.
- **JANGAN** ubah aturan `isVideo`, `media_url`, atau `local_thumb_uri` sedikit pun!

### 2.2 Edit `mobile/src/utils/messageStatus.ts`
Di `applyAckToMessages(list, ack)`:
- Saat `nextStatus === target.status && nextId === target.id`: **TETAP** return `{ messages: list, changed: null }` (jaga tes regresi `lateOkAck`!).
- Saat membuat `nextMsg`:
  ```ts
  const stableClientKey = target.client_key || (nextId !== target.id ? target.id : undefined);
  const nextMsg: Message = {
    ...target,
    id: nextId,
    status: nextStatus,
    ...(stableClientKey ? { client_key: stableClientKey } : {}),
  };
  ```
Di `applyReceiptToMessages(list, receipt, currentUserId)` (cabang `if (isSingleTarget)`):
- Saat membuat `nextMsg`:
  ```ts
  const stableClientKey = msg.client_key || (nextId !== msg.id ? msg.id : undefined);
  const nextMsg: Message = {
    ...msg,
    id: nextId,
    status: nextStatus,
    ...(stableClientKey ? { client_key: stableClientKey } : {}),
  };
  ```

### 2.3 Edit `mobile/src/context/MessageContext.tsx`
Di dalam `reconcileHistory` (sekitar baris 586–670):
- Saat mencari `existingMsg`:
  ```ts
  const existingMsg = existingMap.get(msgId) || (m.request_id ? existingMap.get(m.request_id) : undefined);
  ```
- Pada objek `Message` yang di-return dari `rawMessages.map(...)` (sekitar baris 637):
  ```ts
  ...(existingMsg?.client_key
    ? { client_key: existingMsg.client_key }
    : existingMsg && existingMsg.id !== msgId
    ? { client_key: existingMsg.id }
    : {}),
  ```
- **JANGAN** ubah logika dekripsi E2EE, `mergeHistoryWindow`, atau `saveStoredMessages`!

### 2.4 Tambah Test Regresi pada Unit Test Eksisting
- Di `mobile/scripts/test/optimistic-merge.test.js`: tambahkan kasus uji #5 bahwa `mergeOptimisticWithServer` mempertahankan `client_key` dari `optimistic.client_key` maupun fallback `optimistic.id` saat `server.id` berbeda.
- Di `mobile/scripts/test/message-status.test.js`: tambahkan kasus uji #7 bahwa `applyAckToMessages` dan `applyReceiptToMessages` mempertahankan `client_key = target.id` saat `ack.id` / `receipt.id` menggantikan `id` optimistik, sementara `lateOkAck` tetap mengembalikan `changed === null`.

### Acceptance Criteria & Verification (Task 2)
- [ ] Jalankan:
  ```bash
  cd mobile && npx tsc --noEmit && node scripts/test/optimistic-merge.test.js && node scripts/test/message-status.test.js
  ```
- [ ] Semua assertion lama + baru lulus 100%.

---

## Checkpoint 1 (Setelah Task 1–2)
- [ ] Jalankan `cd mobile && npm run test:unit` → **74/74** unit test lulus.
- [ ] Jalankan `cd mobile && npx tsc --noEmit` → 0 error.

---

## Task 3: Singleton Hook `useReduceMotion` & Komponen `MessageStatusIcon`

**Scope:** Small (2 file baru) · **Dependencies:** Task 1

### 3.1 Buat File Baru `mobile/src/hooks/useReduceMotion.ts`
**Tujuan Kritis:** Hanya **1 listener `AccessibilityInfo`** aktif untuk seluruh aplikasi (bukan 1 per bubble).

**Kontrak & Implementasi Eksak:**
```ts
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
```

### 3.2 Buat File Baru `mobile/src/components/MessageStatusIcon.tsx`
**Tujuan:** Merender ikon status receipt (`clock` / `check` / `checkDouble` / `alert`) dengan micro-pop lembut saat `status` berubah setelah mount, tanpa membengkakkan `MessageBubble.tsx`.

**Kontrak & Implementasi Eksak:**
- Export fungsi murni (identik warna & nama dengan `MessageBubble.tsx` sebelumnya):
  - `getStatusIconName(status?: Message['status']): 'alert' | 'clock' | 'checkDouble' | 'check'`
    - `'failed'` → `'alert'`
    - `'sending'` → `'clock'`
    - `'read' | 'delivered'` → `'checkDouble'`
    - lainnya → `'check'`
  - `getStatusIconColor(status?: Message['status']): string`
    - `'failed'` → `'#fecaca'`
    - `'read'` → `'#ffffff'`
    - lainnya → `'#bae6fd'`
- Props `MessageStatusIconProps`:
  ```ts
  export interface MessageStatusIconProps {
    status?: Message['status'];
    reduceMotion?: boolean;
  }
  ```
- Logika Animasi di `MessageStatusIcon`:
  - Simpan `prevStatusRef = useRef<Message['status']>(status)`.
  - `scaleAnim = useRef(new Animated.Value(1)).current` dan `opacityAnim = useRef(new Animated.Value(1)).current`.
  - Di `useEffect([status, reduceMotion])`:
    - Jika `prevStatusRef.current === status`: return (mount pertama TIDAK pernah animasi!).
    - Update `prevStatusRef.current = status`.
    - Jika `reduceMotion`: pastikan `scaleAnim.setValue(1)`, `opacityAnim.setValue(1)`, lalu return.
    - Set nilai awal ke `STATUS_ICON_ANIMATION.initialScale` (`0.78`) dan `STATUS_ICON_ANIMATION.initialOpacity` (`0.65`), lalu jalankan `Animated.parallel` menuju `1` dengan `duration: STATUS_ICON_ANIMATION.durationMs` (`160`), `easing: Easing.out(Easing.cubic)`, `useNativeDriver: true`.
    - Kembalikan cleanup `() => anim.stop()` agar tidak ada animasi menggantung saat unmount.
  - Render `<Animated.View style={{ opacity: opacityAnim, transform: [{ scale: scaleAnim }] }}><Icon name={getStatusIconName(status)} size={14} color={getStatusIconColor(status)} /></Animated.View>`.
  - Bungkus dengan `React.memo`.

### Acceptance Criteria & Verification (Task 3)
- [ ] Jalankan `cd mobile && npx tsc --noEmit` → 0 error.
- [ ] Pastikan `MessageStatusIcon.tsx` memakai `useNativeDriver: true` pada seluruh animasi.

---

## Task 4: Integrasi Entrance Animation & `MessageStatusIcon` di `MessageBubble.tsx`

**Scope:** Single Large File (>1.000 baris — dedicated task: `mobile/src/components/MessageBubble.tsx` saja) · **Dependencies:** Task 1, Task 3

### Perubahan Eksak di `mobile/src/components/MessageBubble.tsx`
1. **Import:**
   - Tambahkan `Easing` ke impor `'react-native'` (jika belum ada).
   - Impor `{ BUBBLE_ENTER_ANIMATION }` dari `'../utils/chatBubbleAnimation'`.
   - Impor `{ MessageStatusIcon }` dari `'./MessageStatusIcon'`.
   - Hapus fungsi lokal `getStatusIconName` & `getStatusIconColor` (baris ~84–95) karena sudah dipindah ke `MessageStatusIcon.tsx` (pastikan tidak ada pemanggil lain di `MessageBubble.tsx`).
2. **Tambah Props Opsional pada `MessageBubbleProps` (backward-compatible 100%):**
   ```ts
   /** True hanya untuk pesan baru (terkirim atau masuk real-time) yang belum dianimasikan. */
   animateEnter?: boolean;
   /** Kunci stabil pesan untuk melapor selesai ke tracker setelah animasi dimulai. */
   enterAnimationKey?: string;
   /** True bila preferensi aksesibilitas Reduce Motion aktif (diteruskan dari ChatScreen). */
   reduceMotion?: boolean;
   /** Callback stabil (useCallback) untuk menandai kunci pesan telah dikonsumsi. */
   onEnterAnimated?: (key: string) => void;
   ```
   Destructure keempat prop baru di `MessageBubbleComponent` (default `animateEnter = false`, `reduceMotion = false`).
3. **Setup Native-Driver Entrance Animation (Kunci 1x Saat Mount):**
   Tepat di atas `panX` (sekitar baris 258):
   ```ts
   const shouldAnimateOnMountRef = useRef<boolean>(Boolean(animateEnter) && !reduceMotion);
   const enterOpacity = useRef(
     new Animated.Value(shouldAnimateOnMountRef.current ? 0 : 1)
   ).current;
   const enterTranslateY = useRef(
     new Animated.Value(
       shouldAnimateOnMountRef.current ? BUBBLE_ENTER_ANIMATION.initialTranslateY : 0
     )
   ).current;
   const enterScale = useRef(
     new Animated.Value(
       shouldAnimateOnMountRef.current ? BUBBLE_ENTER_ANIMATION.initialScale : 1
     )
   ).current;

   useEffect(() => {
     if (!shouldAnimateOnMountRef.current) return;
     if (enterAnimationKey && onEnterAnimated) {
       onEnterAnimated(enterAnimationKey);
     }
     const anim = Animated.parallel([
       Animated.timing(enterOpacity, {
         toValue: 1,
         duration: BUBBLE_ENTER_ANIMATION.opacityDurationMs,
         easing: Easing.out(Easing.quad),
         useNativeDriver: true,
       }),
       Animated.spring(enterTranslateY, {
         toValue: 0,
         damping: BUBBLE_ENTER_ANIMATION.springDamping,
         stiffness: BUBBLE_ENTER_ANIMATION.springStiffness,
         mass: BUBBLE_ENTER_ANIMATION.springMass,
         useNativeDriver: true,
       }),
       Animated.spring(enterScale, {
         toValue: 1,
         damping: BUBBLE_ENTER_ANIMATION.springDamping,
         stiffness: BUBBLE_ENTER_ANIMATION.springStiffness,
         mass: BUBBLE_ENTER_ANIMATION.springMass,
         useNativeDriver: true,
       }),
     ]);
     anim.start();
     return () => anim.stop();
     // eslint-disable-next-line react-hooks/exhaustive-deps
   }, []);
   ```
   **PENTING:**
   - `onEnterAnimated` dipanggil tepat saat animasi dimulai di mount pertama (bukan di `anim.start(callback)`) sehingga jika user cepat scroll atau status pesan berubah sebelum 220ms selesai, tracker sudah tahu pesan ini tidak boleh dianimasikan ulang.
   - `shouldAnimateOnMountRef` hanya dibaca saat mount; ketika `message.status` berubah dari `sending` → `sent`, `MessageBubble` **tidak akan** mengulang animasi masuk!
4. **Render Wrapper Terpisah dari `panX`:**
   Ubah container root di `return (` (sekitar baris 613) dari `<View style={[styles.container, ...]}>` menjadi `<Animated.View>` yang hanya menerima entrance style saat `shouldAnimateOnMountRef.current`:
   ```tsx
   <Animated.View
     style={[
       styles.container,
       isSelf ? styles.selfContainer : styles.otherContainer,
       groupSpacingStyle,
       shouldAnimateOnMountRef.current
         ? {
             opacity: enterOpacity,
             transform: [{ translateY: enterTranslateY }, { scale: enterScale }],
           }
         : null,
     ]}
   >
   ```
   (Dan ganti tag penutup `</View>` paling bawah milik container itu menjadi `</Animated.View>`.)
   - **Periksa:** Inner `<Animated.View style={[{ transform: [{ translateX: panX }] }, ...]} {...panResponder.panHandlers}>` **TIDAK DIUBAH** sehingga swipe-to-reply 100% aman!
5. **Render `MessageStatusIcon` di Footer Bubble (sekitar baris 857–863):**
   Ganti:
   ```tsx
   {isSelf && !isDeleted ? (
     <Icon
       name={getStatusIconName(message.status)}
       size={14}
       color={getStatusIconColor(message.status)}
     />
   ) : null}
   ```
   Menjadi:
   ```tsx
   {isSelf && !isDeleted ? (
     <MessageStatusIcon status={message.status} reduceMotion={reduceMotion} />
   ) : null}
   ```

### Acceptance Criteria & Verification (Task 4)
- [ ] `MessageBubble.tsx` tidak mengubah warna, padding, radius, `PanResponder`, maupun modal media.
- [ ] Jalankan `cd mobile && npx tsc --noEmit && npm run test:unit` → 0 TS error, 74/74 test lulus.

---

## Task 5: Micro-Interaction Tombol Kirim di `ChatInputBar.tsx`

**Scope:** Single Large File (>1.000 baris — dedicated task: `mobile/src/components/ChatInputBar.tsx` saja) · **Dependencies:** Task 1, Task 3

### Perubahan Eksak di `mobile/src/components/ChatInputBar.tsx`
1. **Import:**
   - Tambahkan `Easing` ke impor `'react-native'` (jika belum ada; `Animated` sudah diimpor di baris 22!).
   - Impor `{ useReduceMotion }` dari `'../hooks/useReduceMotion'`.
   - Impor `{ SEND_BUTTON_ANIMATION }` dari `'../utils/chatBubbleAnimation'`.
2. **State Animasi di `ChatInputBar`:**
   - Panggil `const reduceMotion = useReduceMotion();` (1x di komponen bar).
   - Tambahkan 2 ref animasi ringan:
     ```ts
     const sendPressScale = useRef(new Animated.Value(1)).current;
     const sendRevealAnim = useRef(new Animated.Value(1)).current;
     const prevSendActiveRef = useRef<boolean>(false);
     ```
   - Setelah variabel `isSendActive` dideklarasikan di komponen, tambahkan effect transisi halus saat `mic` ↔ `send` berubah:
     ```ts
     useEffect(() => {
       const wasActive = prevSendActiveRef.current;
       prevSendActiveRef.current = isSendActive;
       if (!isSendActive || wasActive) return;
       if (reduceMotion) {
         sendRevealAnim.setValue(1);
         return;
       }
       sendRevealAnim.setValue(SEND_BUTTON_ANIMATION.revealInitialScale);
       const anim = Animated.timing(sendRevealAnim, {
         toValue: 1,
         duration: SEND_BUTTON_ANIMATION.revealDurationMs,
         easing: Easing.out(Easing.cubic),
         useNativeDriver: true,
       });
       anim.start();
       return () => anim.stop();
     }, [isSendActive, reduceMotion, sendRevealAnim]);
     ```
   - Tambahkan 2 handler press feedback super ringan:
     ```ts
     const handleSendPressIn = () => {
       if (reduceMotion || disabled || isUploading) return;
       Animated.spring(sendPressScale, {
         toValue: SEND_BUTTON_ANIMATION.pressedScale,
         friction: SEND_BUTTON_ANIMATION.springFriction,
         tension: SEND_BUTTON_ANIMATION.springTension,
         useNativeDriver: true,
       }).start();
     };

     const handleSendPressOut = () => {
       if (reduceMotion) {
         sendPressScale.setValue(1);
         return;
       }
       Animated.spring(sendPressScale, {
         toValue: 1,
         friction: SEND_BUTTON_ANIMATION.springFriction,
         tension: SEND_BUTTON_ANIMATION.springTension,
         useNativeDriver: true,
       }).start();
     };
     ```
3. **Bungkus Tombol Kirim (sekitar baris 655–669):**
   ```tsx
   {isSendActive ? (
     <Animated.View
       style={{
         transform: [
           { scale: Animated.multiply(sendPressScale, sendRevealAnim) },
         ],
       }}
     >
       <TouchableOpacity
         style={[styles.sendButton, styles.sendButtonActive]}
         onPress={handleSend}
         onPressIn={handleSendPressIn}
         onPressOut={handleSendPressOut}
         disabled={disabled || isUploading}
         activeOpacity={0.85}
       >
         {isUploading ? (
           <ActivityIndicator size="small" color="#ffffff" />
         ) : (
           <Icon name={editingMessage ? 'check' : 'send'} size={20} color="#ffffff" />
         )}
       </TouchableOpacity>
     </Animated.View>
   ) : ( ... )}
   ```
   **JANGAN** ubah tinggi bar, `styles.sendButton`, `styles.container`, `safe-area-inset-bottom`, atau tombol mic/recording!

### Acceptance Criteria & Verification (Task 5)
- [ ] Jalankan `cd mobile && npx tsc --noEmit && npm run test:unit` → 0 TS error, 74/74 test lulus.

---

## Task 6: Wiring Stable Key & Tracker Pesan Baru di `ChatScreen.tsx` + Full Quality Gate

**Scope:** Single Large File (>1.000 baris — dedicated task: `mobile/src/screens/ChatScreen.tsx` saja) · **Dependencies:** Task 1, 2, 3, 4, 5

### Perubahan Eksak di `mobile/src/screens/ChatScreen.tsx`
1. **Import:**
   - Impor `{ useReduceMotion }` dari `'../hooks/useReduceMotion'`.
   - Impor `{ createNewMessageAnimationTracker, getStableMessageKey }` dari `'../utils/chatBubbleAnimation'`.
2. **Inisialisasi Hook & Tracker (dekat deklarasi ref lainnya di atas komponen `ChatScreen`):**
   ```ts
   const reduceMotion = useReduceMotion();
   const animTrackerRef = useRef(createNewMessageAnimationTracker(120));
   ```
   Tambahkan reset tracker saat pindah room:
   ```ts
   useEffect(() => {
     animTrackerRef.current.clear();
   }, [roomId]);
   ```
3. **Tandai Pesan Optimistik Terkirim (`handleSendMessage` ~baris 1715 & `handleSendAudio` ~baris 1805):**
   - Pada `const optimisticMsg: Message = { ... }` di **kedua** fungsi (`handleSendMessage` dan `handleSendAudio`):
     - Tambahkan field `client_key: msgId,` tepat di bawah `id: msgId,`.
   - Tepat sebelum `setMessages((prev) => [...prev, optimisticMsg]);` di **kedua** fungsi:
     - Panggil `animTrackerRef.current.markNew(msgId);`.
4. **Tandai Pesan Masuk Real-Time (WS `'message'` listener ~baris 1332–1356):**
   Di dalam `websocketClient.on('message', (incoming: any) => { ... })`:
   - Setelah guard `targetRoom !== roomId` dan `lastHandledMsgIdRef`:
   - Tentukan apakah pesan ini milik lawan bicara / pesan baru di dasar layar:
     ```ts
     const isIncomingFromOther =
       incoming.sender_id !== currentUserId && incoming.from !== currentUserId;
     if (
       incomingId &&
       isIncomingFromOther &&
       !sourceModeRef.current &&
       isNearBottomRef.current
     ) {
       animTrackerRef.current.markNew(incomingId);
     }
     ```
   - **PENTING:** Sengaja cek `isIncomingFromOther` agar echo WS untuk pesan yang baru kita kirim tidak memicu `markNew` ganda (pesan kita sendiri sudah ditandai pakai `msgId` sebagai `client_key`!).
   - **PENTING:** **JANGAN** memanggil `markNew` di `reconcileHistory`, `hydrateRoomFromLocalDB`, atau `handleLoadOlder`!
5. **Stable `messageKeyExtractor` & Callback `handleBubbleEnterAnimated` (~baris 2158):**
   Ganti:
   ```ts
   const messageKeyExtractor = useCallback((item: Message) => item.id, []);
   ```
   Menjadi:
   ```ts
   const messageKeyExtractor = useCallback((item: Message) => getStableMessageKey(item), []);
   const handleBubbleEnterAnimated = useCallback((key: string) => {
     animTrackerRef.current.markDone(key);
   }, []);
   ```
6. **Teruskan Props ke `<MessageBubble>` di `renderMessageItem` (~baris 2205):**
   Hitung `const stableKey = getStableMessageKey(item);` lalu tambahkan 4 prop pada `<MessageBubble ... />`:
   ```tsx
   enterAnimationKey={stableKey}
   animateEnter={!reduceMotion && animTrackerRef.current.shouldAnimate(stableKey)}
   reduceMotion={reduceMotion}
   onEnterAnimated={handleBubbleEnterAnimated}
   ```
   Tambahkan `reduceMotion` dan `handleBubbleEnterAnimated` ke dependency array `renderMessageItem`!

### Acceptance Criteria & Verification Final (Task 6)
- [ ] **DILARANG** ada panggilan `LayoutAnimation` di `ChatScreen.tsx`.
- [ ] `FlatList`, `maintainVisibleContentPosition`, `KeyboardAvoidingView`, dan E2EE flow tidak diubah.
- [ ] Jalankan seluruh quality gate:
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```
- [ ] Periksa `git diff --stat`: hanya file yang tercantum di Task 1–6 (0 file di `backend/`, `frontend/`, `package.json`, `app.json`).
- [ ] Cek Clean Code & Portability: tidak ada `console.log` debug tertinggal, tidak ada nested ternary baru, tidak ada path absolut mesin lokal.
- [ ] Perbarui `docs/plans/active/IMPLEMENTATION_PROGRESS.md` & `docs/plans/active/HANDOVER.md` dengan bukti output test, lalu **STOP** dan laporkan ke pengguna untuk uji perangkat fisik & konfirmasi `"selesai"` (**DILARANG `git commit`**).
