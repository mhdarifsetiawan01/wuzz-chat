# HANDOVER.md — Panduan Eksekusi Turnkey (Standard / Lower-Tier Model Ready)

> **Target Pelaksana:** Gemini Hydrogen Medium / Flash atau sesi baru mana pun.
> **Prasyarat Wajib Sebelum Mulai:** Pastikan branch aktif adalah `dev` (`git branch --show-current`). Jika masih di `main`, STOP dan `git checkout dev`.

---

## 1. Urutan Eksekusi Copy-Pasteable

Jalankan tugas secara **berurutan** sesuai [IMPLEMENTATION_PLAN.md](./IMPLEMENTATION_PLAN.md) dan centang [IMPLEMENTATION_PROGRESS.md](./IMPLEMENTATION_PROGRESS.md) setiap selesai satu task:

```text
[Fase 1 — Backend]
  Task 1  -> Upload gate purpose=avatar + GetTicketOwner + R2GroupAvatarVerifier
  Task 2  -> UpdateGroupInfoEx + GroupService (remove_avatar, edit_info, R2 release) + ws.TypeGroupInfoUpdated
  Task 3  -> GroupHandler (MaxBytesReader, kontrak PATCH) + router rate limit + wire.go
  Task 4  -> Backend test suite (store, group, api)
  GATE 1  -> cd backend && go vet ./... && go test ./...

[Fase 2 — Mobile Foundation]
  Task 5  -> mobile/src/api/{media,types,groups}.ts + services/groupAvatarUpload.ts + unit test
  Task 6  -> mobile/src/i18n/{locales/{id,en}/{chat,groups},serverMessages}.ts + server-messages.test.js
  Task 7  -> mobile/src/components/group/GroupAvatarPickerSheet.tsx + group/index.ts + Avatar.tsx (file://)
  GATE 2  -> cd mobile && npx tsc --noEmit && npm run test:unit

[Fase 3 — Mobile Screens & Real-Time Sync]
  Task 8  -> NewGroupScreen.tsx + EditGroupInfoModal.tsx (deferred upload)
  Task 9  -> GroupInfoScreen.tsx ONLY (Hero Avatar edit/view/remove + edit_info RBAC)
  Task 10 -> ChatScreen.tsx ONLY (fix ghost avatar + group_info_updated in-memory patch)
  Task 11 -> ConversationContext.tsx (group_info_updated in-memory patch) + unit test
  GATE 3  -> cd mobile && npx tsc --noEmit && npm run test:unit

[Fase 4 — Docs & Final Audit]
  Task 12 -> OpenAPI (2 salinan identik!) + docs/domains + docs/BACKEND_API + docs/progress + docs/PROGRESS + backlog
  GATE 4  -> security-scan.sh + backend go test + mobile tsc & test:unit + frontend npm run build
```

---

## 2. Jebakan & Catatan Kritis (Ditemukan Saat Perencanaan — JANGAN TERJEBAK!)

1. **Method HTTP adalah `PATCH`, BUKAN `PUT`:**
   - Endpoint pembaruan grup adalah **`PATCH /api/groups/{id}`** (`backend/internal/api/group_handler.go:242` & `mobile/src/api/groups.ts:96`). Jangan mengubahnya ke `PUT`.
2. **`avatar_url: ""` TIDAK BOLEH menghapus avatar:**
   - `TestUpdateGroupInfoKeepsAvatarWhenOmitted` di `backend/internal/store/group_store_test.go:188` menjaga kontrak APK lama (`1.53.1 (88)` & `1.54.0 (89)`). Penghapusan avatar **hanya** terjadi bila `remove_avatar: true`.
3. **Jangan ubah signature `GroupRepository.UpdateGroupInfo`:**
   - Biarkan signature lama `UpdateGroupInfo(...)` utuh agar mock di `service_test.go` dan pemanggil lain tidak rusak. Tambah method baru `UpdateGroupInfoEx(ctx, opts)` di `SQLGroupStore` & `SQLGroupRepository`, lalu cek lewat optional interface `groupInfoExRepo` di `GroupService`.
4. **Hati-hati `Avatar.tsx` menolak `file://`:**
   - Saat ini `mobile/src/components/Avatar.tsx:95` hanya menerima `http://` dan `https://`. Di Task 7, izinkan `file://` dan `content://` agar pratinjau *deferred upload* di `NewGroupScreen` & `EditGroupInfoModal` tampil, **JANGAN** terima `data:` atau `javascript:`.
5. **Hati-hati bug *ghost avatar* di `ChatScreen.tsx:746-748` dan `3194`:**
   - Kode lama: `groupDetails?.avatar_url || conversation.avatar_url || conversation.peer_avatar_url`.
   - Saat foto dihapus (`groupDetails.avatar_url === ''`), operator `||` jatuh ke URL lama di `conversation.avatar_url`! Wajib pakai helper `resolveDisplayedGroupAvatarUrl(groupDetails, conversation.avatar_url || conversation.peer_avatar_url)` di kedua lokasi.
6. **Broadcast WS `BroadcastGroupSystemEvent` TIDAK mengirim `event_type`:**
   - `BroadcastGroupSystemEvent` hanya mengirim `type: "system"`, `from: "server"`, `room`, `content`. Untuk sinkronisasi real-time tanpa HTTP storm, pakai event baru **`ws.TypeGroupInfoUpdated`** (`"group_info_updated"`) lewat helper `notifyGroupMembersEvent` (sama persis seperti `notifyGroupOwnershipEvent` di `ownership_service.go`).
7. **Dua salinan OpenAPI HARUS identik byte-for-byte:**
   - `docs/openapi.yaml` dan `backend/internal/api/openapi.yaml` dijaga oleh `TestOpenAPISpecCopiesInSync`. Setelah mengedit `docs/openapi.yaml`, salin persis ke `backend/internal/api/openapi.yaml` (`cp docs/openapi.yaml backend/internal/api/openapi.yaml`). Selain itu, pastikan deskripsi YAML yang mengandung `": "` diberi tanda kutip ganda.
8. **Jangan lupa membersihkan file temporer kompresi:**
   - `uploadGroupAvatarImage` di `mobile/src/services/groupAvatarUpload.ts` wajib memanggil `cleanupTempImageUri(sourceUri, prepared.uri)` di blok `finally` (pola sama dengan `EditProfileModal.tsx:332`).
9. **Kompatibilitas `isSafeGroupAvatarURL` dengan `TestWave3_IsSafeGroupAvatarURL`:**
   - `TestWave3_IsSafeGroupAvatarURL` menguji bahwa `""`, `"emoji:🚀"`, `"/uploads/avatar.webp"`, `"https://media.wuzzhub.id/avatar/1.webp"`, dan `"data:image/webp;base64,..."` lolos `isSafeGroupAvatarURL`. Penegakan ketat "hanya R2 milik sendiri + magic bytes + kepemilikan tiket" dilakukan di `R2GroupAvatarVerifier` (yang aktif saat R2 storage aktif di produksi), sehingga tes unit lama tetap 100% lulus.
10. **Ukuran file besar (`GroupInfoScreen.tsx` 1.924 baris, `ChatScreen.tsx` 3.576 baris):**
    - Baca hanya rentang baris yang relevan (`StartLine`/`EndLine`) sesuai `token-optimization-guard`. Jangan membaca seluruh file.
11. **Dual-Platform Modal & Kontras Mobile:**
    - `GroupAvatarPickerSheet` wajib memakai `<Modal statusBarTranslucent={true} ...>`, `<KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : 'height'} style={{ flex: 1, justifyContent: 'flex-end' }}>`, backdrop `StyleSheet.absoluteFill`, `paddingBottom: Math.max(insets.bottom, spacing.lg)`, 0 raw hex, 0 emoji mentah sebagai ikon UI.
12. **i18n TypeScript strictness:**
    - `mobile/src/i18n/locales/en/chat.ts` dan `en/groups.ts` memakai `Record<keyof typeof idChat, string>` / `Record<keyof typeof idGroups, string>`. Setiap key baru di `id/*.ts` WAJIB ada pasangan persisnya di `en/*.ts`, kalau tidak `npx tsc --noEmit` akan gagal.

---

## 3. Instruksi Resume untuk Sesi Baru

Jika sesi terputus atau dilanjutkan oleh model lain (mis. Gemini Hydrogen Medium), cukup kirim instruksi berikut:

> *"Lanjutkan eksekusi rencana aktif Ganti & Hapus Foto Grup di Android. Baca `docs/plans/active/IMPLEMENTATION_PROGRESS.md`, `docs/plans/active/HANDOVER.md`, dan detail task berikutnya di `docs/plans/active/IMPLEMENTATION_PLAN.md`. Pastikan branch aktif adalah `dev`, lalu kerjakan mulai dari task pertama yang masih `[ ]` sesuai urutan dan jalankan verifikasi setiap task."*

---

## 4. Checklist Penyelesaian (Hanya Setelah Semua Task Selesai)
- [ ] Semua 12 task & 4 checkpoint di `IMPLEMENTATION_PROGRESS.md` berstatus `[x]`.
- [ ] Sertakan dalam laporan ke pengguna:
  1. Rincian perubahan backend & mobile.
  2. Bukti output `security-scan.sh`, `go test ./...`, `npx tsc --noEmit`, `npm run test:unit`, dan `npm run build` frontend.
  3. Daftar dokumen yang diperbarui.
  4. Peringatan deploy VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan pertanyaan izin deploy (DILARANG deploy mandiri).
  5. Pertanyaan konfirmasi: *"Apakah pekerjaan ini sudah dianggap selesai dan sesuai dengan keinginan Anda?"* (DILARANG `git commit` sebelum user menjawab selesai).
