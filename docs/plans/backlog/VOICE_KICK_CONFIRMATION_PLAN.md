# Implementation Plan — Konfirmasi Keluarkan Peserta Podcast & Meeting (Sementara vs Permanen)

> **Status**: `BACKLOG — SIAP PROMOSI KE docs/plans/active/ SETELAH SESI AUDIO HARDENING SELESAI`
> **Target Executor**: Standard / Medium-tier model (e.g., Gemini Neon Medium) di sesi baru.
> **Branch Kerja**: `dev` (STRICT: dilarang bekerja atau commit di `main`).
> **Catatan Sinkronisasi**: Dokumen ini disimpan di `docs/plans/backlog/` agar tidak bentrok dengan sesi aktif yang sedang mengerjakan perbaikan audio Podcast. Saat akan dieksekusi, salin/aktifkan ke `docs/plans/active/` terlebih dahulu sesuai `implementation-protocol`.

---

## 1. Tujuan & Spesifikasi UX (Sesuai Permintaan User)

Saat Host/Moderator memilih **Keluarkan** pada seorang peserta di Podcast maupun Meeting, sistem **TIDAK lagi langsung mengeksekusi kick tanpa konfirmasi**. Sebagai gantinya, muncul **Bottom Sheet Konfirmasi khusus (`VoiceKickConfirmModal`)** yang rapi, elegan, mendukung Light & Dark mode, dan memberikan 2 pilihan tingkat pengeluaran + batal:

### Teks Wajib (Bahasa Indonesia & Inggris)
| Elemen | Bahasa Indonesia (`id`) | Bahasa Inggris (`en`) | Hierarki Tipografi |
|---|---|---|---|
| **Judul Sheet** | `Keluarkan {{name}}?` | `Remove {{name}}?` | `17px`, `800` Bold, `colors.textPrimary` |
| **Subjudul** | `Pilih cara mengeluarkan peserta dari sesi ini.` | `Choose how to remove this participant from the session.` | `12.5px`, `500`, `colors.textSecondary` |
| **Opsi 1 — Judul Utama** | `Sementara` | `Temporary` | `15px`, `700` Bold, `colors.textPrimary` |
| **Opsi 1 — Sub-teks (di bawah judul, lebih kecil)** | `Bisa join lagi` | `Can join again` | `12px`, `500`, `colors.textSecondary` (`marginTop: 2`) |
| **Opsi 2 — Judul Utama** | `Permanen` | `Permanent` | `15px`, `700` Bold, `#DC2626` (light) / `#F87171` (dark) |
| **Opsi 2 — Sub-teks (di bawah judul, lebih kecil)** | `Tidak bisa join lagi di sesi ini` | `Cannot join again in this session` | `12px`, `500`, `colors.textSecondary` (`marginTop: 2`) |
| **Tombol Tutup** | `Batal` | `Cancel` | `14px`, `700` Bold, `colors.textPrimary` |
| **Alert Korban (Sementara)** | `Anda dikeluarkan sementara dari ruang suara. Anda masih dapat bergabung kembali.` | `You were temporarily removed from the voice room. You can join again.` | `showAlert(...)` |
| **Alert Korban (Permanen)** | `Anda dikeluarkan secara permanen dari sesi ruang suara ini.` | `You were permanently removed from this voice room session.` | `showAlert(...)` |

### Visual Wireframe Bottom Sheet (`VoiceKickConfirmModal`)
```text
┌───────────────────────────────────────────────────┐
│                      ━━━━━                        │  <- handle bar (40x4)
│                                                   │
│  ( Avatar 44 )   Keluarkan Budi?                  │  <- header identitas peserta
│                  Pilih cara mengeluarkan peserta  │
│                  dari sesi ini.                   │
│                                                   │
│  ┌─────────────────────────────────────────────┐  │
│  │  ( exit )   Sementara                       │  │  <- Card 1: Amber tint border
│  │             Bisa join lagi                  │  │     sub-teks lebih kecil di bawahnya
│  └─────────────────────────────────────────────┘  │
│                                                   │
│  ┌─────────────────────────────────────────────┐  │
│  │  ( ban  )   Permanen                        │  │  <- Card 2: Red tint surface & border
│  │             Tidak bisa join lagi di sesi ini│  │     sub-teks lebih kecil di bawahnya
│  └─────────────────────────────────────────────┘  │
│                                                   │
│  ┌─────────────────────────────────────────────┐  │
│  │                    Batal                    │  │  <- Secondary button (kontras WCAG AA)
│  └─────────────────────────────────────────────┘  │
└───────────────────────────────────────────────────┘  <- Flush bottom + safe-area bottom inset
```

---

## 2. Arsitektur & Kompatibilitas

- **0 Perubahan Schema Database**: Menggunakan tabel `voice_room_participants` yang sudah ada (`is_kicked`, `is_connected`, `role`, `can_speak`, `hand_raised`, `hand_raised_at`, `left_at`).
- **100% Backward-Compatible dengan APK Lama**:
  - Endpoint `POST /api/voice-rooms/{roomID}/participants/{userID}/kick` menerima body JSON opsional `{ "allow_rejoin": boolean }`.
  - Karena `decodeVoiceJSON` sudah mengizinkan `io.EOF` (body kosong / `{}`), request dari APK lama otomatis men-decode `allow_rejoin: false` (**Permanen**, sesuai perilaku lama).
- **Perilaku Podcast Berbayar (`is_paid: true`)**:
  - Kick **Sementara** (`allow_rejoin: true`) tidak menghapus tiket di `voice_room_tickets`, sehingga peserta yang sudah membeli tiket tetap dapat masuk kembali tanpa membayar ulang.
- **Perilaku Role Saat Rejoin Setelah Kick Sementara**:
  - Saat di-kick sementara, peserta diturunkan ke `role = 'listener', can_speak = FALSE, is_kicked = FALSE, is_connected = FALSE, hand_raised = FALSE, hand_raised_at = NULL`.
  - Jika mode **Podcast**, saat ia masuk lagi ia mulai sebagai **Pendengar** (tidak langsung naik panggung tanpa izin Host).
  - Jika mode **Meeting**, `JoinRoom` otomatis memulihkan hak bicara standar Meeting saat ia masuk kembali.
- **Perilaku WebSocket Event `voice_room_kicked`**:
  - Payload tetap mengirim `target_user_id` & `participants`, ditambah field baru `allow_rejoin: true | false` agar klien menampilkan pesan alert yang akurat (sementara vs permanen).

---

## 3. Atomic Tasks (Eksekusi Berurutan)

### Task 1: Backend — Dukungan `allow_rejoin` pada Store, Service, Handler & Unit Test
- **Estimated Scope**: M (5 file)
- **Dependencies**: None
- **Files to Modify**:
  1. `backend/internal/store/voice_store.go`
  2. `backend/internal/voice/moderation.go`
  3. `backend/internal/api/voice_handler.go`
  4. `backend/internal/voice/service_test.go`
  5. `backend/internal/api/voice_handler_test.go` (jika ada test kick; jika tidak, tambahkan test handler kick baru di file tersebut)

#### Exact Contracts & Signatures
1. **`backend/internal/store/voice_store.go`** (sekitar line 911):
   - Ubah signature menggunakan variadic opsional (100% kompatibel dengan seluruh caller & test lama!):
     ```go
     func (s *VoiceStore) KickParticipant(ctx context.Context, roomID, userID string, allowRejoin ...bool) error {
         now := s.now()
         temporary := len(allowRejoin) > 0 && allowRejoin[0]
         var err error
         if temporary {
             _, err = s.db.ExecContext(ctx, s.q(`
                 UPDATE voice_room_participants
                 SET is_kicked = FALSE, role = ?, can_speak = FALSE, is_connected = FALSE,
                     hand_raised = FALSE, hand_raised_at = NULL, left_at = ?
                 WHERE room_id = ? AND user_id = ?`),
                 VoiceRoleListener, now, roomID, userID)
         } else {
             _, err = s.db.ExecContext(ctx, s.q(`
                 UPDATE voice_room_participants
                 SET is_kicked = TRUE, can_speak = FALSE, is_connected = FALSE,
                     hand_raised = FALSE, hand_raised_at = NULL, left_at = ?
                 WHERE room_id = ? AND user_id = ?`),
                 now, roomID, userID)
         }
         if err != nil {
             return err
         }
         return s.recomputeConnectedCount(ctx, roomID)
     }
     ```
2. **`backend/internal/voice/moderation.go`** (sekitar line 235):
   - Ubah signature menggunakan variadic opsional:
     ```go
     func (s *Service) KickParticipant(ctx context.Context, tenantID, roomID, actorID, targetUserID string, allowRejoin ...bool) error
     ```
   - Hitung `temporary := len(allowRejoin) > 0 && allowRejoin[0]`.
   - Panggil `s.voiceStore.KickParticipant(ctx, roomID, targetUserID, temporary)`.
   - Tetap panggil `s.provider.RemoveParticipant(ctx, room.LiveKitRoomName, targetUserID)` agar koneksi LiveKit target langsung diputus.
   - Pada `s.emit(ServiceEvent{ Type: EventVoiceKicked, ... })`, sertakan `"allow_rejoin": temporary` di `Payload`:
     ```go
     Payload: map[string]any{
         "participants": parts,
         "allow_rejoin": temporary,
     },
     ```
3. **`backend/internal/api/voice_handler.go`** (sekitar line 237, `case "kick":`):
   ```go
   case "kick":
       var req struct {
           AllowRejoin bool `json:"allow_rejoin"`
       }
       if !decodeVoiceJSON(w, r, &req) {
           return
       }
       if err := h.svc.KickParticipant(r.Context(), claims.TenantID, roomID, claims.UserID, targetUserID, req.AllowRejoin); err != nil {
           mapVoiceError(w, err)
           return
       }
       writeVoiceJSON(w, http.StatusOK, map[string]any{
           "ok":           true,
           "allow_rejoin": req.AllowRejoin,
       })
   ```
4. **Unit Tests (`backend/internal/voice/service_test.go` & `voice_handler_test.go`)**:
   - Tambah `TestVoiceService_KickTemporaryAllowsRejoinAndPermanentBlocks`:
     - Kick dengan `allowRejoin = true` → memutus peserta (`IsConnected == false`, `IsKicked == false`, `CanSpeak == false`, `Role == "listener"`), event `EventVoiceKicked` membawa `allow_rejoin: true`, dan `JoinRoom` berikutnya **BERHASIL** (di podcast masuk kembali sebagai listener).
     - Kick dengan `allowRejoin = false` (dan default tanpa argumen) → `IsKicked == true`, event `EventVoiceKicked` membawa `allow_rejoin: false`, dan `JoinRoom` berikutnya **DITOLAK** dengan `store.ErrVoiceKicked`.
   - Tambah test HTTP handler untuk `POST /api/voice-rooms/{id}/participants/{uid}/kick` dengan body kosong (default `allow_rejoin: false`) dan body `{"allow_rejoin": true}`.

#### Acceptance Criteria & Verification
- [ ] `cd backend && go vet ./...` 0 errors.
- [ ] `cd backend && go test -v -run TestVoice ./internal/voice/... ./internal/api/...` 100% PASS.
- [ ] `cd backend && go test -count=1 ./...` 100% PASS.

---

### Task 2: Mobile — API Client, `VoiceRoomContext` & i18n (ID + EN)
- **Estimated Scope**: M (4 file)
- **Dependencies**: Task 1
- **Files to Modify**:
  1. `mobile/src/api/voice.ts`
  2. `mobile/src/context/VoiceRoomContext.tsx`
  3. `mobile/src/i18n/locales/id/voice.ts`
  4. `mobile/src/i18n/locales/en/voice.ts`

#### Exact Contracts & Signatures
1. **`mobile/src/api/voice.ts`**:
   - Perbarui `kickParticipant` (default `allowRejoin = false` agar backward-compatible):
     ```ts
     async kickParticipant(
       roomId: string,
       userId: string,
       allowRejoin = false,
       signal?: AbortSignal
     ): Promise<void> {
       await apiClient(
         `/api/voice-rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(userId)}/kick`,
         {
           method: 'POST',
           body: JSON.stringify({ allow_rejoin: Boolean(allowRejoin) }),
           signal,
         }
       );
     },
     ```
2. **`mobile/src/context/VoiceRoomContext.tsx`**:
   - Perbarui tipe di `VoiceRoomContextValue`:
     ```ts
     kickParticipant: (userId: string, allowRejoin?: boolean) => Promise<void>;
     ```
   - Perbarui implementasi `kickParticipant`:
     ```ts
     const kickParticipant = useCallback(async (userId: string, allowRejoin = false) => {
       const rm = currentRoomRef.current;
       if (!rm) return;
       await voiceApi.kickParticipant(rm.id, userId, allowRejoin);
     }, []);
     ```
   - Perbarui handler WebSocket `if (type === 'voice_room_kicked')`:
     ```ts
     if (type === 'voice_room_kicked') {
       const targetId = String(payload.target_user_id || '');
       if (
         targetId &&
         targetId === user?.id &&
         currentRoomRef.current &&
         (!room || currentRoomRef.current.id === room.id)
       ) {
         const canRejoin = Boolean(payload.allow_rejoin);
         void disconnectMedia();
         showAlert(
           tStatic(canRejoin ? 'voice.room.kickedTemp' : 'voice.room.kickedPerm')
         );
       }
       return;
     }
     ```
3. **`mobile/src/i18n/locales/id/voice.ts`**:
   - Tambahkan key (JANGAN hapus key lama `'voice.room.kicked'` agar backward-compatible):
     ```ts
     'voice.room.kickedTemp': 'Anda dikeluarkan sementara dari ruang suara. Anda masih dapat bergabung kembali.',
     'voice.room.kickedPerm': 'Anda dikeluarkan secara permanen dari sesi ruang suara ini.',
     'voice.kickConfirm.title': 'Keluarkan {{name}}?',
     'voice.kickConfirm.subtitle': 'Pilih cara mengeluarkan peserta dari sesi ini.',
     'voice.kickConfirm.tempTitle': 'Sementara',
     'voice.kickConfirm.tempDesc': 'Bisa join lagi',
     'voice.kickConfirm.permTitle': 'Permanen',
     'voice.kickConfirm.permDesc': 'Tidak bisa join lagi di sesi ini',
     'voice.kickConfirm.cancel': 'Batal',
     ```
4. **`mobile/src/i18n/locales/en/voice.ts`**:
   - Tambahkan key yang setara:
     ```ts
     'voice.room.kickedTemp': 'You were temporarily removed from the voice room. You can join again.',
     'voice.room.kickedPerm': 'You were permanently removed from this voice room session.',
     'voice.kickConfirm.title': 'Remove {{name}}?',
     'voice.kickConfirm.subtitle': 'Choose how to remove this participant from this session.',
     'voice.kickConfirm.tempTitle': 'Temporary',
     'voice.kickConfirm.tempDesc': 'Can join again',
     'voice.kickConfirm.permTitle': 'Permanent',
     'voice.kickConfirm.permDesc': 'Cannot join again in this session',
     'voice.kickConfirm.cancel': 'Cancel',
     ```

#### Acceptance Criteria & Verification
- [ ] `cd mobile && npx tsc --noEmit` 0 errors.

---

### Task 3: Mobile UI — Komponen `VoiceKickConfirmModal.tsx`, Integrasi `VoiceRoomScreen.tsx` & Unit Test
- **Estimated Scope**: S/M (3 file)
- **Dependencies**: Task 2
- **Files to Create / Modify**:
  1. Create `mobile/src/components/voice/VoiceKickConfirmModal.tsx`
  2. Modify `mobile/src/screens/VoiceRoomScreen.tsx`
  3. Create `mobile/scripts/test/voice-kick-confirm.test.js`

#### Exact UI & Stability Specifications (`VoiceKickConfirmModal.tsx`)
1. **Props Contract**:
   ```ts
   export interface VoiceKickConfirmModalProps {
     visible: boolean;
     participant: VoiceParticipant | null;
     displayName: string;
     onClose: () => void;
     onConfirmKick: (userId: string, allowRejoin: boolean) => Promise<void>;
   }
   ```
2. **Aturan Wajib Mobile Stability & Dual-Platform Design**:
   - **Conditional Render di Parent (`VoiceRoomScreen.tsx`)**: Render `{kickTarget ? <VoiceKickConfirmModal visible participant={kickTarget} ... /> : null}` agar tidak pernah mount `<Modal>` idle saat tertutup (Fabric Dialog hygiene).
   - **Flush-Bottom Edge-to-Edge**:
     - `<Modal visible={visible} transparent statusBarTranslucent animationType="slide" onRequestClose={() => { if (!submittingMode) onClose(); }}>`
     - `KeyboardAvoidingView` sebagai container terluar (`style={styles.kavRoot}`, `flex: 1, justifyContent: 'flex-end'`, `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`).
     - `<Pressable style={[StyleSheet.absoluteFill, styles.backdrop]} onPress={() => { if (!submittingMode) onClose(); }} />`
     - Kartu modal (`styles.card`) menempel rapat di dasar layar dengan `paddingBottom: Math.max(insets.bottom, spacing.lg)`, `borderTopLeftRadius: radius.xl`, `borderTopRightRadius: radius.xl`, `backgroundColor: colors.bgSurface`.
   - **Desain Kartu Pilihan (Bukan tombol polos biasa!)**:
     - **Header Peserta**: `flexDirection: 'row', alignItems: 'center', gap: 12` menampilkan `<Avatar name={displayName} avatarUrl={participant.avatar_url} size={44} shape="circle" />`, di sebelah kanannya kolom teks `title` (`t('voice.kickConfirm.title', { name: displayName })`, `17px bold`) dan `subtitle` (`t('voice.kickConfirm.subtitle')`, `12.5px`, `colors.textSecondary`).
     - **Opsi 1 — Kartu `Sementara`**:
       - Container `TouchableOpacity` berbentuk kartu (`flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 14, paddingHorizontal: 14, borderRadius: radius.lg, borderWidth: 1`), `backgroundColor: colors.bgElevated`, `borderColor: 'rgba(245, 158, 11, 0.35)'`.
       - Icon badge bulat di kiri (`width: 40, height: 40, borderRadius: 20, backgroundColor: 'rgba(245, 158, 11, 0.14)', alignItems: 'center', justifyContent: 'center'`) berisi `<Icon name="exit" size={20} color="#F59E0B" />` *(ikon `exit` sudah ada di `registry.ts:183`)*.
       - Kolom teks vertikal (`flex: 1`):
         - Judul utama: `t('voice.kickConfirm.tempTitle')` (`Sementara`), `fontSize: 15, fontWeight: '700', color: colors.textPrimary`.
         - Sub-teks di bawahnya (lebih kecil): `t('voice.kickConfirm.tempDesc')` (`Bisa join lagi`), `fontSize: 12, fontWeight: '500', color: colors.textSecondary, marginTop: 2`.
       - Jika `submittingMode === 'temporary'`, tampilkan `<ActivityIndicator size="small" color="#F59E0B" />` di sisi kanan.
     - **Opsi 2 — Kartu `Permanen`**:
       - Container `TouchableOpacity` berbentuk kartu (`flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 14, paddingHorizontal: 14, borderRadius: radius.lg, borderWidth: 1`), `backgroundColor: isDark ? 'rgba(239, 68, 68, 0.12)' : 'rgba(239, 68, 68, 0.06)'`, `borderColor: 'rgba(239, 68, 68, 0.38)'`.
       - Icon badge bulat di kiri (`width: 40, height: 40, borderRadius: 20, backgroundColor: 'rgba(239, 68, 68, 0.16)'`) berisi `<Icon name="ban" size={20} color="#EF4444" />` *(ikon `ban` sudah ada di `registry.ts:182`)*.
       - Kolom teks vertikal (`flex: 1`):
         - Judul utama: `t('voice.kickConfirm.permTitle')` (`Permanen`), `fontSize: 15, fontWeight: '700', color: isDark ? '#F87171' : '#DC2626'` (kontras WCAG AA ≥ 4.5:1 di Light maupun Dark!).
         - Sub-teks di bawahnya (lebih kecil): `t('voice.kickConfirm.permDesc')` (`Tidak bisa join lagi di sesi ini`), `fontSize: 12, fontWeight: '500', color: colors.textSecondary, marginTop: 2`.
       - Jika `submittingMode === 'permanent'`, tampilkan `<ActivityIndicator size="small" color="#EF4444" />` di sisi kanan.
     - **Tombol `Batal`**:
       - Full-width secondary button (`marginTop: spacing.xs, paddingVertical: 13, borderRadius: radius.md, borderWidth: 1, backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle, alignItems: 'center'`).
       - Teks `t('voice.kickConfirm.cancel')` (`Batal`) dengan warna `colors.textPrimary` (`fontSize: 14, fontWeight: '700'`). **DILARANG** memakai `textOnAccent` (putih) di tombol terang!
   - **Error Handling & Anti Double-Tap**:
     - State internal `const [submittingMode, setSubmittingMode] = useState<'temporary' | 'permanent' | null>(null);`
     - Disabled pada kedua kartu dan tombol batal ketika `submittingMode !== null`.
     - Bungkus `await onConfirmKick(participant.user_id, allowRejoin)` dalam `try / catch / finally`: bila sukses tutup modal (`onClose()`); bila gagal tampilkan pesan error ramah lewat `showAlert` tanpa membiarkan spinner menggantung.

3. **Integrasi di `mobile/src/screens/VoiceRoomScreen.tsx`**:
   - Tambah state `const [kickTarget, setKickTarget] = useState<VoiceParticipant | null>(null);`.
   - Pada `handleModerateParticipant(p)` (sekitar line 125):
     - Ubah aksi tombol `Keluarkan` dari:
       `onPress: () => void kickParticipant(p.user_id)`
       menjadi:
       `onPress: () => setKickTarget(p)`
   - Render kondisional di bagian bawah `VoiceRoomScreen.tsx`:
     ```tsx
     {kickTarget ? (
       <VoiceKickConfirmModal
         visible
         participant={kickTarget}
         displayName={resolveName(kickTarget.user_id)}
         onClose={() => setKickTarget(null)}
         onConfirmKick={async (uid, allowRejoin) => {
           await kickParticipant(uid, allowRejoin);
         }}
       />
     ) : null}
     ```
   - Jika `kickTarget` tiba-tiba keluar dari `participants` sebelum Host menekan opsi, boleh dibiarkan atau tetap aman (jika user sudah keluar, server merespons 404/no-op dan modal tertutup ramah).

4. **Unit & Regression Test (`mobile/scripts/test/voice-kick-confirm.test.js`)**:
   - Verifikasi sumber `VoiceKickConfirmModal.tsx`:
     - Memuat `statusBarTranslucent`, `KeyboardAvoidingView`, `Math.max(insets.bottom`, ikon `'exit'` & `'ban'`, tidak ada `textOnAccent` pada tombol `Batal`, dan menggunakan 5 key i18n `voice.kickConfirm.*`.
   - Verifikasi `id/voice.ts` & `en/voice.ts`:
     - `voice.kickConfirm.tempTitle === 'Sementara'`
     - `voice.kickConfirm.tempDesc === 'Bisa join lagi'`
     - `voice.kickConfirm.permTitle === 'Permanen'`
     - `voice.kickConfirm.permDesc === 'Tidak bisa join lagi di sesi ini'`
     - `voice.kickConfirm.cancel === 'Batal'`
   - Verifikasi `VoiceRoomScreen.tsx` membuka `setKickTarget(p)` (tidak langsung memanggil `kickParticipant(p.user_id)` dari `showAlert`).

#### Acceptance Criteria & Verification
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` 100% PASS.
- [ ] `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh` hasil `FAIL=0` dan `VoiceKickConfirmModal.tsx` tidak memicu warning `<Modal> without statusBarTranslucent`.

---

### Task 4: Final Verification Gate & Reporting
- Jalankan seluruh suite otomatis:
  1. `cd backend && go vet ./... && go test -count=1 ./...`
  2. `cd mobile && npx tsc --noEmit && npm run test:unit`
  3. `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
- **WAJIB sertakan peringatan deployment VPS** karena ada perubahan pada `backend/internal/store/voice_store.go`, `backend/internal/voice/moderation.go`, dan `backend/internal/api/voice_handler.go`:
  ```bash
  ssh deploy@<VPS_IP> ./deploy-chat.sh
  ```
- **DILARANG** `git commit`, `git push`, atau menjalankan SSH deploy sebelum user secara eksplisit menyatakan `"selesai"` / memberi izin tertulis.

---

## 4. Do-Not-Touch List & Gotchas
- **DO NOT** mengubah skema database SQL atau menambah migration baru.
- **DO NOT** mengubah `voiceAudioSession.ts`, `voiceAudioProfile.ts`, `VoicePlaybackService.kt`, atau logika audio WebRTC/LiveKit (itu milik paket audio hardening sebelumnya).
- **DO NOT** menggunakan `Alert.alert` / `showAlert` biasa untuk dialog 2 pilihan kick — WAJIB pakai komponen bottom sheet `VoiceKickConfirmModal.tsx` agar sub-teks lebih kecil berada tepat di bawah judul utama (`Sementara` / `Permanen`) dengan visual yang rapi.
- **GOTCHA**: Ikon `chevronRight` TIDAK ada di `mobile/src/components/icons/registry.ts`; gunakan ikon `'exit'` (line 183) dan `'ban'` (line 182) yang sudah tersedia.
- **GOTCHA**: Pastikan `VoiceKickConfirmModal` di-render kondisional `{kickTarget ? <VoiceKickConfirmModal ... /> : null}` dan menyertakan `statusBarTranslucent` agar lolos audit Fabric `stability-scan.sh`.

---

## 5. Resume Prompt (Siap Pakai Setelah Sesi Audio Hardening Selesai)
> Promosikan rencana `docs/plans/backlog/VOICE_KICK_CONFIRMATION_PLAN.md` ke `docs/plans/active/` (buat 6 berkas tracking standar), lalu kerjakan Task 1 sampai Task 4 secara berurutan di branch `dev`. Jalankan seluruh verification gate (`go vet`, `go test -count=1 ./...`, `mobile tsc --noEmit`, `mobile npm run test:unit`, dan `stability-scan.sh`), lalu laporkan hasilnya kepada saya (JANGAN commit, push, atau deploy sebelum saya konfirmasi "selesai").
