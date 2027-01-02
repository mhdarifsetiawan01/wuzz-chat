# Turnkey Handover — Fitur Stiker Chat (Gratis & PRO) v1

> **Dokumen ini siap dipakai langsung di sesi baru oleh model standar / lebih kecil (Medium / Flash).** Ikuti urutan eksekusi di bawah satu task per langkah tanpa melompati checkpoint.

---

## 1. Instruksi Mulai Cepat (Copy-Paste Prompt untuk Sesi Baru)

```text
Baca docs/plans/active/AI_CONTEXT.md, docs/plans/active/IMPLEMENTATION_PLAN.md, dan docs/plans/active/IMPLEMENTATION_PROGRESS.md.
Pastikan branch aktif adalah `dev` (BUKAN `main`).
Eksekusi plan Fitur Stiker Chat (Gratis & PRO) v1 secara bertahap mulai dari Task 1 (BE-1) hingga Task 12 (MOB-7), patuhi desain persis sesuai mockup/stiker-mobile-alur-android.png dan mockup/stiker-admin-web.png, jalankan setiap Checkpoint sebelum lanjut ke fase berikutnya, dan perbarui IMPLEMENTATION_PROGRESS.md setiap task selesai.
Jangan jalankan git commit, git push, atau deploy VPS sebelum konfirmasi pengguna.
```

---

## 2. Urutan Eksekusi & Checkpoint Wajib

1. **Verifikasi Awal:** Jalankan `git branch --show-current` → wajib `dev`. Jika di `main`, STOP dan `git checkout dev`.
2. **Fase 1 (Backend):** `Task 1 (BE-1)` → `Task 2 (BE-2)` → `Task 3 (BE-3)` → **Checkpoint 1**:
   ```bash
   cd backend && go vet ./... && go test -count=1 ./... && go test -race -count=1 ./internal/ws/... ./internal/api/... ./internal/store/...
   ```
3. **Fase 2 (Admin Web):** `Task 4 (ADM-1)` → `Task 5 (ADM-2)` → **Checkpoint 2**:
   ```bash
   cd frontend && npx tsc --noEmit && npm run build
   ```
4. **Fase 3 (Mobile Core & Modular UI):** `Task 6 (MOB-1)` → `Task 7 (MOB-2)` → `Task 8 (MOB-3)` → `Task 9 (MOB-4)` → **Checkpoint 3**:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
5. **Fase 4 (Surgical Wiring File Besar Mobile):**
   - `Task 10 (MOB-5)` — HANYA `ChatInputBar.tsx` (baca range baris sekitar 40–160, 200–360, 720–830; jangan baca seluruh 1.296 baris).
   - `Task 11 (MOB-6)` — `MessageBubble.tsx` (baca range sekitar 380–640), `MessageActionSheet.tsx`, `ChatListItem.tsx`.
   - `Task 12 (MOB-7)` — `ChatScreen.tsx` (baca range sekitar 640–680, 1900–2000, 2530–2570, 3440–3690) + `sticker-ui-safety.test.js`.
6. **Checkpoint 4 (Final Gate — Wajib Semua Hijau):**
   ```bash
   cd backend && go vet ./... && go test -count=1 ./... && go test -race -count=1 ./internal/ws/... ./internal/api/... ./internal/store/...
   cd frontend && npx tsc --noEmit && npm run build
   cd mobile && npx tsc --noEmit && npm run test:unit
   bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```

---

## 3. Daftar Gotchas / Traps Kritis (Jangan Sampai Terlewat!)

| # | Trap | Cara Mencegah |
| :--- | :--- | :--- |
| 1 | **File stiker R2 terhapus otomatis saat pesan/akun dihapus** | Wajib proteksi di `media_release.go` (`stillReferenced` & `IsReferencedElsewhere`) + `account_eraser.go` (`media_type <> 'sticker'` + lindungi `stickers.image_url` & `sticker_packs.cover_url`). |
| 2 | **Import `@react-native-async-storage/async-storage` atau `expo-linear-gradient`** | **TIDAK TERPASANG** di `mobile/package.json`. Gunakan `expo-file-system/legacy` (pola `appConfigStore.ts`) dan `react-native-svg` (`LinearGradient`). |
| 3 | **Tombol `Upgrade PRO` di DM tidak membuka modal** | Di `ChatScreen.tsx`, `<ProPlanModal>` sebelumnya dibungkus `{isParentGroup && ...}`. Wajib dibuka untuk DM & Grup (`{showProPlanModal ? <ProPlanModal ... /> : null}`). |
| 4 | **User non-PRO bypass PRO via forward stiker** | Pastikan `StickerGate` di `ws/client.go` memvalidasi setiap `media_type == "sticker"` (karena forward mobile mengirim lewat WS `sendMessage`). |
| 5 | **Stiker malah tampil di dalam bubble gambar putih/biru** | Di `MessageBubble.tsx`, definisikan `isSticker` **SEBELUM** `isImage`, dan tambahkan `!isSticker` pada kondisi `isImage`/`isAudio`/`isDocument`. |
| 6 | **Android Fabric crash / Modal gap bawah** | Semua `<Modal>` wajib `statusBarTranslucent={true}` + conditional mount; `FlatList` `numColumns={4}` statis; tidak ada `Animated.interpolate` inline. |
| 7 | **Test Node gagal memuat file `.ts` yang mengimport `react-native`** | Pisahkan seluruh helper logika ke `mobile/src/utils/stickerHelpers.ts` (zero RN imports) dan uji lewat `loadFresh` dari `mobile/scripts/test/_harness`. |

---

## 4. Checklist Sebelum Melapor Selesai ke Pengguna

- [ ] Seluruh 12 task di `IMPLEMENTATION_PROGRESS.md` bertanda `[x]`.
- [ ] Semua perintah di **Checkpoint 4** lulus 100% (`FAIL=0` pada kedua scanner).
- [ ] Tidak ada server dev/backend yang tertinggal hidup di background.
- [ ] Sertakan **Peringatan Deployment Backend (VPS)** (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) karena `backend/` diubah.
- [ ] Tanyakan konfirmasi ke pengguna (*"Apakah pekerjaan ini sudah dianggap selesai dan sesuai dengan keinginan Anda?"*) — **JANGAN** commit, archive, atau push sebelum pengguna menjawab `"selesai"`.
