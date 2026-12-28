# Implementation Plan — Voice Room UI/UX Polish & FCM Notification Fix

## Tujuan
Menyelesaikan seluruh isu desain/UI/UX pada fitur **Group Voice Room (Meeting & Podcast)** di daftar chat dan mini bar global (mengadopsi pola bersih ala WhatsApp) sekaligus memperbaiki bug **FCM Push Notification** agar anggota grup yang offline/di luar room menerima notifikasi yang jelas dengan nama grup dan judul sesi.

---

## Rincian Tugas Atomik

### Task 1 — Backend: Perbaiki Payload FCM & Web Push untuk `voice_room_card`
- **Target Files (3 file)**:
  1. `backend/internal/push/push.go`
  2. `backend/internal/app/wire.go`
  3. `backend/internal/push/push_test.go` (atau file test baru `backend/internal/push/voice_push_test.go`)
- **Exact Contracts & Logic**:
  - Di `backend/internal/push/push.go`:
    - Tambah field opsional pada `Service`: `groupTitleResolver func(groupID string) string`.
    - Tambah method:
      ```go
      func (s *Service) SetGroupTitleResolver(fn func(groupID string) string)
      ```
    - Tambah helper murni `formatVoiceRoomCardPush(content string) (mode string, body string)`:
      - Trim `content`.
      - Jika diawali `"Podcast:"` (case-insensitive atau exact prefix): `topic = strings.TrimSpace(...)`; `mode = "podcast"`; jika `topic != ""` ➔ `"🎧 Podcast dimulai: " + topic`, else `"🎧 Podcast sedang berlangsung"`.
      - Jika diawali `"Meeting:"`: `topic = strings.TrimSpace(...)`; `mode = "meeting"`; jika `topic != ""` ➔ `"🎙️ Meeting dimulai: " + topic`, else `"🎙️ Meeting sedang berlangsung"`.
      - Default: `mode = "meeting"`, jika `content != ""` ➔ `"🎙️ Obrolan suara: " + content`, else `"🎙️ Obrolan suara sedang berlangsung"`.
    - Di `NotifyOfflineRecipients`:
      - Sebelum menyusun `payloadObj`, cek jika `mediaType == "voice_room_card"`:
        - `voiceMode, bodyText := formatVoiceRoomCardPush(content)`
        - Resolve `title`: panggil `groupTitleResolver(roomID)` jika terpasang dan non-empty; jika kosong dan `senderNickname != ""` dan `!strings.EqualFold(senderNickname, "sistem")` pakai `senderNickname`; jika tetap kosong pakai `"Wuzz Chat"`.
        - Set `payloadObj.Title = title`, `payloadObj.Body = bodyText`, `payloadObj.Tag = "voice-" + roomID`.
        - Set `payloadObj.Data`:
          - `"sender_nickname": title` (penting karena `buildFCMData` & mobile `notificationTarget.ts` memakai `sender_nickname` sebagai title notifikasi & header fallback!)
          - `"encrypted_content": bodyText` (plaintext ramah sehingga APK lama maupun baru langsung menampilkan teks bersih)
          - `"media_type": ""` (dikosongkan pada push payload agar APK lama TIDAK jatuh ke `default: '📎 Mengirim lampiran'`)
          - `"event_type": "voice_room_started"`
          - `"voice_mode": voiceMode`
          - Pertahankan `"message_id"`, `"room_id"`, `"sender_id"`, `"url": "/chat?room=" + roomID`.
  - Di `backend/internal/app/wire.go`:
    - Setelah `pushService` dan `groupStore` siap, pasang:
      ```go
      if pushService != nil && groupStore != nil {
          pushService.SetGroupTitleResolver(func(groupID string) string {
              if grp, err := groupStore.GetGroupSummary(groupID); err == nil && grp != nil {
                  return strings.TrimSpace(grp.Title)
              }
              return ""
          })
      }
      ```
- **Tests (`backend/internal/push/voice_push_test.go`)**:
  - Test `NotifyOfflineRecipients` untuk `mediaType == "voice_room_card"` mode Meeting & Podcast dengan `groupTitleResolver` aktif:
    - Verifikasi FCM `data["sender_nickname"] == "Ruang Kreator Demo"` (bukan `"Sistem"`).
    - Verifikasi FCM `data["encrypted_content"] == "🎙️ Meeting dimulai: Tes miting"` / `"🎧 Podcast dimulai: to talk"`.
    - Verifikasi FCM `data["media_type"] == ""`, `data["event_type"] == "voice_room_started"`, `data["voice_mode"] == "meeting"|"podcast"`.
    - Verifikasi Web Push payload `Title` & `Body` identik dan tidak pernah `"📎 Mengirim lampiran"`.
  - Test fallback ketika `groupTitleResolver` nil / gagal: tidak panic, title tidak `"Sistem"`.
- **Verification**: `cd backend && go test -v ./internal/push/... ./internal/ws/... ./internal/voice/...`

---

### Task 2 — Mobile: Defense-in-Depth FCM Formatter untuk `voice_room_card`
- **Target Files (3 file)**:
  1. `mobile/src/utils/voiceSession.ts`
  2. `mobile/src/services/notificationBackgroundTask.ts`
  3. `mobile/scripts/test/voice-session.test.js`
- **Exact Contracts & Logic**:
  - Di `mobile/src/utils/voiceSession.ts`:
    - Tambah pure helper:
      ```ts
      export function formatVoiceCardPreviewText(
        rawContent: string,
        labels?: { meeting: string; podcast: string }
      ): { mode: VoiceMode; topic: string; formatted: string } | null
      ```
      - Mengenali prefix `Meeting:` / `Podcast:` (atau `media_type === 'voice_room_card'`).
      - Mengembalikan `{ mode: 'meeting', topic: 'Tes miting', formatted: '🎙️ Meeting: Tes miting' }` atau `{ mode: 'podcast', topic: 'to talk', formatted: '🎧 Podcast: to talk' }` (bila `topic` kosong, cukup `'🎙️ Meeting'` / `'🎧 Podcast'`).
    - Tambah helper `formatVoiceNotificationBody(rawContent: string): string`:
      - Jika sudah diawali `🎙️` atau `🎧` (sudah diformat backend), kembalikan langsung.
      - Jika diawali `Podcast:` / `Meeting:`, format menjadi `🎧 Podcast: <topic>` / `🎙️ Meeting: <topic>`.
      - Fallback: `🎙️ Obrolan suara`.
  - Di `mobile/src/services/notificationBackgroundTask.ts`:
    - Di `decryptNotificationPayload` cabang non-terenkripsi (`if (!isEncryptedMessage(rawContent))`):
      - Jika `mediaType === 'voice_room_card'` atau `data.event_type === 'voice_room_started'`, kembalikan `body = formatVoiceNotificationBody(rawContent)` (TIDAK memanggil `formatMediaSnippet('voice_room_card')` yang menghasilkan `'📎 Mengirim lampiran'`).
    - Di `formatMediaSnippet(mediaType)`: tambahkan `case 'voice_room_card': return '🎙️ Obrolan suara';` sebagai pengaman terakhir.
- **Verification**: `cd mobile && npm run test:unit`

---

### Task 3 — Mobile: Perbaiki Double Safe-Area Top Gap & UX `GlobalVoiceMiniBar`
- **Target Files (4 file)**:
  1. `mobile/src/components/voice/GlobalVoiceMiniBar.tsx`
  2. `mobile/App.tsx`
  3. `mobile/src/i18n/locales/en/voice.ts`
  4. `mobile/src/i18n/locales/id/voice.ts`
- **Exact Contracts & Logic**:
  - Tambah key i18n di `en/voice.ts` & `id/voice.ts`:
    - `'voice.mini.participants'`: EN `'{{count}} joined'` / ID `'{{count}} bergabung'`
    - `'voice.mini.timeLeft'`: EN `'{{time}} left'` / ID `'sisa {{time}}'`
    - `'voice.mini.returnA11y'`: EN `'Return to voice room'` / ID `'Kembali ke ruang suara'`
  - Di `mobile/src/components/voice/GlobalVoiceMiniBar.tsx`:
    - Export `GlobalVoiceMiniBarLayout: React.FC<{ children: React.ReactNode }>` (mengikuti pola persis `UpdateBannerLayout` & `GoogleLinkBannerLayout`):
      - `const visible = Boolean(currentRoom && isMinimized);`
      - Merender `<View style={styles.root}>` berisi bar (ketika `visible`, dengan `paddingTop: insets.top + 6`) dan membungkus `{children}` dengan:
        ```tsx
        <SafeAreaInsetsContext.Provider value={visible ? { ...insets, top: 0 } : insets}>
          <View style={styles.root}>{children}</View>
        </SafeAreaInsetsContext.Provider>
        ```
      - Pertahankan juga export `GlobalVoiceMiniBar` bila ada referensi lain (atau jadikan internal sub-komponen yang dipakai `GlobalVoiceMiniBarLayout`).
    - Poles visual & UX bar:
      - Tampilkan ikon mode (`mic` emerald `#10B981` untuk Meeting, `headphones` ungu `#A78BFA` untuk Podcast) atau pill kecil + judul room.
      - Baris meta gunakan i18n: `${t('voice.mini.participants', { count: String(participants.length) })} · ${t('voice.mini.timeLeft', { time: formatVoiceCountdown(remainingSeconds) })}`.
      - Tambahkan ikon kecil `chevronUp` (warna redup `#94A3B8`) di sisi kanan `body` (sebelum tombol mic/leave) sebagai affordance bahwa bar dapat diketuk untuk membuka kembali room.
  - Di `mobile/App.tsx`:
    - Bungkus pohon konten:
      ```tsx
      <GlobalVoiceMiniBarLayout>
        <GoogleLinkBannerLayout enabled={isAuthenticated}>
          <UpdateBannerLayout enabled={isAuthenticated}>
            {renderContent()}
          </UpdateBannerLayout>
        </GoogleLinkBannerLayout>
      </GlobalVoiceMiniBarLayout>
      ```
    - Dengan demikian saat mini bar aktif, `GoogleLinkBannerLayout`, `UpdateBannerLayout`, `RecentChatsScreen`, dan `ChatScreen` otomatis menerima `insets.top = 0` — **nol celah kosong ganda**.
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

---

### Task 4 — Mobile: Daftar Chat Gaya WhatsApp untuk Active Meeting/Podcast & Preview Bersih
- **Target Files (5 file)**:
  1. `mobile/src/components/ChatListItem.tsx`
  2. `mobile/src/screens/RecentChatsScreen.tsx`
  3. `mobile/src/i18n/locales/en/chats.ts`
  4. `mobile/src/i18n/locales/id/chats.ts`
  5. `mobile/scripts/test/voice-session.test.js`
- **Exact Contracts & Logic**:
  - Tambah key i18n di `en/chats.ts` & `id/chats.ts`:
    - `'chats.item.activeMeeting'`: EN `'Meeting'` / ID `'Meeting'`
    - `'chats.item.activePodcast'`: EN `'Podcast'` / ID `'Podcast'`
    - `'chats.item.voiceJoined'`: EN `'{{count}} joined'` / ID `'{{count}} bergabung'`
  - Di `mobile/src/screens/RecentChatsScreen.tsx`:
    - Teruskan `activeVoice={gid ? activeVoiceByGroup[gid] ?? null : null}` ke `<ChatListItem />` (menggantikan boolean `hasActiveVoice` saja, tetap boleh simpan prop opsional untuk kompatibilitas).
  - Di `mobile/src/components/ChatListItem.tsx`:
    - Props baru: `activeVoice?: ActiveVoiceInfo | null;` (dengan `const isVoiceActive = Boolean(activeVoice && activeVoice.room?.status === 'active');`).
    - **Baris atas (Header nama grup)**:
      - **Hapus pill `AUDIO`** dari `nameContainer`.
      - Tambah `flexShrink: 0` pada `groupTypeTag` agar tag `Group` tidak pernah terpotong menjadi `Grou` pada nama grup panjang.
    - **Ring Avatar**:
      - Jika `isVoiceActive`: warna ring mengikuti mode (`#10B981` emerald untuk Meeting, `#8B5CF6` ungu untuk Podcast).
    - **Baris bawah (Preview / Subtitle)**:
      - **Jika `isVoiceActive`**:
        - Tampilkan baris status live bergaya WhatsApp:
          - Ikon vektor `<Icon name={isPodcast ? 'headphones' : 'mic'} size={14} color={accentColor} />`
          - Teks mode berwarna aksen (`fontWeight: '600'`, emerald `#10B981` untuk Meeting / ungu `#8B5CF6` di light mode atau `#A78BFA` di dark mode untuk Podcast): `Meeting` / `Podcast`
          - Diikuti ` · ${t('chats.item.voiceJoined', { count: String(Math.max(1, activeVoice.room.current_participants || 0)) })}` dengan warna `colors.textSecondary`.
      - **Jika sesi TIDAK aktif (riwayat terakhir adalah `voice_room_card`)**:
        - Di `getMessagePreview`: SEBELUM cabang umum `senderId === 'server'` yang menempelkan `System: `, cek:
          - `lastMsg?.media_type === 'voice_room_card'` ATAU `(isServerMsg && /^(Meeting|Podcast):/i.test(raw))`
          - Gunakan `formatVoiceCardPreviewText(raw)` ➔ hasil rapi tanpa `System:`: `🎙️ Meeting: Tes miting` atau `🎧 Podcast: to talk`.
- **Verification**:
  - `cd mobile && npx tsc --noEmit && npm run test:unit`
  - `cd backend && go test -v ./...`

---

### Task 5 — Backend & Mobile: Tambah `Unmute All` untuk Host & Banner Antrean Raise Hand di Mode Meeting
- **Target Files (Backend: 4 file, Mobile: 6 file — dibagi 2 sub-step atomik)**:
  - **Task 5A (Backend)**:
    1. `backend/internal/store/voice_store.go`
    2. `backend/internal/voice/moderation.go`
    3. `backend/internal/api/voice_handler.go`
    4. `backend/internal/voice/service_test.go` (atau `backend/internal/voice/unmute_all_test.go`)
  - **Task 5B (Mobile)**:
    1. `mobile/src/api/voice.ts`
    2. `mobile/src/context/VoiceRoomContext.tsx`
    3. `mobile/src/utils/voiceSession.ts`
    4. `mobile/src/screens/VoiceRoomScreen.tsx`
    5. `mobile/src/i18n/locales/en/voice.ts` & `mobile/src/i18n/locales/id/voice.ts`
    6. `mobile/scripts/test/voice-session.test.js`
- **Exact Contracts & Logic**:
  - **Backend**:
    - `VoiceStore.UnmuteAllParticipants(ctx, roomID)`:
      ```sql
      UPDATE voice_room_participants
      SET is_muted_by_host = FALSE, hand_raised = FALSE, hand_raised_at = NULL
      WHERE room_id = ? AND role != 'host' AND is_kicked = FALSE AND is_muted_by_host = TRUE
      ```
    - `Service.UnmuteAll(ctx, tenantID, roomID, actorID)`:
      - Validasi `tenantID` & `requireHostOrCreator`.
      - Panggil `s.voiceStore.UnmuteAllParticipants(ctx, roomID)`.
      - Ambil `parts, _ := s.voiceStore.ListParticipants(ctx, roomID)`.
      - Untuk setiap non-host participant: hitung `canPub := computeCanPublish(room.Mode, p.Role, p.CanSpeak, p.IsMutedByHost)`; jika `canPub` bernilai `true`, panggil `s.updateMediaPermission(ctx, room.LiveKitRoomName, p.UserID, true)` (di Meeting seluruh speaker non-host bisa unmute lagi; di Podcast hanya speaker berizin yang dipulihkan, listener biasa tetap listener).
      - Emit `EventVoiceParticipantsUpdated` dengan `Payload: map[string]any{"participants": parts, "mute_all": false}`.
    - Handler `voice_handler.go`: tambah `case "unmute-all":` (`POST /api/voice-rooms/{id}/unmute-all`, return `{"ok": true}`).
  - **Mobile**:
    - `voiceApi.unmuteAll(roomId, signal)`: `POST /api/voice-rooms/${encodeURIComponent(roomId)}/unmute-all`.
    - `VoiceRoomContext`: expose `unmuteAll: () => Promise<void>`.
    - Pure helper di `mobile/src/utils/voiceSession.ts`:
      ```ts
      export function resolveHostMuteAllAction(opts: {
        mode: VoiceMode;
        participants: Array<{ user_id: string; role: string; can_speak: boolean; is_muted_by_host: boolean }>;
        hostUserId: string;
      }): 'mute_all' | 'unmute_all'
      ```
      - Saring target peserta non-host: di `meeting` = seluruh non-host (`p.user_id !== hostUserId && p.role !== 'host'`); di `podcast` = non-host dengan `p.can_speak === true`.
      - Jika `targets.length > 0 && targets.every((p) => p.is_muted_by_host)` ➔ `'unmute_all'`, else `'mute_all'`.
    - Tambah i18n:
      - `'voice.room.unmuteAll'`: EN `'Unmute All'` / ID `'Buka Semua'`
    - Di `mobile/src/screens/VoiceRoomScreen.tsx`:
      - Tombol dock Host memakai `hostMuteAction = resolveHostMuteAllAction(...)`:
        - Jika `'unmute_all'`: panggil `unmuteAll()`, ikon `mic`, label `t('voice.room.unmuteAll')`, highlight gaya aksen (emerald `#065F46` / border `#10B981`) agar jelas status semua peserta sedang dibisukan dan siap dibuka.
        - Jika `'mute_all'`: panggil `muteAll()`, ikon `mute`, label `t('voice.room.muteAll')`.
      - Di mode Meeting (`!isPodcast`), jika `isHost && raisedCount > 0`, tampilkan `queueBanner` (`✋ X peserta angkat tangan | Kelola`) tepat di atas `FlatList` agar Host juga dapat menyetujui peserta yang raise hand secara individual.
      - Privasi peserta tetap terjaga: setelah `unmuteAll`, tombol Mic peserta muncul kembali (`dockMode` berubah ke `'speaker'`), tetapi mic lokal tetap dalam kondisi muted sampai peserta mengetuk Mic sendiri.
- **Verification**:
  - `cd backend && go test -v ./internal/voice/... ./internal/api/...`
  - `cd mobile && npx tsc --noEmit && npm run test:unit`

---

## Do-Not-Touch List
- Jangan ubah skema/migrasi SQL (`CREATE TABLE` / `ALTER TABLE`).
- Jangan ubah `mobile/src/components/voice/VoiceCardBubble.tsx` atau `mobile/src/components/voice/CreateVoiceRoomModal.tsx`.
- Jangan ubah `docs/plans/active/FOLLOW_*`.
- Jangan jalankan `git commit`, `git push`, atau deploy VPS sebelum persetujuan eksplisit user.
