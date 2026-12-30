# Implementation Summary — Grup Mention Presisi (`@username` & `@all`) + Mute Notifikasi per Percakapan

> **Status**: `IMPLEMENTED & VERIFIED — WAITING FOR USER CONFIRMATION ("selesai")`
> **Tanggal**: 31-12-2026
> **Branch**: `dev`
> **Target**: Backend Go (`backend/`) + Mobile React Native (`mobile/`)

## Ringkasan Fitur yang Direncanakan
1. **Mention Presisi & `@all` (Grup)**:
   - Tabel terindeks `message_mentions` mencatat penerima mention per pesan (`direct` vs `all`) dan status bacanya (`read_at`).
   - Semua anggota grup boleh menggunakan `@all` (autocomplete paling atas saat mengetik `@`), dengan pengirim tidak men-tag diri sendiri, snapshot anggota aktif saat kirim, dan cooldown server 30 detik anti-banjir push.
   - Daftar Chat Mobile menampilkan badge **`@angka`** (mis. `@3`) di sebelah angka unread, tetap menyala cerah meski grup sedang di-mute.
   - Di dalam Grup Mobile:
     - Highlight 3 level pada bubble: mention orang lain (biru standar), mention ke **diri sendiri** (pill amber hangat + aksen border/tint bubble), dan **`@all`** (pill biru lembut + aksen border/tint bubble) — lengkap untuk Light & Dark Mode.
     - Tombol melayang **`@` + angka** di pojok kanan bawah untuk melompat kronologis ke pesan yang me-mention kita (termasuk pesan lama yang tertimbun via `around_message_id`).
     - Penandaan terbaca **presisi**: badge berkurang & hilang otomatis ketika pesan mention benar-benar terlihat di layar (`onViewableItemsChanged`, di-batch/debounce ke server).
2. **Mute Notifikasi per Percakapan (Grup & DM — Gaya WhatsApp)**:
   - Kolom terpisah `conversation_members.notify_muted` (aman dari bentrok kolom moderasi admin `muted_until`).
   - Mekanisme **Tekan & Tahan (Long-Press)** pada baris Grup/DM di Daftar Chat → Bottom Sheet dengan toggle **Bisukan Notifikasi** / **Bunyikan Notifikasi**.
   - Ikon **lonceng dicoret** (`bellOff`) tampil di sebelah kanan baris Daftar Chat dan di samping judul header chat saat percakapan di-mute; badge unread biasa meredup abu-abu.
   - **Perilaku Push Notification (Gaya WhatsApp)**: saat percakapan di-mute, push notifikasi bar HP untuk pesan biasa dan `@all` **ditahan**, namun **`@mention` personal** ke user tersebut **tetap tembus** ke bar HP. Di dalam aplikasi, badge `@angka` tetap tampil untuk semuanya.

## Peta Fase & Milestone
| Fase | Fokus | Task | Gate Verifikasi |
| :--- | :--- | :---: | :--- |
| **Fase 1** | Backend: Schema DB, Store, WS `@all` + Cooldown, Push Mute Filter, REST API | Task 1 – 3 | `go vet`, `go test -count=1 ./...`, `go test -race` |
| **Fase 2** | Mobile: API Client, SQLite Cache, `ConversationContext`, Chat List & Long-Press Mute | Task 4 – 6 | `tsc --noEmit`, `npm run test:unit` |
| **Fase 3** | Mobile: Autocomplete `@all`, Highlight 3-Level, Hook/Tombol `@`, Integrasi `ChatScreen` | Task 7 – 10 | `tsc`, `test:unit`, `stability-scan.sh`, `security-scan.sh` |

## Keputusan Kunci
- `DEC-01`: Tabel terindeks `message_mentions` untuk tracking presisi O(1) tanpa memindai JSON `messages.mentions`.
- `DEC-02`: Sentinel `"all"` pada `msg.Mentions` khusus `grp_*` + cooldown 30 detik (`MENTION_ALL_COOLDOWN`).
- `DEC-03`: Kolom terpisah `conversation_members.notify_muted` agar tidak bertabrakan dengan moderasi admin `muted_until`.
- `DEC-04`: Matriks filter push gaya WhatsApp (personal mention bypass mute; `@all` & pesan reguler ikut ter-mute).
- `DEC-05`: Endpoint REST mengikuti pola `/api/conversations/pin`, `/api/conversations/{id}/...`, serta query `around_message_id` (tanpa mengubah `GetMessageContext` milik `sub_*`).
- `DEC-06`: Cache lokal SQLite Mobile + Optimistic UI & rollback ramah offline.
- `DEC-07`: Isolasi modul (`mentions_store.go`, `chat_mentions_mute_handler.go`, `useUnreadMentions.ts`, `MentionJumpButton.tsx`) agar `ChatScreen.tsx` tidak membengkak.
- `DEC-08`: Guardrails stabilitas RN Fabric & kontras Light/Dark WCAG AA.
