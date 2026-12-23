# AI_CONTEXT.md — Group Permissions & Moderation Suite

> **Status:** Menunggu Persetujuan Rencana (*Plan Ready — Do NOT execute code until user approves*)
> **Branch Kerja:** `dev` (DILARANG KERAS bekerja atau commit di `main`)
> **Dirancang agar dapat dieksekusi secara mandiri oleh model AI standar/ringan tanpa menebak jalur berkas atau kontrak.**

---

## 1. Tujuan & Batas Ruang Lingkup
Menghadirkan kontrol moderasi & izin grup induk (`grp_`) + pewarisan moderasi ke Forum Topik (`sub_`) pada **Backend Go** dan **Mobile React Native**:
1. **Bisukan Member Tertentu (`muted_until`)** — durasi `15m`, `1h`, `24h`, `7d`, `permanent`, dan `unmute`; berlaku di `grp_` **dan** seluruh `sub_` di bawahnya.
2. **Penegakan + UI Izin Member Grup Induk (`group_permissions.member_permissions`)** — `send_messages` (mode hanya admin), `send_media`, `send_links` (baru), dan `slow_mode_seconds` (`0|10|30|60|300`, baru). **Hanya berlaku di `grp_`** (Forum Topik `sub_` tetap bebas berdiskusi, kecuali user sedang dibisukan).
3. **Hapus Pesan Member oleh Creator/Admin (`delete_messages`)** — berlaku di `grp_` & `sub_`, tanpa batas waktu 60 detik, melepas media R2 lewat `MediaReleaser`, dengan teks `"🚫 Pesan ini dihapus oleh Admin"`.
4. **Perbaikan Bug Eksisting Client (`mobile/src/api/groups.ts`)** — `updateGroupPermissions` saat ini mengirim `PUT` (salah, backend menerima `PATCH`) dan `getGroupPermissions` tidak men-unwrap `{ permissions: ... }`.

**Di Luar Ruang Lingkup (*Out of Scope*):**
- Tidak mengubah UI Web Chat (`frontend/` sedang dijeda `NEXT_PUBLIC_WEB_PAUSED=true`; cukup pastikan `npm run build` tetap lulus).
- Tidak mengubah `appConfigStore` / `/api/config` (izin grup adalah otorisasi per-grup, bukan konfigurasi visual global).
- Tidak mengubah aturan monetisasi Star/Forum/AdMob (`ADS_AND_REWARDS_PLAN.md` tidak terdampak).
- Tidak menaikkan `version`/`versionCode`, tidak menjalankan deploy VPS, dan tidak build APK/AAB.

---

## 2. Peta Kode Eksisting (100% Terverifikasi)

### Backend (`backend/`)
- Skema & migrasi: `backend/internal/store/sql.go` (kolom `conversation_members` di baris ~140, ~957–1018 Postgres, ~1055–1119 SQLite; `DeleteMessage` di baris ~1950).
- Kebijakan izin grup: `backend/internal/store/group_permissions.go` (`MemberPermissions`, `AdminPermissions`, `GroupPermissionStore`).
- Entitas grup: `backend/internal/store/group_store.go` (`GroupMemberItem`, `GroupDetails`), `backend/internal/store/sql_group_store.go` (`GetGroupDetails`, `GetUserRoleInGroup`).
- Handler grup & izin: `backend/internal/api/group_handler.go` (routing sub-path baris ~345–360), `backend/internal/api/group_permissions_handler.go`.
- Hapus pesan: `backend/internal/messaging/service.go` (`DeleteMessage` baris ~125), `backend/internal/messaging/repository.go`, `backend/internal/messaging/infra/sql_repository.go`, `backend/internal/api/chat_handler.go` (`DeleteMessage` baris ~407).
- WebSocket: `backend/internal/ws/hub.go` (`RoomAuthorizationChecker` baris ~42), `backend/internal/ws/client.go` (`onMessage` baris ~370), `backend/internal/ws/message.go` (konstanta tipe event WS).
- Wiring: `backend/internal/app/wire.go`.
- OpenAPI: `backend/internal/api/openapi.yaml` **WAJIB identik** dengan `docs/openapi.yaml` (dijaga `TestOpenAPISpecCopiesInSync`).

### Mobile (`mobile/`)
- API grup & tipe: `mobile/src/api/groups.ts` (baris ~175–215), `mobile/src/api/types.ts`.
- Pengaturan grup: `mobile/src/screens/GroupSettingsScreen.tsx` (memakai `GroupedSection`/`GroupedRow` & `Switch`).
- Info grup & daftar anggota: `mobile/src/screens/GroupInfoScreen.tsx` (`handleMemberPress` baris ~387, bottom sheet aksi anggota).
- Ruang obrolan: `mobile/src/screens/ChatScreen.tsx` (`handleDeleteMessage` baris ~1707, `MessageActionSheet` baris ~2805, input bar lock & banner expired).
- Menu aksi pesan: `mobile/src/components/MessageActionSheet.tsx` (`canDeleteForEveryone` baris ~87).
- Konteks pesan & WS: `mobile/src/context/MessageContext.tsx` & `mobile/src/services/websocket.ts`.

---

## 3. Jebakan Kritis & Aturan Wajib (WAJIB DIBACA SEBELUM MULAI)
1. **DATABASE PRODUKSI DI `backend/.env`:** JANGAN pernah menjalankan binary server dari direktori `backend/` atau memakai `.env` lokal. Seluruh pengujian backend dilakukan lewat `go test` (SQLite in-memory / temp file).
2. **Postgres vs SQLite:** Semua query baru di `store` WAJIB memakai `s.q(...)` (`rebindQuery`) atau cabang `s.driverName == "postgres"` (`$1` vs `?`). Semua `ALTER TABLE` di `autoMigrate` wajib ditambahkan di **kedua cabang** (Postgres `ADD COLUMN IF NOT EXISTS` dan SQLite `ADD COLUMN`).
3. **OpenAPI Sync:** Setelah mengedit `backend/internal/api/openapi.yaml`, wajib jalankan `cp backend/internal/api/openapi.yaml docs/openapi.yaml` dan pastikan `go test ./internal/api -run TestOpenAPISpecCopiesInSync` PASS.
4. **Aturan UI Mobile (`mobile/DESIGN.md` & `AGENTS.md`):**
   - **0 raw hex color** — wajib pakai token `colors.*` dari `useTheme()`.
   - **0 emoji mentah di ikon UI** — pakai komponen ikon (`Feather`/`Ionicons`/ikon sistem proyek).
   - **Header layar wajib di luar `KeyboardAvoidingView`**.
   - **Bottom Sheet Modal wajib:** `statusBarTranslucent={true}`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`, `justifyContent: 'flex-end'` (flush bottom), `paddingBottom: Math.max(insets.bottom, spacing.lg)`.
   - **Kontras tombol:** tombol terang/sekunder wajib teks gelap (`colors.textPrimary`), bukan `colors.textOnAccent`.
5. **Backward Compatibility APK Lama (`1.47.1 / 81`):**
   - Semua field baru di REST & WS harus **opsional/aditif** (`omitempty`).
   - `GET /api/groups/{id}/permissions` wajib mempertahankan wrapper `{"permissions": {...}}`.
   - `decodeMemberPerms` & `decodeAdminPerms` wajib mengisi default `true` untuk `send_links`, `mute_members`, `delete_messages` agar grup lama tidak tiba-tiba terkunci.
6. **Larangan Mutlak:** Jangan `git commit` sebelum user bilang `"selesai"`, jangan `git push`, jangan deploy VPS, jangan build APK/AAB, jangan ubah `version`/`versionCode`.
