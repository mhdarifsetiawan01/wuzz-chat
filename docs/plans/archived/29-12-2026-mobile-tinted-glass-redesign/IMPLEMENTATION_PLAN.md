# Implementation Plan — Redesain Mobile UI/UX *Tinted Glass & Soft Depth* (Tahap 1–4)

## 1. Tujuan & Gambaran Arsitektur

Menerapkan standar desain resmi WuzzChat (**Tinted Glass & Soft Depth**, [`mobile/DESIGN.md` Bagian 10](../../../mobile/DESIGN.md)) secara bertahap pada 4 layar inti Mobile (`ChatScreen` Grup & DM, `UserProfileScreen`, dan `GroupInfoScreen`) dengan:
- **100% dukungan Light & Dark Mode** melalui `useTheme()` dan `ColorTokens`.
- **0 dependensi native baru** (menggunakan `react-native-svg` `15.15.4` + `Animated`/`PanResponder` bawaan).
- **0 perubahan backend / web** dan **0 fitur hilang** (terjaga oleh *Feature-Preservation Inventory* per layar).

### Grafik Ketergantungan
```text
Task 1 (Theme Tokens Light+Dark & Contrast Tests)
  └── Task 2 (Reusable UI Primitives: AzureMesh, BentoHighlightCard, ChatCanvasBackdrop, GroupedList, DateSeparator)
        ├── Task 3A (MessageBubble.tsx)
        ├── Task 3B (ChatInputBar.tsx)
        ├── Task 3C (VoiceBanner, VoiceCardBubble, GroupHeaderFanMenu)
        │     └── [CHECKPOINT 1]
        │           └── Task 4 (ChatScreen.tsx)
        │                 └── [CHECKPOINT 2]
        ├── Task 5A (FollowProfileActions.tsx + AppNavigator.tsx)
        │     └── Task 5B (UserProfileScreen.tsx)
        └── Task 6 (GroupInfoScreen.tsx)
              └── [CHECKPOINT 3 + Task 7 Self-Review & Full Regression Audit]
```

---

## 2. Rincian Task Atomik, Kontrak Exact & Kriteria Penerimaan

---

### Task 1: Fondasi Token Kaca & Bento (`Light + Dark`) + Tes Kontras Otomatis
**Ukuran:** M (4 file) | **Ketergantungan:** Tidak ada

**File Target:**
1. `mobile/src/theme/colors.ts`
2. `mobile/src/theme/darkColors.ts`
3. `mobile/src/theme/bubblePalette.ts` *(verifikasi kompatibilitas; tambahkan optional sheen gradient hex jika diperlukan tanpa mengubah properti `BubbleSide` yang sudah ada)*
4. `mobile/scripts/test/theme-palettes.test.js`

**Kontrak Token Baru (WAJIB identik key-nya di `lightColors` dan `darkColors`, seluruh nilai sudah terverifikasi kontras WCAG AA `>= 4.5:1` di Light & Dark):**
| Key di `ColorTokens` | Nilai `lightColors` | Nilai `darkColors` | Kegunaan |
|---|---|---|---|
| `glassSurface` | `'rgba(255, 255, 255, 0.90)'` | `'rgba(17, 26, 43, 0.84)'` | Kartu kaca, gelembung masuk frosted, pill sekunder |
| `glassSurfaceStrong` | `'rgba(255, 255, 255, 0.95)'` | `'rgba(22, 32, 51, 0.92)'` | Floating header, floating composer, active tab pill |
| `glassBorder` | `'rgba(255, 255, 255, 0.72)'` | `'rgba(255, 255, 255, 0.09)'` | Specular border tipis pada permukaan kaca |
| `glassPillBg` | `'rgba(255, 255, 255, 0.88)'` | `'rgba(24, 36, 58, 0.88)'` | Date pill, E2EE pill, reaction pill, stats pill |
| `glassOverlayBtnBg` | `'rgba(255, 255, 255, 0.24)'` | `'rgba(15, 23, 42, 0.42)'` | Tombol bulat mengambang (`←`, `QR`, `Edit`) di atas Azure Mesh Hero |
| `glassOverlayBtnBorder` | `'rgba(255, 255, 255, 0.42)'` | `'rgba(255, 255, 255, 0.18)'` | Border specular tombol atas di atas Azure Mesh Hero |
| `heroMeshStart` | `'#38bdf8'` | `'#0c4a6e'` | Stop 0% gradasi Azure Mesh Hero |
| `heroMeshMid` | `'#30AFFF'` | `'#0a6cb8'` | Stop 50% gradasi Azure Mesh Hero |
| `heroMeshEnd` | `'#1677ff'` | `'#172554'` | Stop 100% gradasi Azure Mesh Hero |
| `bentoAmberBg` | `'rgba(255, 251, 235, 0.96)'` | `'rgba(245, 158, 11, 0.16)'` | Latar Bento Saldo Star / Grup Berbayar (terverifikasi `>= 4.58:1` dgn `textSecondary` & `>= 4.84:1` dgn `colorWarningText`) |
| `bentoAmberBorder` | `'rgba(245, 158, 11, 0.30)'` | `'rgba(251, 191, 36, 0.28)'` | Border halus Bento Amber |
| `bentoVioletBg` | `'rgba(251, 249, 255, 0.96)'` | `'rgba(167, 139, 250, 0.16)'` | Latar Bento Paket PRO / Permohonan (terverifikasi `>= 4.52:1` dgn `textSecondary` & `>= 6.5:1` dgn `colorPurple`) |
| `bentoVioletBorder` | `'rgba(124, 58, 237, 0.24)'` | `'rgba(192, 132, 252, 0.28)'` | Border halus Bento Violet |
| `bentoAzureBg` | `'rgba(244, 250, 255, 0.96)'` | `'rgba(48, 175, 255, 0.16)'` | Latar Bento / Voice Card Azure (terverifikasi `>= 4.52:1` dgn `textSecondary` & `>= 6.37:1` dgn `colorInfoText`) |
| `bentoAzureBorder` | `'rgba(48, 175, 255, 0.28)'` | `'rgba(56, 189, 248, 0.28)'` | Border halus Bento Azure |

**Boilerplate Test untuk `mobile/scripts/test/theme-palettes.test.js` (tambahkan sebelum `console.log('theme-palettes: OK')`):**
```js
// Audit permukaan Tinted Glass & Bento pada Light & Dark (di-composite di atas bgBase masing-masing)
const glassSurfaces = ['glassSurface', 'glassSurfaceStrong', 'glassPillBg', 'bentoAmberBg', 'bentoVioletBg', 'bentoAzureBg'];
for (const [label, pal] of [['terang', light], ['gelap', dark]]) {
  const base = rgb(pal.bgBase, [0, 0, 0]);
  for (const bgKey of glassSurfaces) {
    const bg = rgb(pal[bgKey], base);
    const rPrimary = ratioRgb(rgb(pal.textPrimary, bg), bg);
    const rSecondary = ratioRgb(rgb(pal.textSecondary, bg), bg);
    assert.ok(rPrimary >= 7, `${label}: textPrimary di ${bgKey} ${rPrimary.toFixed(2)}:1 < 7:1`);
    assert.ok(rSecondary >= 4.5, `${label}: textSecondary di ${bgKey} ${rSecondary.toFixed(2)}:1 < 4.5:1`);
  }
  const amberBg = rgb(pal.bentoAmberBg, base);
  const violetBg = rgb(pal.bentoVioletBg, base);
  const azureBg = rgb(pal.bentoAzureBg, base);
  assert.ok(ratioRgb(rgb(pal.colorWarningText, amberBg), amberBg) >= 4.5, `${label}: colorWarningText di bentoAmberBg < 4.5:1`);
  assert.ok(ratioRgb(rgb(pal.colorPurple, violetBg), violetBg) >= 4.5, `${label}: colorPurple di bentoVioletBg < 4.5:1`);
  assert.ok(ratioRgb(rgb(pal.colorInfoText, azureBg), azureBg) >= 4.5, `${label}: colorInfoText di bentoAzureBg < 4.5:1`);
}
```

**Invarian Ketat & Do-Not-Touch:**
- Dilarang mengubah nilai `lightColors.accentFill` (harus tetap `=== lightColors.accentPrimary`), `dangerFill`, `successFill`, `warningFill`.
- Dilarang mengubah `bubblePalette.self.background` (`#0a6cb8`) ke hex non-WCAG; semua tes di `bubble-palette-contrast.test.js` wajib tetap PASS tanpa melonggarkan ambang `4.5:1`.
- **Daftar `IconName` valid di `mobile/src/components/icons/registry.ts` (JANGAN MENGARANG NAMA IKON!):**
  - Valid: `'star'`, `'sparkle'`, `'crown'`, `'bulb'`, `'userPlus'`, `'shield'`, `'lock'`, `'checkCircle'`, `'settings'`, `'users'`, `'forum'`, `'share'`, `'copy'`, `'edit'`, `'qr'`, `'back'`, `'more'`, `'call'`, `'chat'`, `'search'`, `'image'`, `'broadcast'`, `'headphones'`, `'mic'`, `'send'`, `'check'`, `'forward'`, `'close'`, `'globe'`, `'link'`, `'pin'`.
  - **TIDAK ADA di `registry.ts`:** `'location'`, `'mapPin'`, `'map'` — untuk chip Lokasi di Profil gunakan `'globe'` (atau `'pin'`), dan untuk chip Website/Tautan gunakan `'link'`!

**Kriteria Penerimaan & Verifikasi:**
- [ ] Semua 15 token baru tersedia di `lightColors` dan `darkColors` dengan tipe `ColorTokens`.
- [ ] `cd mobile && node scripts/test/theme-palettes.test.js && node scripts/test/bubble-palette-contrast.test.js && npx tsc --noEmit` PASS 100%.

---

### Task 2: Primitif UI Modular *Tinted Glass & Soft Depth* (0 Dep Native Baru)
**Ukuran:** M (5 file) | **Ketergantungan:** Task 1

**File Target:**
1. `mobile/src/components/ui/ProfileHeroBackdrop.tsx` *(update backward-compatible)*
2. `mobile/src/components/ui/BentoHighlightCard.tsx` *(NEW)*
3. `mobile/src/components/ui/ChatCanvasBackdrop.tsx` *(NEW)*
4. `mobile/src/components/ui/GroupedList.tsx` *(polish lembut — 100% backward-compatible)*
5. `mobile/src/components/DateSeparator.tsx` *(polish floating glass pill)*

**Kontrak Exact & Signatures:**
1. **`ProfileHeroBackdrop.tsx`:**
   ```ts
   export interface ProfileHeroBackdropProps {
     height?: number;
     tintColor?: string;
     /** 'subtle' (default, kompatibel layar lama) | 'azureMesh' (hero mesh WuzzChat V2). */
     variant?: 'subtle' | 'azureMesh';
     style?: StyleProp<ViewStyle>;
   }
   ```
   - Saat `variant === 'azureMesh'`, render mesh gradient `react-native-svg` (`LinearGradient` + `RadialGradient` dengan `useId()`) dari `colors.heroMeshStart → heroMeshMid → heroMeshEnd` dengan batas bawah yang memudar lembut ke `colors.bgBase` (`stopOpacity` smooth atau transisi bawah bersih). Bekerja otomatis di Light & Dark.
2. **`BentoHighlightCard.tsx`:**
   ```ts
   export type BentoTone = 'amber' | 'violet' | 'azure';
   export interface BentoHighlightCardProps {
     tone: BentoTone;
     icon: IconName;
     label: string;
     value: string;
     subtext?: string;
     badge?: number | string;
     onPress?: () => void;
     disabled?: boolean;
     accessibilityLabel?: string;
     style?: StyleProp<ViewStyle>;
   }
   ```
   - Memakai `bentoAmberBg/Border`, `bentoVioletBg/Border`, atau `bentoAzureBg/Border` + soft shadow (`elevation: 2` Android, soft shadow iOS), teks `colors.textPrimary` / `colors.textSecondary` (kontras >= 4.5:1 di Light & Dark).
3. **`ChatCanvasBackdrop.tsx`:**
   - Komponen `React.memo` dengan `pointerEvents="none"` (`StyleSheet.absoluteFill`), merender:
     - Pendar atmosfer biru lembut di bagian atas (`RadialGradient` `colors.accentPrimary` opacity `0.10` Light / `0.14` Dark).
     - Pola geometris/ikon chat SVG berulang (`<Pattern>`) ultra-tipis (`opacity: 0.045` Light / `0.055` Dark) sehingga ruang chat terasa hangat tanpa mengganggu keterbacaan teks.
4. **`GroupedList.tsx`:**
   - `GroupedSection`: permukaan `glassSurfaceStrong` + `borderColor: colors.glassBorder` + soft depth shadow (`borderRadius: 20` untuk kesan organik), tanpa mengubah satu pun prop `GroupedSectionProps`, `GroupedRowProps`, atau `QuickActionTileProps`.
   - `QuickActionTile`: permukaan `glassSurfaceStrong` + soft shadow + rounded `18`, tetap mendukung `variant: 'default' | 'primary' | 'danger'`, `compact`, `badge`, `indicator`, `isLoading`.
5. **`DateSeparator.tsx`:**
   - Floating frosted-glass pill (`backgroundColor: colors.glassPillBg`, `borderColor: colors.glassBorder`, `borderWidth: 1`, `borderRadius: 999`, soft shadow ringan).

**Kriteria Penerimaan & Verifikasi:**
- [ ] Seluruh pemanggil lama `ProfileHeroBackdrop`, `GroupedSection`, `GroupedRow`, `QuickActionBar`, `QuickActionTile`, `DateSeparator` kompilasi bersih tanpa perubahan prop wajib.
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### Task 3A: Polish `MessageBubble.tsx` (Dedicated Large-File Task)
**Ukuran:** L — 1 file besar (1.596 baris) | **Ketergantungan:** Task 1, Task 2

**File Target:**
- `mobile/src/components/MessageBubble.tsx`

**Perubahan Visual (Tinted Glass & Soft Depth — Light & Dark):**
- **Pengelompokan Gelembung Organik:** Rapatkan jarak antar-pesan dalam satu cluster (`marginBottom: isLastInCluster ? 8 : 2`), haluskan sudut gelembung dinamis (`getGroupBubbleRadii` tetap dipakai dan sudut luar terasa organik `18–20dp`), avatar grup (`30dp`) tampil di `isFirstInCluster` (tetap pertahankan `role-colored ring` + tap `onPressSender`).
- **Kedalaman Gelembung:**
  - Gelembung lawan (`!isSelf`): latar `bp.other.background` + `borderColor: colors.glassBorder` + soft ambient shadow ringan (`shadowOpacity: isDark ? 0.22 : 0.06`, `elevation: 1`) sehingga tidak kotak kaku.
  - Gelembung sendiri (`isSelf`): tetap berbasis `bp.self.background` (`#0a6cb8`, WCAG AA `>= 4.5:1`) + soft azure shadow + aksen kilau tepi atas halus (tanpa merusak keterbacaan teks putih).
- **Badge & Kutipan:** Haluskan pil role grup (`Pemilik`/`Admin`), `reply_to` quote box (`borderRadius: 12`), `Reactions Row` sebagai frosted glass pills (`colors.glassPillBg`, `colors.glassBorder`, soft shadow) sedikit menempel di tepi bawah gelembung, serta footer timestamp/centang yang rapi.

**Feature-Preservation Checklist `MessageBubble.tsx` (WAJIB UTUH 100%):**
- [ ] Semua 14 varian pesan: System, `voice_room_card` (`VoiceCardBubble`), Deleted (admin vs user), Forwarded, Reply Quote (tap + long-press), Expired Media, Image (`CachedChatImage` + `onMediaLoaded` ACK + `MediaViewerModal`), Video (`VideoMessageCard` + persistent cache download + abort + `VideoPlayerModal`), Audio (`AudioPlayerBubble` + ACK), Document (`Sharing.shareAsync`), 3 status E2EE (`isUndecryptable` alert, `decrypt_failed` retry, syncing), `SharedPostCard`, Text/Caption (`tokenizeLinks`, `splitMentions`, highlight self-mention), `LinkPreviewCard` (**tetap diblokir** di konteks E2EE / `dm_`).
- [ ] Gestur & Animasi: Swipe-to-Reply (`PanResponder` `dx >= 50`, mati di pesan dihapus), Long-Press (`280ms`, diteruskan dari quote/media/card), `animateEnter` + `reduceMotion`, `isHighlighted`, `MessageStatusIcon` (`failed`/`sending`/`sent`/`delivered`/`read`), Failed Retry Pill.

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && node scripts/test/group-bubble.test.js && node scripts/test/chat-bubble-animation.test.js && node scripts/test/bubble-palette-contrast.test.js && node scripts/test/deleted-bubble-contrast.test.js` PASS.

---

### Task 3B: Polish `ChatInputBar.tsx` + Perbaikan Flush-Bottom Attachment Sheet (Dedicated Large-File Task)
**Ukuran:** L — 1 file besar (1.185 baris) | **Ketergantungan:** Task 1

**File Target:**
- `mobile/src/components/ChatInputBar.tsx`

**Perubahan Visual & Perbaikan Kepatuhan:**
- **Floating Glass Composer:** Ubah bar input bawah dari kotak full-width ber-border datar menjadi **pill kaca mengambang** (`marginHorizontal: 10`, `borderRadius: 26`, `backgroundColor: colors.glassSurfaceStrong`, `borderColor: colors.glassBorder`, soft shadow) dengan latar wrapper transparan lembut agar kanvas chat bernapas.
- **Tombol Kirim / Mic:** Bulat `40dp` dengan warna `colors.accentFill` + soft azure shadow saat aktif, transisi mulus ke ikon `check` saat mode Edit atau `ActivityIndicator` saat `isUploading`.
- **Docking Top Trays:** Banner Edit, `@Mention` dropdown, Reply Preview, Video Preparing, dan Staged Media memakai kartu kaca membulat (`borderRadius: 18`) tepat di atas pill composer.
- **Fix Kepatuhan Modal Attachment (L759–812):** Pastikan `<Modal>` Attachment Options memakai `statusBarTranslucent={true}`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`, dan `paddingBottom: Math.max(insets.bottom, spacing.lg)` agar *flush-bottom* di Android 11–16+.

**Feature-Preservation Checklist `ChatInputBar.tsx` (WAJIB UTUH 100%):**
- [ ] Formula safe-area bawah `(showEmojiPicker || isKeyboardVisible) ? 8 : Math.max(insets.bottom, 16)`.
- [ ] Semua 5 tray atas: Edit mode (auto-populate & focus), `@Mention` autocomplete (`maxHeight: 220`, `trackedMentionsRef`, lazy `onRequestMentionMembers`), Reply preview (auto-focus + `storedQuotePreviewText`), Video preparing progress `%`, Staged media thumbnail + size/duration + upload progress/cancel.
- [ ] Voice recording mode (`expo-audio`, permission request, stop playback via `audioManager`, pulsing red dot, `MM:SS` timer, ignore `< 1s`).
- [ ] Emoji toggle (`EmojiPicker height={280}`), Attach modal (`Camera`, `Video`, `Gallery`), multiline input (`maxLength={4000}`), throttle `onTyping` 2.000ms.

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### Task 3C: Polish Komponen Voice Chrome (`VoiceBanner`, `VoiceCardBubble`, `GroupHeaderFanMenu`)
**Ukuran:** S (3 file kecil) | **Ketergantungan:** Task 1

**File Target:**
1. `mobile/src/components/voice/VoiceBanner.tsx` (121 baris)
2. `mobile/src/components/voice/VoiceCardBubble.tsx` (164 baris)
3. `mobile/src/components/voice/GroupHeaderFanMenu.tsx` (256 baris)

**Perubahan Visual:**
- `VoiceBanner.tsx`: Floating frosted-glass pill strip (`marginHorizontal: 10`, `marginTop: 6`, `borderRadius: 16`, `colors.glassSurfaceStrong`, `colors.glassBorder`, soft shadow) dengan dot hijau live, ikon mode, judul + peserta/Pro Open, dan tombol pil CTA (`Join` / `Return` / `Ticket {price} ★`).
- `VoiceCardBubble.tsx`: Kartu kaca bernuansa azure-violet lembut (`colors.bentoVioletBg`/`bentoAzureBg`, `borderRadius: 18`, soft shadow) untuk state `active`, dan kartu kaca redup rapi untuk state `ended` — seluruh label durasi, peak, host, harga/Free, dan CTA tetap utuh.
- `GroupHeaderFanMenu.tsx`: Tombol pemicu bulat bergaya soft-azure tint pill (`colors.tintAccent10`, ikon `broadcast` berwarna `colors.accentPrimary`) yang serasi dengan floating header; animasi kipas radial (`measureInWindow`, `statusBarTranslucent`, `reduceMotion`, Live/Meeting/Podcast) tetap 100% utuh.

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### CHECKPOINT 1 (Setelah Tasks 1–3C)
- [ ] `cd mobile && npx tsc --noEmit` — 0 error.
- [ ] `cd mobile && npm run test:unit` — 100% PASS (termasuk semua tes kontras Light & Dark).
- [ ] Verifikasi 0 perubahan pada `backend/`, `frontend/`, dan `mobile/package.json`.

---

### Task 4: Redesain `ChatScreen.tsx` (Dedicated Large-File Task)
**Ukuran:** L — 1 file besar (3.820 baris) | **Ketergantungan:** Checkpoint 1

**File Target:**
- `mobile/src/screens/ChatScreen.tsx`

**Perubahan Visual (Chat Grup & Chat DM — Light & Dark):**
- **Latar Kanvas:** Pasang `<ChatCanvasBackdrop />` di belakang area pesan agar kanvas lembut & berpola halus (tidak polos kaku).
- **Floating Frosted-Glass Header (WAJIB TETAP DI LUAR `KeyboardAvoidingView`!):**
  - Mode Standar & Mode Pencarian (`isSearching`): ubah header solid-border menjadi kartu kaca mengambang (`marginHorizontal: 10`, `marginTop: 6`, `borderRadius: 22`, `backgroundColor: colors.glassSurfaceStrong`, `borderColor: colors.glassBorder`, soft ambient shadow), tetap mengakomodir `headerTall` untuk `isSubGroup`.
  - Tombol aksi kanan (`call`, `search`, `image`, `forum`, `GroupHeaderFanMenu`, `info`, `more`) menggunakan sentuhan lingkaran kaca/tint lembut yang konsisten.
- **Sticky Banners & Scroll-to-Bottom FAB:**
  - Selaraskan `PinnedMessagesBanner` wrapper, `Private/Call Restricted`, `Group Pending Deletion`, `Expired Forum`, `Moderation Banner` (Mute/Admin-Only/Slow-Mode), `Source Context Bar`, dan `DM Restricted` agar berbentuk pill/kartu kaca membulat (`marginHorizontal: 10`, `borderRadius: 14`) tanpa garis batas kaku.
  - Scroll-to-Bottom FAB memakai permukaan `glassSurfaceStrong` + `glassBorder` + soft shadow + badge `accentFill` (`99+` cap).

**Feature-Preservation Checklist `ChatScreen.tsx` (WAJIB UTUH 100%):**
- [ ] **Header WAJIB di luar `KeyboardAvoidingView`** (Android 11–16+ guard).
- [ ] 3 Early-Return Views: Source-Message Error View, `AuthorizationShield` (403), Pre-Flight Group Spinner.
- [ ] Search Mode Header (`searchInputRef`, clear, counter `x/y`, `▲`/`▼`, `BackHandler` Android, 500ms debounced jump + highlight).
- [ ] Standard Header: Back (termasuk `isSubGroup` → parent), Center tap (`onNavigateToParent` / `onOpenGroupInfo` / `onOpenUserProfile`), `<Avatar>` + `<VerifiedBadge>` + `<ChatHeaderStatus>` (live typing + E2EE indicator + breadcrumb sub-group), seluruh 7 kemungkinan tombol kanan sesuai gate (`followEnabled`, `isDirect`, `isParentGroup`, `canStartGroupLive`, `canStartGroupVoice`, `onOpenGroupInfo`).
- [ ] Semua 9 sticky banners & urutan prioritas mutual-exclusion moderasi.
- [ ] Inverted `FlatList`, `getStableMessageKey`, reverse infinite scroll (`handleLoadOlder`), `maintainVisibleContentPosition`, `onScrollToIndexFailed`, `DateSeparator`, `SystemMessageRow`, `getClusterPosition`, `animTrackerRef` + `reduceMotion`.
- [ ] Fail-closed E2EE send/edit/reply quote, 15s ACK timeout, `ChatInputBar` disabled & media-blocking gates.
- [ ] Semua **13 Modal** (`DMContactActions`, `MessageActionSheet`, `ReportModal`, `ForwardMessageModal`, `SubGroupListModal`, `GroupPreviewModal`, `ChatMediaGalleryModal`, `PrivateAccountNoticeModal`, `CreateLiveModal`, `LiveTicketSheet`, `CreateVoiceRoomModal`, `ProPlanModal`, `VoiceTicketSheet`).

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### CHECKPOINT 2 (Setelah Task 4)
- [ ] Seluruh alur Chat Grup & DM (Header, Banner, Timeline, Bubble, Composer, Voice Chrome) sudah terintegrasi penuh dalam gaya *Tinted Glass & Soft Depth* Light & Dark.
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### Task 5A: Polish `FollowProfileActions.tsx` + Wiring `AppNavigator.tsx`
**Ukuran:** S (2 file kecil) | **Ketergantungan:** Task 1, Task 2

**File Target:**
1. `mobile/src/navigation/AppNavigator.tsx` (L238–252)
2. `mobile/src/components/follow/FollowProfileActions.tsx` (179 baris)

**Kontrak Exact:**
1. Di `AppNavigator.tsx`, tambahkan 2 optional callback ke `<UserProfileScreen>`:
   ```tsx
   onOpenVerification={() => navigation.navigate('Verification')}
   onOpenStarsWallet={() => navigation.navigate('Stars')}
   ```
   *(Menyelesaikan bug laten `navigation.navigate('Verification')` di `UserProfileScreen.tsx` L847 sekaligus membuka pintu navigasi Bento Saldo Star!)*
2. Di `FollowProfileActions.tsx`:
   - Tampilkan counter `Pengikut` & `Mengikuti` dalam **frosted-glass stats pill** (`colors.glassPillBg`, `colors.glassBorder`, soft shadow) dengan divider vertikal halus — tetap tappable ke `onOpenList('followers' | 'following')`, dan tampilkan indikator `· Teman` (`is_mutual && !blocked`) untuk pengunjung.
   - Tombol aksi berbentuk **pill seimbang** (aksi primer pakai `colors.accentFill` + teks putih; aksi sekunder pakai `colors.glassSurfaceStrong` + `colors.textPrimary` + ikon `colors.accentPrimary`), tetap menjaga:
     - `isSelf`: `Privasi` + `Permintaan` (dengan dot indikator bila ada request masuk).
     - Visitor: `Follow`/`Following`/`Requested`/`Review` + `Chat` (fresh `followsApi.status` check) + `Telepon` (`can_call`), teks restriksi, `<FollowFeedback>`, dan `<BottomSheetModal>` (Accept/Decline request & menu Copy Username, Incoming Request, Block/Unblock, Report).

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### Task 5B: Redesain `UserProfileScreen.tsx` (Dedicated Large-File Task)
**Ukuran:** L — 1 file besar (1.753 baris) | **Ketergantungan:** Task 2, Task 5A

**File Target:**
- `mobile/src/screens/UserProfileScreen.tsx`

**Kontrak Props Tambahan (Opsional & Backward-Compatible):**
```ts
export interface UserProfileScreenProps {
  // ...props eksisting tetap utuh...
  onOpenVerification?: () => void;
  onOpenStarsWallet?: () => void;
}
```

**Perubahan Visual (Sesuai Mockup `profile-self-opt.jpg` & `profile-visitor-opt.jpg` — Light & Dark):**
- **Immersive Azure Mesh Hero:** Ganti `<ProfileHeroBackdrop height={300} />` menjadi `<ProfileHeroBackdrop variant="azureMesh" height={225} />`.
- **Floating Circular Frosted Top Controls:** Tombol `←`, `QR`, `Edit` / `⋮` di top bar menjadi lingkaran/pill kaca transparan (`colors.glassOverlayBtnBg`, `colors.glassOverlayBtnBorder`, ikon/teks kontras putih di atas hero mesh).
- **Elevated Overlapping Avatar & Identity:** Avatar bulat (`92dp`) bertumpuk rapi di tepi bawah hero dengan ring `colors.bgBase`/`colors.bgSurface` + soft `#30AFFF` aura shadow + dot `online`. Nama + `<VerifiedBadge>` + `@username` (tap copy) + role/private badge tersusun rapat & mudah dipindai.
- **2-Column Bento Highlights (`isSelf` saja — Fail-Soft, Kontrak API Exact):**
  - Import exact yang sudah ada di codebase:
    - `import { starsApi } from '../api/stars';` → `starsApi.getWallet(signal)` mengembalikan `StarWallet { balance: number; debt: number; ... }` (HTTP 404 jika `STARS_ENABLED=false`).
    - `import { proApi, ProOffer } from '../api/pro';` → `proApi.getOffer(signal)` mengembalikan `ProOffer { enabled: boolean; current_plan: 'free' | 'pro'; valid_until: string | null; star_balance: number; ... }`.
    - `import { ProPlanModal } from '../components/pro/ProPlanModal';` → `<ProPlanModal visible={showProModal} onClose={() => setShowProModal(false)} onUpgraded={refreshSelfHighlights} />`.
  - Di `useEffect` khusus `isSelf`: gunakan `AbortController` + `Promise.allSettled([starsApi.getWallet(ctrl.signal), proApi.getOffer(ctrl.signal)])` (non-blocking, tangani error/404 diam-diam dengan nilai `null` agar tidak pernah memunculkan pesan error layar!).
    - **Kiri (`tone="amber"`, `icon="star"`):** Tampil hanya jika `starBalance !== null && Boolean(onOpenStarsWallet)` → value `${starBalance} Star`, subtext `"Top up & Riwayat →"` → tap panggil `onOpenStarsWallet()`.
    - **Kanan (`tone="violet"`, `icon="sparkle"`):** Tampil hanya jika `proOffer?.enabled === true` → jika `proOffer.current_plan === 'pro'`, hitung sisa hari dari `proOffer.valid_until` (misal `Aktif • ${daysLeft} hr` atau `Aktif`), else `"Upgrade PRO"`, subtext `"Voice 24 Jam →"` → tap buka `<ProPlanModal />`.
  - Jika hanya 1 kartu tampil, kartu mengisi 1 baris penuh rapi (`flex: 1`); jika keduanya `null`/nonaktif, strip bento tidak dirender (0 tombol mati!).
- **Bio + Compact Horizontal Info Chips:**
  - Di dalam kartu kaca **Info Profil**, tampilkan `bio` (tetap support toggle expand di follow mode) diikuti baris **chip horizontal ringkas** untuk `location` (`icon="globe"`) dan `website` (`icon="link"`, tap `safeOpenUrl`) sehingga hemat ruang vertikal. *(JANGAN pakai `icon="location"` atau `icon="mapPin"` — tidak ada di `registry.ts`!)*
- **Kartu Verifikasi, Sosial, E2EE & Aksi Legacy:**
  - Perbaiki L847: ganti `navigation.navigate('Verification')` menjadi `onOpenVerification?.()`.
  - Pertahankan chip sosial (`instagram`, `youtube`, `linkedin`, `tiktok`), baris **Enkripsi E2EE** (`SafetyNumberModal`), dan aksi Blokir/Laporkan mode legacy.

**Feature-Preservation Checklist `UserProfileScreen.tsx` (WAJIB UTUH 100%):**
- [ ] Semua 4 cabang mode: Follow Self, Follow Visitor, Legacy Self, Legacy Visitor (Full & Private Banner + Accept/Decline/Add Friend).
- [ ] `useFocusEffect` auto-refresh (focus, `onContactsChanged`, WS `contact_policy_changed`, `AppState`, WS reconnect) + `RefreshControl`.
- [ ] Loading & Error + Retry view.
- [ ] Copy `@username` + feedback `Disalin`, expand bio, `safeOpenUrl` website & 4 sosial media, `SafetyNumberModal` E2EE, Verifikasi Akun row (kini berfungsi lewat `onOpenVerification`!).
- [ ] Semua 6 Modal (`SafetyNumberModal`, `EditProfileModal`, `PrivateAccountNoticeModal`, `ActionConfirmModal` Block, `ReportModal`, `ActionConfirmModal` Unfriend) + `<ProPlanModal>` (untuk Bento PRO self) + `<BottomSheetModal>` di `FollowProfileActions`.

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### Task 6: Redesain `GroupInfoScreen.tsx` + Hapus Duplikasi Tile `Media` (Dedicated Large-File Task)
**Ukuran:** L — 1 file besar (2.085 baris) | **Ketergantungan:** Task 2

**File Target:**
- `mobile/src/screens/GroupInfoScreen.tsx`

**Perubahan Visual (Sesuai Mockup `group-info-opt.jpg` — Light & Dark):**
- **Immersive Azure Mesh Hero:** Pasang `<ProfileHeroBackdrop variant="azureMesh" height={215} />` + tombol kaca melayang di atas hero (`←` di kiri, pil kaca `"Edit"` di kanan saat `canEditInfo`).
- **Overlapping Group Avatar & Identity:** Avatar grup `92dp` dengan ring putih/surface + soft `#30AFFF` aura + tombol kamera (`canEditInfo`) + spinner `isUpdatingAvatar` + tap fullscreen preview saat `!canEditInfo`. Diikuti judul, meta pill (`Grup Publik/Privat • N anggota` + pill Star bila berbayar), `@group_username`, `<CollapsibleText>` deskripsi, dan tanggal dibuat.
- **Koreksi UX Terkonfirmasi — Hapus Duplikasi Tile `Media`:**
  - Baris `QuickActionBar` atas HANYA merender maksimal **4 tile kaca lega**:
    1. `Forum` (selalu tampil)
    2. `Bagikan` (`canShareGroup`)
    3. `Tambah` (`isAdmin`)
    4. `Memori` (hanya saat `group?.memory_enabled === true`)
  - **HAPUS** cabang `else` yang sebelumnya merender tile `Media` di baris atas (`GroupInfoScreen.tsx` L812–818), karena tab `Media` sudah sejajar di bilah tab bawah (`Anggota | Media | Forum`).
- **2-Column Bento Highlights (`showManagementSection`) — Nol Tombol Hilang:**
  - Jika `showPaidManageRow` dan/atau `showRequestsManageRow` aktif, tampilkan strip 2-kolom `<BentoHighlightCard>`:
    - **Grup Berbayar** (`tone="amber"`, saat `showPaidManageRow`) → menampilkan harga Star / `Nonaktif` → tap buka `showPaidSheet`.
    - **Permohonan Bergabung** (`tone="violet"`, saat `showRequestsManageRow`) → menampilkan jumlah `pendingCount` + status → tap buka `JoinRequestsModal`.
  - Di bawah Bento, kartu kaca `GroupedSection` (`PENGELOLAAN GRUP`) memuat:
    - **Pengaturan & Izin Grup** (`onOpenGroupSettings` / fallback `setShowEditModal(true)`).
    - **Tautan Undangan** (`showInviteManageRow`, status `Aktif`/`Belum dibuat` → buka `showInviteSheet`) — tetap memiliki baris & tap target sendiri agar tidak pernah tertumpuk atau tersembunyi!
- **Segmented Glass Tab Bar (`Anggota (N) | Media | Forum`):**
  - Bilah tab berbentuk container pil kaca lembut (`colors.bgInput`) dengan tab aktif berbentuk pil `colors.glassSurfaceStrong` + soft shadow.
  - Search bar pil (`members.length > 5`) + kartu anggota kaca dengan pil role berwarna (`Pemilik` tint azure, `Admin` tint violet) & badge `mute`.

**Feature-Preservation Checklist `GroupInfoScreen.tsx` (WAJIB UTUH 100%):**
- [ ] Semua gate peran & tipe room (`isMainGroup`, `isCreator`, `isAdmin`, `groupPendingDel`, `canEditInfo`, `canShareGroup`, `showManagementSection`, `showPaidManageRow`, `showInviteManageRow`, `showRequestsManageRow`).
- [ ] Urutan `BackHandler` hardware Android (`showAvatarPreview → showAvatarSheet → isAddModalOpen → selectedMember → showPaidSheet → showInviteSheet → onBack`).
- [ ] `useFocusEffect` reload & deep-link `openMemoryDraftId` auto-open `MemoryArchiveModal`.
- [ ] Banner Pending Soft-Delete + Restore Grup (creator only).
- [ ] Semua 3 tab (`Anggota` + search + member action/profile tap, `Media` → `ChatMediaGalleryModal`, `Forum` → Forum Topics + optional `MemoryArchiveModal`).
- [ ] Footer Keluar / Transfer Kepemilikan (`members.length > 1`) / Hapus Grup (`members.length <= 1`), tersembunyi hanya saat creator grup utama pending deletion.
- [ ] Semua **14 Modal & Sheet** (`TransferOwnershipModal`, `DeleteGroupModal`, Paid Group Sheet, Invite Link Sheet, `SubGroupListModal`, `MemoryArchiveModal`, Add Member Fullscreen Modal, Member Management Action Sheet, Mute Member Sheet, `EditGroupInfoModal`, `GroupAvatarPickerSheet`, `MediaViewerModal`, `JoinRequestsModal`, `ChatMediaGalleryModal`).

**Verifikasi:**
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS 100%.

---

### Task 7: Verifikasi Menyeluruh, Audit Dual-Theme & Self-Review
**Ukuran:** S (verifikasi & audit akhir) | **Ketergantungan:** Task 1–6

**Langkah Verifikasi:**
1. Jalankan full typecheck & unit test suite:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
2. Audit statis anti-regresi:
   - Pastikan **0 raw hex** baru untuk warna netral di komponen yang disentuh.
   - Pastikan **0 import `BlurView` / dep native baru**.
   - Pastikan `ChatScreen` header tetap **di luar `KeyboardAvoidingView`**.
   - Pastikan semua `<Modal>` bottom sheet yang disentuh memiliki `statusBarTranslucent`.
   - Verifikasi *Feature-Preservation Checklist* baris per baris pada `git diff` untuk `MessageBubble`, `ChatInputBar`, `ChatScreen`, `UserProfileScreen`, `GroupInfoScreen`.
3. Lakukan Self-Review (`Critical`/`Major`/`Minor`) dan perbaiki semua temuan `Critical`/`Major` sebelum melaporkan ke pengguna.
4. **STOP & Minta Konfirmasi Pengguna** (*"Apakah pekerjaan ini sudah dianggap selesai dan sesuai dengan keinginan Anda?"*) — DILARANG commit sebelum konfirmasi eksplisit `"selesai"`.

---

## 3. Risiko & Mitigasi
| Risiko | Dampak | Mitigasi |
|---|---|---|
| Kontras teks gagal di Dark Mode atau bubble keluar gagal WCAG AA (`4.5:1`) | Tinggi | Pertahankan `#0a6cb8` di `bubblePalette.ts` + tambah assertion otomatis di `theme-palettes.test.js` untuk semua token kaca & bento baru di Light & Dark. |
| Ada fitur/modal/gate terhapus saat merombak file besar (`ChatScreen` 3.820 baris, `GroupInfoScreen` 2.085 baris, `UserProfileScreen` 1.753 baris) | Tinggi | Setiap layar besar dikerjakan pada **1 task terpisah**, menggunakan *diff-chunk edit* (`edit_file`) pada bagian JSX/StyleSheet saja tanpa menulis ulang logika bisnis, plus audit *Feature-Preservation Checklist* di Task 7. |
| Lag saat scroll `FlatList` di HP Android kelas menengah | Sedang | Nol `BlurView` di dalam item list; gunakan warna `rgba` + soft elevation/shadow ringan & `ChatCanvasBackdrop` memoized tunggal di luar `FlatList`. |
| Header `ChatScreen` terdorong hilang saat keyboard muncul di Android 11–12 | Tinggi | Guard eksplisit: Header tetap sibling di luar `KeyboardAvoidingView` pada Task 4. |
| Bento Saldo Star / Paket PRO di Profil Sendiri tampil kosong saat fitur dimatikan admin | Sedang | Fetch non-blocking fail-soft; kartu hanya dirender saat flag aktif (`stars_enabled` / `pro_enabled`) dan tidak pernah memblokir render profil. |
