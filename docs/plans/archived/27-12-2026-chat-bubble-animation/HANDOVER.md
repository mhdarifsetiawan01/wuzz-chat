# Handover — Polish UI/UX Gelembung Chat (Mobile Only)

> **Status Saat Ini:** `COMPLETED & VERIFIED ON DEVICE (27 Des 2026) — DIARSIPKAN`  
> **Target Eksekutor:** Gemini Hydrogen Medium (eksekusi Task 1–6) + Audit & Remediation (4 temuan) + QA Perangkat `RMX3506`.

---

## 1. Prasyarat Sebelum Mulai (Wajib Dicek di Turn Pertama)
1. Cek branch aktif: `git branch --show-current` → **HARUS `dev`** (bukan `main`).
2. Baca berurutan:
   - `docs/plans/active/AI_CONTEXT.md`
   - `docs/plans/active/IMPLEMENTATION_PLAN.md`
   - `docs/plans/active/IMPLEMENTATION_PROGRESS.md`
3. Baseline tes sebelum mulai:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
   (Harus 0 error TypeScript dan **73/73** unit test lulus.)

---

## 2. Urutan Eksekusi Turnkey

Kerjakan tepat satu task demi satu task, perbarui centang `[x]` di `IMPLEMENTATION_PROGRESS.md`, dan jalankan verifikasi setiap selesai task:

1. **Task 1** → `mobile/src/api/types.ts`, `mobile/src/utils/chatBubbleAnimation.ts` (baru), `mobile/scripts/test/chat-bubble-animation.test.js` (baru).
   - Gate: `cd mobile && npx tsc --noEmit && node scripts/test/chat-bubble-animation.test.js`
2. **Task 2** → `mobile/src/utils/optimisticMerge.ts`, `mobile/src/utils/messageStatus.ts`, `mobile/src/context/MessageContext.tsx`, `mobile/scripts/test/optimistic-merge.test.js`, `mobile/scripts/test/message-status.test.js`.
   - **Checkpoint 1 Gate:** `cd mobile && npx tsc --noEmit && npm run test:unit` (target: **74/74** lulus)
3. **Task 3** → `mobile/src/hooks/useReduceMotion.ts` (baru), `mobile/src/components/MessageStatusIcon.tsx` (baru).
   - Gate: `cd mobile && npx tsc --noEmit`
4. **Task 4** → `mobile/src/components/MessageBubble.tsx` (dedicated).
   - Gate: `cd mobile && npx tsc --noEmit && npm run test:unit`
5. **Task 5** → `mobile/src/components/ChatInputBar.tsx` (dedicated).
   - Gate: `cd mobile && npx tsc --noEmit && npm run test:unit`
6. **Task 6** → `mobile/src/screens/ChatScreen.tsx` (dedicated) + self-review.
   - **Final Gate:** `cd mobile && npx tsc --noEmit && npm run test:unit` (target: 0 TS error, **74/74** lulus) + `git diff --stat`.

---

## 3. Jebakan & Catatan Kritis (*Gotchas*)

1. **Jangan impor `react-native` di `mobile/src/utils/chatBubbleAnimation.ts`!** `_harness.js` hanya men-stub `Platform` dari `react-native`; impor `Animated`/`Easing` di file `utils/` akan membuat unit test Node gagal.
2. **Jangan rusakkan `lateOkAck` di `messageStatus.ts`:** di `applyAckToMessages`, pemeriksaan `if (nextStatus === target.status && nextId === target.id) return { messages: list, changed: null };` HARUS tetap berjalan sebelum menyalin `client_key`.
3. **Pisahkan `Animated.View` entrance dan `panX` swipe-to-reply di `MessageBubble.tsx`:** jangan menaruh `translateY`/`scale` pada `Animated.View` yang sama dengan `PanResponder` jika berisiko menimpa `transform: [{ translateX: panX }]`; pakai `<Animated.View>` di root container terluar untuk entrance.
4. **Jangan panggil `LayoutAnimation.configureNext()`** di `ChatScreen.tsx` (konflik dengan `FlatList inverted` + `maintainVisibleContentPosition`).
5. **Jangan panggil `markNew()` saat load history / hydrate / load older**, dan cek `isIncomingFromOther` pada WS `'message'` agar echo pesan sendiri tidak memicu animasi ganda.
6. **Gunakan range reading (`StartLine`/`EndLine`)** saat membaca `ChatScreen.tsx` (3.619 baris), `MessageBubble.tsx` (1.513 baris), dan `ChatInputBar.tsx` (1.119 baris) untuk hemat token.
7. **JANGAN `git commit`, JANGAN arsipkan `docs/plans/active/`, dan JANGAN sentuh `backend/` atau `frontend/`.** Setelah semua lulus, laporkan rincian perubahan + bukti hasil tes dan tanyakan konfirmasi pengguna.

---

## 4. Bukti Verifikasi (Diisi Oleh Eksekutor Setelah Task 6 Selesai)

- [x] `cd mobile && npx tsc --noEmit` → Exit code `0` (0 error TypeScript, diverifikasi ulang pasca-remediation audit)
- [x] `cd mobile && npm run test:unit` → **74/74** berkas uji lulus (termasuk uji regresi `resolveReconciledClientKey` di `chat-bubble-animation.test.js`, `optimistic-merge.test.js`, dan `message-status.test.js`)
- [x] `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` → `PASS=10 WARN=1 FAIL=0`
- [x] Perbaikan 4 temuan audit:
  1. `MessageContext.tsx` + `resolveReconciledClientKey` di `chatBubbleAnimation.ts`: preservasi `client_key` pada `reconcileHistory` & pengindeksan `existingMap` oleh `client_key`.
  2. `ChatInputBar.tsx`: memoisasi `sendCombinedScale` via `useRef` (menghilangkan alokasi `Animated.multiply` per ketukan karakter).
  3. `ChatInputBar.tsx`: reset `sendPressScale` & `sendRevealAnim` ke `1` saat `!isSendActive`.
  4. `ChatScreen.tsx`: lazy-init `animTrackerRef` (0 alokasi ulang per render) + konsistensi guard `user?.username` di `isIncomingFromOther`.
- [x] `git diff --stat` → Terverifikasi hanya menyentuh file `mobile/` sesuai rencana (0 perubahan di `backend/`, `frontend/`, `package.json`, `app.json`, `mobile/android/**`, `bubblePalette.ts`, `deletedBubble.ts`, `messageCache.ts`, `_harness.js`)
- [x] QA Perangkat Fisik Android (`RMX3506`, `2706294010BA1U6W`, APK QA `1.54.0 (89)` tanpa bump, grup `Test Share Group`): kirim 2 pesan beruntun (`✓✓`, tanpa kedip, tombol kirim normal di pengiriman ke-1 & ke-2), scroll cepat naik-turun stabil, *swipe-to-reply* + kirim balasan (`✓`) tanpa konflik animasi, header diam saat keyboard terbuka, uji balas dari HP lain (APK lama), **0 error / 0 warning native driver** di `logcat`.
