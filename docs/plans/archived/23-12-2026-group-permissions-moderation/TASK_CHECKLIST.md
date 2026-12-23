# TASK_CHECKLIST.md — Group Permissions & Moderation Suite

- [ ] T1.1: Tambah kolom `muted_until`, `muted_by`, `mute_reason` di `backend/internal/store/sql.go` (Postgres & SQLite)
- [ ] T1.2: Tambah `SendLinks`, `SlowModeSeconds`, `MuteMembers`, `DeleteMessages` & validasi di `backend/internal/store/group_permissions.go`
- [ ] T1.3: Implementasi `MuteMember`, `UnmuteMember`, `GetMemberMuteStatus`, `ResolveParentGroupID` + unit test `store`
- [ ] T1.4: Enrich `GroupMemberItem` & `GroupDetails` dengan info mute & `member_permissions` di `sql_group_store.go`
- [ ] T2.1: Tambah konstanta event WS moderasi grup di `backend/internal/ws/message.go`
- [ ] T2.2: Tambah rute & handler `POST|DELETE /api/groups/{id}/members/{uid}/mute` + broadcast real-time di `group_handler.go` & `group_permissions_handler.go`
- [ ] T2.3: Perbarui `backend/internal/api/openapi.yaml` & salin ke `docs/openapi.yaml` (`TestOpenAPISpecCopiesInSync` PASS)
- [ ] T3.1: Implementasi `StoreGroupModerationChecker` (`ContainsLink`, mute, `send_messages`, `send_media`, `send_links`, bounded slow mode) di `backend/internal/ws/group_moderation.go`
- [ ] T3.2: Tegakkan di `ws/client.go` (`onMessage`) dan `messaging/service.go` (`EditMessage`), wire di `app/wire.go` + unit test
- [ ] T4.1: Implementasi `DeleteMessageAsModerator` (`store/sql.go`) + RBAC hapus pesan moderator & R2 release di `messaging/service.go` + unit test
- [ ] T5.1: Fix `mobile/src/api/groups.ts` (`PATCH`, unwrap `{permissions}`) + tipe TS `types.ts` + endpoint mute/unmute
- [ ] T5.2: Buat `mobile/src/utils/groupModeration.ts` + unit test `mobile/scripts/test/group-moderation.test.js`
- [ ] T5.3: Tambah seksi Izin Anggota & Izin Admin di `mobile/src/screens/GroupSettingsScreen.tsx`
- [ ] T5.4: Tambah aksi Bisukan/Lepas Bisukan & lencana bisu di `mobile/src/screens/GroupInfoScreen.tsx`
- [ ] T6.1: Tangani event WS moderasi & teks `message_deleted` server di `mobile/src/context/MessageContext.tsx`
- [ ] T6.2: Tambah opsi Hapus Pesan (Admin) di `mobile/src/components/MessageActionSheet.tsx`
- [ ] T6.3: Kunci input bar (mute / hanya admin / media / slow mode countdown) & aksi hapus admin di `mobile/src/screens/ChatScreen.tsx`
- [ ] T6.4: Jalankan automated test penuh (`backend`, `mobile`, `frontend`, `security-scan.sh`) & sinkronisasi dokumen
