# AI Context — Polish UI/UX Gelembung Chat (Mobile Only)

> **Target Eksekutor:** Model standar / lower-tier (seperti Gemini Hydrogen Medium) dalam sesi baru tanpa perlu menebak arsitektur.  
> **Branch Wajib:** `dev` (DILARANG KERAS bekerja atau commit di `main`).  
> **Cakupan Repo:** `mobile/` SAJA. **DILARANG** menyentuh `backend/` atau `frontend/`.

---

## 1. Tujuan & Spesifikasi Sumber

Memperhalus keluarnya gelembung chat (*message bubble*) di **Mobile Android** agar tidak lagi terasa kaku (*snap-in*), menghilangkan kedip (*flicker/remount*) saat pesan optimistik mendapat ACK server, menambahkan *micro-interaction* lembut pada ikon status & tombol kirim, serta tetap ringan 60fps tanpa dependensi native baru.

- **Spesifikasi Backlog Disepakati:** [`../backlog/CHAT_BUBBLE_ANIMATION.md`](../backlog/CHAT_BUBBLE_ANIMATION.md)
- **Domain Messaging:** [`../../domains/MESSAGING_CHAT.md`](../../domains/MESSAGING_CHAT.md)

---

## 2. Fakta Lingkungan & Stack `mobile/`

- **Framework:** Expo `~57.0.25`, React `19.2.3`, React Native `0.86.3`, TypeScript `~6.0.3`.
- **Animasi:** Gunakan **`Animated` bawaan `react-native` dengan `useNativeDriver: true`**. **DILARANG** memasang library baru (seperti `react-native-reanimated` atau `moti`).
- **Testing Harness (`mobile/scripts/test/_harness.js`):**
  - Menjalankan `npm run test:unit` dari folder `mobile/` mengeksekusi setiap `mobile/scripts/test/*.test.js` dalam proses Node terpisah.
  - `_harness.js` mentranspile file `.ts` di `mobile/src/` dan hanya men-stub `react-native` sebagai `{ Platform: { OS: 'android' } }`.
  - **ATURAN KERAS:** Modul utilitas murni (`mobile/src/utils/*.ts`) **DILARANG** mengimpor `react-native` agar tetap bisa diuji langsung via `loadFresh([...])` di `_harness.js`.
- **Perintah Verifikasi Wajib (dari root workspace):**
  - Typecheck: `cd mobile && npx tsc --noEmit` (target: 0 error)
  - Unit Test: `cd mobile && npm run test:unit` (baseline: **73/73** lulus; setelah Task 1–6 selesai: **74/74** lulus)

---

## 3. Batasan Keras & Do-Not-Touch List

### File yang DILARANG Disentuh (Out of Scope)
- Seluruh `backend/**` (0 perubahan API/WS/DB)
- Seluruh `frontend/**` (khusus Mobile, Web sengaja dikecualikan)
- `mobile/package.json`, `mobile/app.json`, `mobile/android/**` (0 dependensi native baru, 0 perubahan manifest/Gradle)
- `mobile/src/theme/bubblePalette.ts` & `mobile/src/theme/deletedBubble.ts` (warna & kontras WCAG 2.1 AA sudah teruji)
- `mobile/src/services/messageCache.ts` & schema SQLite lokal (`client_key` bersifat non-persisten di memori)
- `mobile/scripts/test/_harness.js` (tidak perlu diubah)

### Invarian Runtime yang WAJIB Dijaga
1. **DILARANG menggunakan `LayoutAnimation.configureNext()`** di `ChatScreen.tsx`: `FlatList` memakai `inverted` + `maintainVisibleContentPosition` (RN 0.86 Fabric Android) di mana `LayoutAnimation` memicu *scroll jump* & gangguan momentum scroll.
2. **DILARANG merusak `PanResponder` swipe-to-reply (`panX`)** di `MessageBubble.tsx`: animasi masuk (`translateY`, `scale`, `opacity`) diletakkan pada wrapper `Animated.View` terpisah dari `Animated.View` yang membawa `translateX: panX`.
3. **DILARANG membuat listener `AccessibilityInfo` per bubble:** `useReduceMotion` wajib memakai 1 listener singleton di level modul, lalu dipanggil **1 kali di `ChatScreen`** (dan **1 kali di `ChatInputBar`**), bukan di dalam `MessageBubble`.
4. **DILARANG memecahkan tes regresi lama:** khususnya `message-status.test.js` (`lateOkAck` wajib tetap mengembalikan `changed: null`), `optimistic-merge.test.js` (aturan `media_url` video vs gambar tidak boleh berubah), dan `bubble-palette-contrast.test.js`.
5. **DILARANG merusak layout keyboard Android 11–16+:** jangan ubah struktur `KeyboardAvoidingView`, header isolasi, atau safe-area inset bawah pada `ChatScreen.tsx` & `ChatInputBar.tsx`.
6. **DILARANG `git commit` atau mengarsipkan rencana** sebelum pengguna secara eksplisit menyatakan `"selesai"`.
