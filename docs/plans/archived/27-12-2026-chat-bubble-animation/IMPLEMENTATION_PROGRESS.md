# Implementation Progress — Polish UI/UX Gelembung Chat (Mobile Only)

> Legenda: `[ ]` Pending · `[/]` In Progress · `[x]` Done  
> **Branch Wajib:** `dev` · **DILARANG `git commit` sebelum konfirmasi `"selesai"` dari pengguna.**

---

## Task 1 — Fondasi Tipe `client_key`, Utilitas Murni, & Unit Test
- [x] Tambah `client_key?: string` pada `Message` di `mobile/src/api/types.ts`
- [x] Buat `mobile/src/utils/chatBubbleAnimation.ts` (0 impor `react-native`)
- [x] Buat `mobile/scripts/test/chat-bubble-animation.test.js`
- [x] Verifikasi: `cd mobile && npx tsc --noEmit && node scripts/test/chat-bubble-animation.test.js`

## Task 2 — Preservasi `client_key` pada Jalur Optimistik → Server
- [x] Update `mobile/src/utils/optimisticMerge.ts` (`mergeOptimisticWithServer`)
- [x] Update `mobile/src/utils/messageStatus.ts` (`applyAckToMessages` & `applyReceiptToMessages`)
- [x] Update `mobile/src/context/MessageContext.tsx` (`reconcileHistory`)
- [x] Tambah assertion `client_key` di `mobile/scripts/test/optimistic-merge.test.js` & `mobile/scripts/test/message-status.test.js`
- [x] **Checkpoint 1:** `cd mobile && npx tsc --noEmit && npm run test:unit` (74/74 lulus)

## Task 3 — Singleton Hook `useReduceMotion` & `MessageStatusIcon`
- [x] Buat `mobile/src/hooks/useReduceMotion.ts` (1 listener singleton `AccessibilityInfo`)
- [x] Buat `mobile/src/components/MessageStatusIcon.tsx` (micro-pop 160ms native driver saat status berubah)
- [x] Verifikasi: `cd mobile && npx tsc --noEmit`

## Task 4 — Entrance Animation & `MessageStatusIcon` di `MessageBubble.tsx`
- [x] Tambah props `animateEnter`, `enterAnimationKey`, `reduceMotion`, `onEnterAnimated` di `mobile/src/components/MessageBubble.tsx`
- [x] Pasang entrance `Animated.View` terluar (`opacity`, `translateY`, `scale`, `useNativeDriver: true`) terpisah dari `panX` swipe-to-reply
- [x] Ganti ikon status footer ke `<MessageStatusIcon>` & hapus duplikat `getStatusIconName`/`getStatusIconColor`
- [x] Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`

## Task 5 — Micro-Interaction Tombol Kirim di `ChatInputBar.tsx`
- [x] Pasang `useReduceMotion()` + `sendPressScale` & `sendRevealAnim` (`useNativeDriver: true`) pada tombol kirim di `mobile/src/components/ChatInputBar.tsx`
- [x] Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`

## Task 6 — Wiring di `ChatScreen.tsx` & Final Quality Gate
- [x] Pasang `useReduceMotion()`, `animTrackerRef`, reset saat `roomId` berubah di `mobile/src/screens/ChatScreen.tsx`
- [x] Set `client_key: msgId` & `markNew(msgId)` di `handleSendMessage` & `handleSendAudio`
- [x] Panggil `markNew(incomingId)` pada WS `'message'` (hanya `isIncomingFromOther && !sourceMode && isNearBottom`)
- [x] Ubah `messageKeyExtractor` ke `getStableMessageKey(item)` & teruskan props ke `<MessageBubble>`
- [x] **Final Verification Gate:** `cd mobile && npx tsc --noEmit && npm run test:unit` (0 TS error, 74/74 lulus)
- [x] Self-review (`git diff --stat`, 0 file di luar scope, 0 `LayoutAnimation`, 0 `console.log` debug)
- [x] Update `HANDOVER.md` dengan bukti test & **STOP** menunggu verifikasi QA perangkat + konfirmasi `"selesai"`
