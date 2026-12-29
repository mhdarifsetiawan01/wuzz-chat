# Implementation Plan — Home Screen Redesign (Mockup Fidelity Light & Dark Mode)

> **Standar Rencana:** Self-contained & unambiguous (Rule 4.10). Seluruh 5 task atomik berukuran ketat (1–2 berkas), memiliki kontrak tipe eksak, guard regresi, dan verifikasi terukur pada Light Mode (*Cool Daylight*) & Dark Mode (OLED Deep Navy).

---

## 1. Tujuan & Referensi Visual
Menyamakan tampilan **Halaman Depan (`Obrolan`)** di perangkat fisik Android/iOS dengan kedua mockup resmi:
- `mockup/redesign-wuzzchat-home-light.jpg` (Light Mode *Cool Daylight*)
- `mockup/redesign-wuzzchat-home-dark.jpg` (Dark Mode OLED Deep Navy)

Perubahan mencakup:
1. **Floating Bottom Bar (`MainTabNavigator.tsx`):** Kapsul frosted opacity `0.96` (teks chat tidak tembus) + SVG *bottom fade scrim* tipis menuju tepi bawah layar agar daftar chat tidak bertabrakan dengan tombol navigasi Android `< □ ≡`.
2. **Header Bersih & Forum di Atas (`ForumBubble.tsx` + `RecentChatsScreen.tsx`):** Pindahkan tombol cepat **Forum** ke pojok kanan atas Header sebelah `⋮` (tetap menampilkan titik indikator biru bila ada draf perlu ditinjau), sehingga kanan bawah hanya punya **1 FAB utama** dengan ikon vektor `edit` bersih.
3. **Tray Horizontal Aktif & Favorit (`homeTray.ts` + `RecentChatsScreen.tsx`):** Otomatis menampilkan grup yang sedang aktif **Podcast** (ring ungu + badge headphones) / **Meeting** (ring emerald + badge mic) diikuti **Kontak Favorit**; saat kosong, blok disembunyikan total agar **0 ruang mati** di atas layar.
4. **Search Pill, Filter Pill & Atmosfer Halus (`RecentChatsScreen.tsx`):** Pendar biru tipis `ProfileHeroBackdrop variant="subtle"`, search bar pill penuh (`borderRadius: 999`), filter chips pill (`32dp`) dengan aksen biru matang `#147ae6` (Light) / `#1479cc` (Dark).
5. **Baris Chat Modern (`ChatListItem.tsx`):** Unread badge pindah ke **kanan bawah** sejajar preview pesan, **indented hairline divider** (`marginLeft: 86`), hapus pengulangan kotak `[Grup]`, dan tambahkan pill mini sesi aktif (`🎧 N` / `🎙️ N`) di kanan bawah.

---

## 2. Kontrak Eksak

### 2.1 Modul Pure Logic: `mobile/src/utils/homeTray.ts` (BARU)
```ts
import type { ConversationItem } from '../api/types';
import type { ActiveVoiceInfo, VoiceMode } from '../api/voice';

export interface HomeFavoriteContactLike {
  id: string;
  name: string;
  fullName?: string;
  avatarUrl?: string;
  unreadCount?: number;
}

export interface HomeTrayItem {
  readonly id: string;
  readonly kind: 'voice' | 'favorite';
  readonly label: string;
  readonly fullName: string;
  readonly avatarUrl?: string;
  readonly isGroup: boolean;
  readonly isOnline: boolean;
  readonly unreadCount: number;
  readonly voiceMode?: VoiceMode;
  readonly voiceParticipants?: number;
  readonly conversation?: ConversationItem;
  readonly favorite?: HomeFavoriteContactLike;
}

export const MAX_HOME_TRAY_ITEMS = 12;

export function toShortTrayLabel(name: string): string;

export function buildHomeTrayItems(opts: {
  conversations: ConversationItem[];
  favoriteContacts: HomeFavoriteContactLike[];
  activeVoiceByGroup: Record<string, ActiveVoiceInfo | null | undefined>;
  maxItems?: number;
}): HomeTrayItem[];
```
**Aturan perilaku eksak:**
- `toShortTrayLabel(name)`: trim spasi, bila >11 karakter ambil kata pertama (potong maks 11 karakter) agar label 1 baris di bawah avatar selalu rapi tanpa terpotong aneh.
- `buildHomeTrayItems`:
  1. Kumpulkan grup dari `conversations` yang memiliki `activeVoiceByGroup[id]?.active === true` dan `room?.status === 'active'` terlebih dahulu (`kind: 'voice'`, `voiceMode: room.mode`, `voiceParticipants: Math.max(1, room.current_participants ?? 1)`).
  2. Tambahkan `favoriteContacts` yang `id`-nya belum ada di `seen` (`kind: 'favorite'`, cek `isOnline` dari conversation yang cocok bila bukan grup).
  3. Potong maksimal `maxItems` (default `12`).
  4. Jika tidak ada sesi voice aktif dan `favoriteContacts` kosong, kembalikan `[]` (UI menyembunyikan seluruh section tray!).

### 2.2 `MainTabNavigator.tsx` — Frosted Capsule & Bottom Fade Scrim
- Di `AuroraTabBar`:
  - Import `Svg, { Defs, LinearGradient, Rect, Stop }` dari `react-native-svg`.
  - Di dalam `<View pointerEvents="box-none" style={[styles.tabBarOuter, { paddingBottom: Math.max(insets.bottom, spacing.md) + 12 }]}>`:
    - Render lapisan scrim absolut penuh (`StyleSheet.absoluteFill`, `pointerEvents="none"`):
      ```tsx
      <Svg width="100%" height="100%" preserveAspectRatio="none">
        <Defs>
          <LinearGradient id={`wuzz-tab-scrim-${scheme}`} x1="0%" y1="0%" x2="0%" y2="100%">
            <Stop offset="0%" stopColor={colors.bgBase} stopOpacity={0} />
            <Stop offset="42%" stopColor={colors.bgBase} stopOpacity={isDark ? 0.55 : 0.45} />
            <Stop offset="100%" stopColor={colors.bgBase} stopOpacity={0.96} />
          </LinearGradient>
        </Defs>
        <Rect x="0" y="0" width="100%" height="100%" fill={`url(#wuzz-tab-scrim-${scheme})`} />
      </Svg>
      ```
  - `tabBar`:
    - Light: `backgroundColor: 'rgba(255, 255, 255, 0.96)'`, `borderColor: colors.cardBorderSoft`
    - Dark: `backgroundColor: 'rgba(20, 30, 48, 0.96)'`, `borderColor: 'rgba(148, 163, 184, 0.22)'`
    - `elevation: 6` (Android), shadow lembut (iOS).

### 2.3 `ForumBubble.tsx` — Header Button Mode
- Tambah prop opsional pada `ForumBubbleProps`:
  ```ts
  placement?: 'fab' | 'header';
  ```
- Saat `placement === 'header'`:
  - Render `<TouchableOpacity style={styles.headerBtn}>` berukuran `36×36dp`, `borderRadius: 18`, `backgroundColor: colors.bgSurface`, `borderWidth: 1`, `borderColor: colors.cardBorderSoft`, ikon `<Icon name="forum" size={18} color={colors.textPrimary} />`.
  - Jika `reviewCount > 0`, tampilkan titik indikator aksen biru (`8×8dp`, pojok kanan atas tombol header, `#147ae6` Light / `#38bdf8` Dark dengan border `1.5px` warna `colors.bgBase`).
  - Seluruh modal (`BottomSheetModal`, `CreateSubGroupModal`, `MemoryArchiveModal`) tetap dirender identik tanpa perubahan logic!

### 2.4 `ChatListItem.tsx` — Mockup Fidelity Row
- `<Avatar ... unreadCount={0} />` (hapus badge unread yang menempel di sudut avatar!).
- Hapus rendering kotak `styles.groupTypeTag` (`[Grup]`) di sebelah judul grup (ikon grup di avatar tetap ada sebagai penanda visual bersih).
- `bottomRow`:
  - Kiri: preview teks / `voicePreviewRow`.
  - Kanan (`styles.rightMeta`):
    - Jika `isPinned`: `<IconText style={styles.pinIcon}>📌</IconText>`.
    - Jika `isVoiceActive`: pill mini sesi aktif (`styles.voiceCountPill`) dengan ikon mikro (`headphones` untuk podcast, `mic` untuk meeting) + jumlah peserta (`voiceJoinedCount`). Warna kontras WCAG AA:
      - Podcast: Light bg `rgba(124, 58, 237, 0.12)` + teks `#6d28d9`; Dark bg `rgba(167, 139, 250, 0.18)` + teks `#c4b5fd`.
      - Meeting: Light bg `rgba(16, 185, 129, 0.14)` + teks `#047857`; Dark bg `rgba(52, 211, 153, 0.18)` + teks `#34d399`.
    - Jika `hasUnread`: pill unread bulat (`minWidth: 20, height: 20, borderRadius: 10`, bg `isDark ? colors.unreadBadgeBg : '#147ae6'`, teks `#ffffff` `fontSize: 11, fontWeight: '700'`).
- **Indented Hairline Divider:** Hapus `borderBottomWidth` dari `rowContainer`; render `<View style={styles.indentedDivider} />` (`height: StyleSheet.hairlineWidth`, `marginLeft: 86`, `backgroundColor: colors.borderSubtle`) di dalam wrapper atau absolut bawah `left: 86, right: 0, bottom: 0`!
- `timeUnread`: `color: isDark ? colors.accentPrimary : '#147ae6'`.

---

## 3. Daftar 5 Task Atomik & Berurutan

### Phase 1 — Pure Logic, Bottom Bar Scrim & Forum Header

#### Task 1: Buat `mobile/src/utils/homeTray.ts` & Unit Test `home-tray.test.js`
- **Scope:** Small (2 berkas)
- **Dependencies:** None
- **Files:**
  - `mobile/src/utils/homeTray.ts` (BARU)
  - `mobile/scripts/test/home-tray.test.js` (BARU)
- **Acceptance Criteria:**
  - [ ] `buildHomeTrayItems` menempatkan grup voice aktif di urutan terdepan, diikuti favorit tanpa duplikasi ID, dibatasi maks 12 item.
  - [ ] Mengembalikan `[]` bila tidak ada voice aktif maupun favorit.
  - [ ] `toShortTrayLabel` merapikan nama panjang ke 1 kata pendek maks 11 karakter.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/home-tray.test.js
  ```

#### Task 2: Polish `MainTabNavigator.tsx` (Frosted Capsule `0.96` + SVG Bottom Fade Scrim)
- **Scope:** Small (1 berkas)
- **Dependencies:** None
- **Files:**
  - `mobile/src/navigation/MainTabNavigator.tsx`
- **Acceptance Criteria:**
  - [ ] `AuroraTabBar` merender SVG bottom fade scrim `pointerEvents="none"` di belakang kapsul (transparan di atas ➔ `colors.bgBase` `0.96` di tepi bawah).
  - [ ] Kapsul `tabBar` memakai opacity `0.96` di Light & Dark Mode sehingga teks chat di belakang tidak tembus.
  - [ ] Animasi spring `slide` & `TabItem` (`useNativeDriver: true`) tetap 100% utuh dan lolos `animated-fabric-safety.test.js`.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/animated-fabric-safety.test.js && npx tsc --noEmit
  ```

#### Task 3: Tambah `placement?: 'fab' | 'header'` di `ForumBubble.tsx`
- **Scope:** Small (1 berkas)
- **Dependencies:** None
- **Files:**
  - `mobile/src/components/forum/ForumBubble.tsx`
- **Acceptance Criteria:**
  - [ ] Prop `placement` default `'fab'` (backward-compatible).
  - [ ] Saat `placement="header"`, tombol tampil sebagai lingkaran `36×36dp` rapi untuk header dengan indikator titik biru bila `reviewCount > 0`.
  - [ ] Semua modal Forum & `forum-lifecycle.test.js` lulus 100%.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/forum-lifecycle.test.js && npx tsc --noEmit
  ```
- **Checkpoint 1:**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```

---

### Phase 2 — `ChatListItem`, `RecentChatsScreen` & Final Verification Gate

#### Task 4: Redesign `ChatListItem.tsx` Sesuai Mockup Light & Dark Mode
- **Scope:** Small (1 berkas)
- **Dependencies:** None
- **Files:**
  - `mobile/src/components/ChatListItem.tsx`
- **Acceptance Criteria:**
  - [ ] Unread badge pindah dari avatar ke kolom kanan bawah (`minWidth: 20, height: 20, borderRadius: 10`, biru matang `#147ae6` Light / `#1479cc` Dark).
  - [ ] Garis pemisah di-indent sejajar teks (`left: 86, right: 0, bottom: 0`, `StyleSheet.hairlineWidth`).
  - [ ] Kotak tag `[Grup]` berulang dihapus; pill mini sesi aktif (`🎧 N` / `🎙️ N`) tampil di kanan bawah saat `isVoiceActive`.
  - [ ] `React.memo` tetap aktif, 0 prop baru yang memecah pemanggil.
- **Verification:**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```

#### Task 5: Redesign `RecentChatsScreen.tsx` + Regression Guard & Final Verification Gate
- **Scope:** Small (2 berkas — `RecentChatsScreen.tsx` ~1.074 baris dedicated task + regression test)
- **Dependencies:** Task 1, Task 2, Task 3, Task 4
- **Files:**
  - `mobile/src/screens/RecentChatsScreen.tsx`
  - `mobile/scripts/test/home-tray.test.js` (tambah static regression guard untuk `placement="header"`, `wuzz-tab-scrim`, dan `buildHomeTrayItems`)
- **Acceptance Criteria:**
  - [ ] Pendar atas halus `<ProfileHeroBackdrop variant="subtle" height={150 + insets.top} />`.
  - [ ] Header kanan menampilkan `<ForumBubble placement="header" ... />` di sebelah `⋮` (tanpa shadow kusam Android), dan `<ForumBubble>` di posisi FAB bawah dihapus.
  - [ ] Wordmark `WuzzChat` menggunakan `#147ae6`/`#f59e0b` (Light) dan `#38bdf8`/`#fbbf24` (Dark).
  - [ ] Search bar berbentuk pill penuh (`borderRadius: 999`, `borderWidth: 1`, `borderColor: colors.cardBorderSoft`).
  - [ ] Tray Horizontal **Aktif & Favorit** (`buildHomeTrayItems`) hanya dirender saat `trayItems.length > 0` (0 ruang mati saat kosong!), dengan ring glow violet (Podcast) / emerald (Meeting) + badge mini ikon, serta avatar favorit bersih.
  - [ ] Filter chips pill penuh (`borderRadius: 999`, `minHeight: 32`), aktif `#147ae6` (Light) / `#1479cc` (Dark).
  - [ ] Hanya **1 FAB utama** di kanan bawah (`#147ae6` Light / `#1479cc` Dark) memakai ikon vektor `<Icon name="edit" size={22} color="#ffffff" />` (menggantikan emoji `💬`).
- **Checkpoint 2 (Final Verification Gate):**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
  bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
  ```

---

## 4. Risiko & Mitigasi
| Risiko | Dampak | Mitigasi |
| :--- | :--- | :--- |
| Sentuhan pada item daftar chat di dekat area bottom scrim terhalang oleh `<Svg>` scrim | Tinggi | Wajib pasang `pointerEvents="none"` pada container scrim & `pointerEvents="box-none"` pada `tabBarOuter` |
| Posisi `ForumBubble` di header merusak z-index modal `BottomSheetModal` | Rendah | `BottomSheetModal` menggunakan React Native `<Modal>` native terpisah sehingga tetap dirender fullscreen di atas semua view |
| Label nama panjang di Tray Avatar horizontal memotong/wrap 2 baris | Rendah | Gunakan `toShortTrayLabel(name)` + `numberOfLines={1}` + lebar slot tetap `66dp` |
| Kontras warna teks/badge di Light & Dark Mode menurun | Sedang | Gunakan warna terverifikasi WCAG AA (`#147ae6` + `#ffffff` = 4.6:1; `#6d28d9` & `#047857` pada tint lembut >= 5:1) |
