# IMPLEMENTATION_PROGRESS.md — Group Permissions & Moderation Suite

> Legenda: `[ ]` Belum mulai | `[/]` Sedang dikerjakan | `[x]` Selesai & terverifikasi

## Milestone 1 — Backend Schema, Store & REST
- [x] **Task 1:** Migrasi kolom `muted_until`/`muted_by`/`mute_reason` (`sql.go`), perluasan `MemberPermissions`/`AdminPermissions`, `MuteMember`/`UnmuteMember`/`GetMemberMuteStatus` (`group_permissions.go`), enrich `GroupDetails`/`GroupMemberItem` (`sql_group_store.go`), unit test `store`.
- [x] **Task 2:** Event WS `group_permissions_updated`/`group_member_muted`/`group_member_unmuted` (`ws/message.go`), endpoint `POST|DELETE /api/groups/{id}/members/{uid}/mute`, perluasan `GET|PATCH /permissions`, sinkronisasi `openapi.yaml` (kedua salinan), unit test `api`.

## Milestone 2 — Backend Enforcement (WS & Moderator Delete)
- [x] **Task 3:** Interface `GroupModerationChecker` (`ws/hub.go`), `StoreGroupModerationChecker` + `ContainsLink` + slow mode (`ws/group_moderation.go`), enforcement `onMessage` (`ws/client.go`) & `EditMessage` (`messaging/service.go`), wiring (`app/wire.go`), unit test `ws`.
- [x] **Task 4:** `DeleteMessageAsModerator` (`store/sql.go`), `GroupDeleteAuthorizer` & integrasi `DeleteMessage` + R2 `MediaReleaser` (`messaging/service.go`), wiring (`app/wire.go`), unit test `messaging`.
- [x] **Checkpoint Backend:** `go vet ./...`, `go build ./...`, seluruh suite tes backend + `TestOpenAPISpecCopiesInSync` PASS 100%.

## Milestone 3 — Mobile Client, UI & Docs Sync
- [x] **Task 5:** Perbaiki `groupsApi` (`PUT`→`PATCH`, unwrap `{permissions}`, tipe TS + endpoint mute), helper murni `groupModeration.ts` + unit test, UI `GroupSettingsScreen` (Izin Member & Izin Admin), UI `GroupInfoScreen` (aksi Bisukan/Lepas Bisukan + lencana status bisu).
- [x] **Task 6:** Integrasi WS real-time di `ChatScreen.tsx`, tombol **Hapus untuk Semua (Admin)** di `MessageActionSheet.tsx`, kunci input bar + slow mode countdown di `ChatScreen.tsx`, verifikasi penuh (`backend`, `mobile`, `frontend`, `security-scan.sh`), dan sinkronisasi dokumen (`GROUP_FORUM.md`, `PROGRESS.md`, `progress/BACKEND.md`, `progress/MOBILE.md`, kedua `openapi.yaml`).
- [x] **Self-Review & Laporan:** Siap ditinjau pengguna (menunggu konfirmasi `"selesai"` sebelum arsip & commit).
