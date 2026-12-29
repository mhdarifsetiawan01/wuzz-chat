# Implementation Plan — Mobile Brand Polish (Mockup Fidelity Pass + Extensible Hero & Bubble Architecture)

> **Standar Rencana:** Self-contained & unambiguous (Rule 4.10). Setiap layar besar (`UserProfileScreen.tsx`, `GroupInfoScreen.tsx`, `MessageBubble.tsx`) berdiri sebagai 1 task khusus tersendiri. Seluruh angka hex & rasio WCAG AA sudah diverifikasi matematis.

---

## 1. Tujuan & Kriteria Sukses Visual (Perbandingan 4 Mockup)
Menghilangkan 6 kesenjangan visual utama antara hasil HP dan 4 mockup resmi WuzzChat pada **Mode Terang & Mode Gelap**:
1. **Hero Banner Profil & Grup:** Potongan horizontal tegas tepat di tengah avatar (tanpa kabut fade), kurva mesh azure modern, tombol Back/QR/Edit berkaca putih lembut di atas hero (beralih ke surface kontras saat di-scroll), serta siap menerima custom banner gambar/preset di masa depan via `bannerSource`.
2. **Kartu Bento (Saldo Star, Paket PRO, Grup Berbayar, Permohonan):** Gradien diagonal SVG nyata (Amber emas hangat & Biru-Ungu pastel) yang kompak dan hidup, tidak lagi kotak putih pucat kosong.
3. **Hirarki & Proporsi Profil (Self & Visitor) dan Info Grup:** Pill pengikut 1 baris ramping, tombol aksi berbentuk pill penuh (`borderRadius: 999`) dengan tombol primer biru cerah (`Edit Profil` / `Chat`), Bento ditempatkan tepat di bawah pill pengikut pada Profil Diri, dan shadow Android bersih (tanpa bayangan abu-abu kusam).
4. **Ruang Chat & Gelembung Chat:** Kanvas biru-es lembut (`#EEF5FC`) dengan pola doodle terlihat halus namun jelas (`motifOpacity: 0.095`), gelembung terkirim biru cerah bergradien halus (`#1D86F2 → #1263DA`) dengan kotak reply kaca terang (`rgba(255,255,255,0.20)`), gelembung masuk putih bersih rapat tanpa shadow kusam, pill reaksi putih melayang (`🔥 4 ❤️ 2`), serta kontrak preset terpusat (`bubblePresets.ts`) yang siap membedakan **User PRO vs User Free** di masa depan.

---

## 2. Kontrak Eksak & Spesifikasi Teknis

### 2.1 Penambahan Token Simetris (`colors.ts` & `darkColors.ts`)
Semua token lama WAJIB dipertahankan agar tidak memutus kode/tes lama. Tambahkan 12 token simetris berikut di **kedua** palet (`lightColors` dan `darkColors`):

| Token | Light Mode (`colors.ts`) | Dark Mode (`darkColors.ts`) | Catatan WCAG AA |
| :--- | :--- | :--- | :--- |
| `chatCanvasBg` | `'#eef5fc'` | `'#0b1220'` | Latar kanvas chat biru-es lembut |
| `cardBorderSoft` | `'rgba(148, 163, 184, 0.24)'` | `'rgba(148, 163, 184, 0.16)'` | Border kartu halus pengganti shadow kusam Android |
| `heroGlassBtnBg` | `'rgba(255, 255, 255, 0.24)'` | `'rgba(255, 255, 255, 0.16)'` | Tombol kaca terang di atas Hero Banner |
| `heroGlassBtnBorder` | `'rgba(255, 255, 255, 0.48)'` | `'rgba(255, 255, 255, 0.26)'` | Border kaca tombol di atas Hero Banner |
| `bentoAmberGradStart` | `'#fffbeb'` | `'rgba(245, 158, 11, 0.22)'` | Awal gradien Bento Amber |
| `bentoAmberGradEnd` | `'#fde68a'` | `'rgba(180, 83, 9, 0.28)'` | Akhir gradien Bento Amber (`#0f172a` 14.3:1, `#92400e` 5.69:1) |
| `bentoAmberAccent` | `'#92400e'` | `'#fbbf24'` | Subtext/ikon Bento Amber (`>= 5.6:1` di atas `#fde68a`) |
| `bentoVioletGradStart` | `'#eff6ff'` | `'rgba(56, 189, 248, 0.18)'` | Awal gradien Bento Violet (biru pastel → ungu) |
| `bentoVioletGradEnd` | `'#e2d9fe'` | `'rgba(139, 92, 246, 0.28)'` | Akhir gradien Bento Violet (`#0f172a` 12.8:1, `#6d28d9` 5.27:1) |
| `bentoVioletAccent` | `'#6d28d9'` | `'#c4b5fd'` | Subtext/ikon Bento Violet (`>= 5.2:1` di atas `#e2d9fe`) |
| `bentoAzureGradStart` | `'#f0f9ff'` | `'rgba(48, 175, 255, 0.18)'` | Awal gradien Bento Azure |
| `bentoAzureGradEnd` | `'#dbeafe'` | `'rgba(37, 99, 235, 0.26)'` | Akhir gradien Bento Azure (`#1d4ed8` 5.49:1) |

*(Juga perbarui `bentoAmberBorder` Light ke `'rgba(245, 158, 11, 0.42)'` dan `bentoVioletBorder` Light ke `'rgba(124, 58, 237, 0.30)'`; pastikan `bentoAmberBg`, `bentoVioletBg`, `bentoAzureBg`, dan `glassOverlayBtnBg` tetap lulus 100% assertion di `theme-palettes.test.js`!)*

### 2.2 Upgrade `mobile/src/theme/bubblePalette.ts` & Modul Extensible `mobile/src/theme/bubblePresets.ts` (BARU)
- Di `mobile/src/theme/bubblePalette.ts`:
  - Light & Dark `self.background`: `'#126ee3'` (terverifikasi matematis: `#ffffff` vs `#126ee3` = **4.81:1**; `#f0f9ff` vs `#126ee3` = **4.51:1**; `#126ee3` vs `#f4f7fb` = **4.48:1 >= 3:1**; `#126ee3` vs `#0b1220` = **3.89:1 >= 3:1**!).
  - Light & Dark `self.textSecondary`: `'#f0f9ff'` (lolos WCAG AA `4.51:1` terhadap `#126ee3`!).
  - Light & Dark `self.border`: `'#126ee3'`.
  - Light & Dark `self.quoteBox`: `'rgba(255, 255, 255, 0.20)'` (kaca putih-biru terang, menggantikan `rgba(0, 0, 0, 0.22)` yang gelap suram!).
  - Light `highlight.self`: `'#0c54b8'` (lolos >= 4.5:1 dengan teks putih).
- Di `mobile/src/theme/bubblePresets.ts` (BARU — pondasi masa depan **Free vs PRO**):
  ```ts
  import type { ResolvedScheme } from './themeMode';
  import { getBubblePalette, type BubblePalette } from './bubblePalette';

  /**
   * ID preset gelembung chat.
   * Saat ini seluruh pengguna memakai 'default' (WuzzChat Free Brand).
   * Arsitektur ini siap menambahkan preset eksklusif PRO (mis. 'pro_aurora', 'pro_midnight', 'pro_sunset')
   * tanpa refactor MessageBubble.tsx di masa depan.
   */
  export type BubblePresetId = 'default';
  export type BubblePresetTier = 'free' | 'pro';

  export interface BubblePreset {
    readonly id: BubblePresetId;
    readonly tier: BubblePresetTier;
    readonly selfGradient: readonly [string, string];
    readonly selfSolidFallback: string;
    readonly selfText: string;
    readonly selfTextSecondary: string;
    readonly selfQuoteBg: string;
    readonly selfQuoteAccent: string;
    readonly otherBg: string;
    readonly otherBorder: string;
    readonly reactionPillBg: string;
    readonly reactionPillBorder: string;
    readonly reactionPillActiveBg: string;
    readonly reactionPillActiveBorder: string;
    readonly palette: BubblePalette;
  }

  export function resolveBubblePreset(
    scheme: ResolvedScheme,
    presetId?: string | null
  ): BubblePreset;
  ```
  - Nilai default Light: `selfGradient: ['#1d86f2', '#1263da']`, `otherBg: '#ffffff'`, `otherBorder: 'rgba(148, 163, 184, 0.22)'`, `reactionPillBg: '#ffffff'`, `reactionPillBorder: '#e2e8f0'`, `reactionPillActiveBg: '#eff6ff'`, `reactionPillActiveBorder: '#30afff'`.
  - Nilai default Dark: `selfGradient: ['#1778e5', '#1057c4']`, `otherBg: '#1b2740'`, `otherBorder: '#263552'`, `reactionPillBg: '#162033'`, `reactionPillBorder: '#2a3954'`, `reactionPillActiveBg: 'rgba(48, 175, 255, 0.20)'`, `reactionPillActiveBorder: '#30afff'`.
  - Bila `presetId` tidak dikenal / `null` / `undefined`, selalu fallback aman ke `'default'`.

### 2.3 Hero Banner Extensible: `mobile/src/components/ui/ProfileHeroBackdrop.tsx`
```ts
export type HeroBannerPreset = 'wuzzAzure'; // siap ditambah di masa depan tanpa breaking change
export type HeroBannerSource =
  | { type: 'mesh'; preset?: HeroBannerPreset }
  | { type: 'image'; uri: string };

export interface ProfileHeroBackdropProps {
  height?: number;
  tintColor?: string;
  variant?: 'subtle' | 'azureMesh';
  /** Kontrak siap masa depan untuk custom hero banner profil/grup. Default: mesh wuzzAzure. */
  bannerSource?: HeroBannerSource | null;
  style?: StyleProp<ViewStyle>;
}
```
- **Perubahan visual utama pada `variant="azureMesh"`:**
  - **HAPUS** `<LinearGradient id={fadeId}>` yang memudarkan hero menjadi kabut putih! Hero berakhir dengan **potongan horizontal tegas** tepat di `height` (persis seperti 3 mockup Profil & Grup).
  - Tambahkan 2 kurva gelombang mesh lembut (`<Path>` dengan `fillOpacity={0.18}` & `0.12` menggunakan `LinearGradient` diagonal) agar biru terlihat dinamis dan berdimensi seperti mockup.
  - Jika `bannerSource?.type === 'image'` dan `bannerSource.uri` valid (siap untuk masa depan), render `<Image source={{ uri: bannerSource.uri }} style={StyleSheet.absoluteFill} resizeMode="cover" />` + scrim tipis atas-bawah (`rgba(15, 23, 42, 0.30)`) agar tombol navigasi tetap terbaca.

### 2.4 Bento Gradient Sejati: `mobile/src/components/ui/BentoHighlightCard.tsx`
- Render `<Svg style={StyleSheet.absoluteFill} preserveAspectRatio="none">` dengan `<LinearGradient x1="0%" y1="0%" x2="100%" y2="100%">` memakai token `bento{Amber|Violet|Azure}GradStart` → `GradEnd` (`pointerEvents="none"`).
- Gunakan `overflow: 'hidden'`, `borderRadius: 18`, `paddingHorizontal: 13`, `paddingVertical: 11`, `elevation: 0` (Android bersih tanpa shadow abu-abu kotor!), border `1px` crisp.
- Ikon & label lebih kompak (`iconWrap` 26×26 `borderRadius: 8`, `marginBottom: 6`, `label` pakai warna `#475569` di Light / `colors.textSecondary` di Dark, `subtext` pakai `bentoAmberAccent` / `bentoVioletAccent` / `colorInfoText`).
- Tambahkan prop opsional `compactRow?: boolean` (untuk kasus Group Info saat hanya 1 Bento yang tampil penuh agar tampil horizontal ringkas 1 baris, tidak melar tinggi kosong!).

### 2.5 Clean Soft Cards & Pill Action Tile: `mobile/src/components/ui/GroupedList.tsx`
- `sectionCard`: ganti `elevation: 2` ➔ `elevation: 0`, `borderColor: colors.cardBorderSoft`, `borderRadius: 18`, `backgroundColor: colors.bgSurface` (putih bersih crisp di atas `#f4f7fb`, nol bayangan abu-abu kotor di Android!).
- `tile` (`QuickActionTile`): ganti `elevation: 2` ➔ `elevation: 0`, `borderColor: colors.cardBorderSoft`, `borderRadius: 16`, `tileRegular: { height: 62 }`.
- Tambah prop opsional `shape?: 'card' | 'pill'` (default `'card'`) pada `QuickActionTile`:
  - Saat `shape === 'pill'`: `borderRadius: 999`, `minHeight: 40`, `paddingVertical: 8`, `paddingHorizontal: 12`, `flexDirection: 'row'`, `gap: 6`, `alignItems: 'center'`, `justifyContent: 'center'`.
  - Saat `variant === 'primary'`: background `colors.accentFill` (atau `#147AE6` di Light Mode bila perlu kontras ekstra — cek: di `colors.ts` `accentFill` adalah `#30AFFF` yang sama dengan mockup tombol biru cerah!).

---

## 3. Daftar 7 Task Atomik & Berurutan

### Phase 1 — Brand Tokens, Extensible Presets & Primitif UI

#### Task 1: Upgrade Brand Tokens, `bubblePalette.ts`, Modul `bubblePresets.ts` & WCAG Tests
- **Scope:** Medium (5 berkas kode + 3 berkas tes — semua kecil & pure data/logic)
- **Dependencies:** None
- **Files:**
  - `mobile/src/theme/colors.ts` (tambah 12 token baru + perbarui border bento)
  - `mobile/src/theme/darkColors.ts` (12 token simetris identik untuk Dark Mode)
  - `mobile/src/theme/bubblePalette.ts` (upgrade `self.background` `'#126ee3'`, `self.textSecondary` `'#f0f9ff'`, `self.quoteBox` `'rgba(255, 255, 255, 0.20)'`, `highlight.self` `'#0c54b8'`)
  - `mobile/src/theme/bubblePresets.ts` (BARU — `BubblePreset`, `resolveBubblePreset`)
  - `mobile/src/theme/index.ts` (ekspor `bubblePresets`)
  - `mobile/scripts/test/theme-palettes.test.js` (tambah verifikasi WCAG AA token gradien Bento baru)
  - `mobile/scripts/test/bubble-presets.test.js` (BARU — uji preset Light/Dark, fallback unknown ID, & kontrak WCAG AA)
- **Acceptance Criteria:**
  - [ ] Kunci `lightColors` dan `darkColors` 100% identik.
  - [ ] `theme-palettes.test.js`, `bubble-palette-contrast.test.js`, `deleted-bubble-contrast.test.js`, dan `bubble-presets.test.js` semuanya PASS 100%.
  - [ ] `resolveBubblePreset('light')` & `resolveBubblePreset('dark', 'unknown_pro')` aman fallback ke `'default'`.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/theme-palettes.test.js && node scripts/test/bubble-palette-contrast.test.js && node scripts/test/deleted-bubble-contrast.test.js && node scripts/test/bubble-presets.test.js
  ```

#### Task 2: Rombak Primitif UI (`ProfileHeroBackdrop`, `BentoHighlightCard`, `GroupedList`, `ChatCanvasBackdrop`)
- **Scope:** Medium (4 berkas)
- **Dependencies:** Task 1
- **Files:**
  - `mobile/src/components/ui/ProfileHeroBackdrop.tsx` (hapus fade kabut, tambah kurva mesh crisp & prop extensible `bannerSource`)
  - `mobile/src/components/ui/BentoHighlightCard.tsx` (gradien diagonal SVG sejati, proporsi kompak, `elevation: 0`, opsi `compactRow`)
  - `mobile/src/components/ui/GroupedList.tsx` (shadow bersih `elevation: 0` + `cardBorderSoft`, tambah `shape?: 'card' | 'pill'` pada `QuickActionTile`)
  - `mobile/src/components/ui/ChatCanvasBackdrop.tsx` (latar `colors.chatCanvasBg`, `motifOpacity` `0.095` Light / `0.085` Dark, tambah motif ikon doodle halus sesuai mockup)
- **Acceptance Criteria:**
  - [ ] `ProfileHeroBackdrop` `variant="azureMesh"` tidak lagi memudar kabut di bawah, mendukung `bannerSource`, dan tetap aman untuk `variant="subtle"`.
  - [ ] `BentoHighlightCard` menampilkan gradien SVG nyata untuk `amber`, `violet`, dan `azure` di Light & Dark Mode.
  - [ ] `GroupedList` bersih dari bayangan abu-abu kusam Android dan `QuickActionTile` mendukung `shape="pill"`.
  - [ ] `ChatCanvasBackdrop` tetap `React.memo`, `pointerEvents="none"`, dan 60fps.
- **Verification:**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```
- **Checkpoint 1 (Foundation):** Semua unit test mobile & typecheck lulus 100%.

---

### Phase 2 — Mockup Fidelity pada Profil & Info Grup

#### Task 3: Rampingkan `FollowProfileActions.tsx` ke Pill Pengikut 1 Baris & Tombol Pill
- **Scope:** Small (1 berkas)
- **Dependencies:** Task 2
- **Files:**
  - `mobile/src/components/follow/FollowProfileActions.tsx`
- **Acceptance Criteria:**
  - [ ] Penghitung pengikut pemilik (`self`) berupa **1 baris pill ramping** (`2 Follower · 2 Following`, `borderRadius: 999`, `elevation: 0`, border `cardBorderSoft`), bukan kartu 2-kolom besar.
  - [ ] Penghitung pengikut visitor juga berupa **1 baris pill ramping** dengan border lembut.
  - [ ] Tambah prop opsional `renderBetweenCountsAndActions?: React.ReactNode` (untuk menyisipkan Bento Saldo Star & Paket PRO tepat di antara pill pengikut dan baris tombol aksi pada Profil Diri, persis seperti mockup!).
  - [ ] Tambah prop opsional `onEditProfile?: () => void` & `onShareQr?: () => void` (atau tetap dukung baris aksi self: **`Edit Profil` (pill primary)** · **`Privasi` (pill)** · **`Permintaan` (pill + indikator)** agar seluruh fungsi eksisting 100% tetap ada & mudah dijangkau!).
  - [ ] Tombol visitor (`Chat`/`Pesan`, `Telepon`, `Mengikuti`) memakai `shape="pill"` dengan urutan & proporsi rapat seperti mockup.
  - [ ] Seluruh test `follow-*.test.js` tetap PASS 100%.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/follow-lifecycle.test.js && node scripts/test/follow-state.test.js && npx tsc --noEmit
  ```

#### Task 4: Polish `UserProfileScreen.tsx` (Dedicated Large-File Task)
- **Scope:** Small (1 file besar >1.900 baris — dedicated task sesuai Rule 4.10)
- **Dependencies:** Task 2, Task 3
- **Files:**
  - `mobile/src/screens/UserProfileScreen.tsx`
- **Acceptance Criteria:**
  - [ ] `ProfileHeroBackdrop` memakai `variant="azureMesh" height={138 + insets.top}` (tepat memotong horizontal di tengah avatar bulat 96–100dp dengan ring putih tebal 4px + ring aksen tipis, persis mockup!).
  - [ ] State ringan `isHeroScrolled` via `onScroll` (dengan threshold `y >= 92`, hanya `setState` saat boolean berubah agar 0 re-render spam saat scroll!):
    - Di atas hero (`!isHeroScrolled`): tombol Back, QR, Edit, Menu memakai `colors.heroGlassBtnBg` + `colors.heroGlassBtnBorder` + ikon/teks `#FFFFFF` (ringan & kaca putih seperti mockup!).
    - Setelah di-scroll (`isHeroScrolled`): beralih mulus ke `colors.bgSurface` + `colors.borderDefault` + ikon/teks `colors.textPrimary` (kontras >= 7:1 di atas kanvas terang!).
  - [ ] **Profil Diri (`isOwnProfile`):** Bento 2-kolom (`Saldo Star` Amber & `Paket PRO` Violet) dirender tepat di bawah pill pengikut (lewat `renderBetweenCountsAndActions` bila `followEnabled`, atau tepat di atas tombol aksi), lalu tombol aksi pill (`Edit Profil` biru solid sebagai focal point!), lalu kartu Bio & Tautan Sosial, lalu Status & Verifikasi Akun + E2EE — persis hirarki mockup!
  - [ ] **Profil Visitor:** Avatar + nama + verified + username/status + pill pengikut + 3 tombol pill (`Pesan` biru solid, `Telepon`, `Mengikuti`) + Bio (dengan chip Lokasi & Tautan) + E2EE + Tautan Sosial.
  - [ ] Spasi vertikal dirapikan sehingga dalam 1 layar HP langsung terlihat proporsional & padat elegan; semua `elevation` kartu besar diturunkan ke `0–1` (tanpa shadow abu-abu kusam).
- **Verification:**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```

#### Task 5: Polish `GroupInfoScreen.tsx` (Dedicated Large-File Task)
- **Scope:** Small (1 file besar >2.100 baris — dedicated task sesuai Rule 4.10)
- **Dependencies:** Task 2
- **Files:**
  - `mobile/src/screens/GroupInfoScreen.tsx`
- **Acceptance Criteria:**
  - [ ] `ProfileHeroBackdrop` memakai `variant="azureMesh" height={136 + insets.top}` memotong tegas tepat di tengah avatar grup bulat (ring putih bersih + tombol kamera aksen biru).
  - [ ] Tombol topBar Back & Edit memakai `heroGlassBtnBg` kaca terang saat di puncak hero dan otomatis beralih ke `bgSurface` + `textPrimary` saat `scrollY >= 92` (`isHeroScrolled`).
  - [ ] Quick Action tiles (`Forum`, `Bagikan`, `Tambah`, `Memori`) tampil kompak (`height: 62`, `elevation: 0`, border halus `cardBorderSoft`).
  - [ ] Bento `Grup Berbayar` (Amber gradien) & `Permohonan` (Violet gradien): bila keduanya tampil, sejajar 2 kolom kompak; bila hanya 1 yang tampil (mis. Grup Publik tanpa Permohonan), gunakan `compactRow` agar tampil rapi & proporsional (tidak kotak besar kosong melar!).
  - [ ] Segmented Tab Bar (`Anggota`, `Media`, `Forum`) & kartu Pengaturan memakai `elevation: 0` + `cardBorderSoft` (bersih tanpa bayangan abu-abu kusam) serta spasi vertikal lebih rapat.
- **Verification:**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```
- **Checkpoint 2 (Profil & Info Grup):** `tsc --noEmit` 0 error & seluruh unit test lulus.

---

### Phase 3 — Mockup Fidelity pada Chat, Bubble & Final Verification Gate

#### Task 6: Polish `MessageBubble.tsx` dengan `resolveBubblePreset` & SVG Gradient (Dedicated Large-File Task)
- **Scope:** Small (1 file besar >1.600 baris — dedicated task sesuai Rule 4.10)
- **Dependencies:** Task 1
- **Files:**
  - `mobile/src/components/MessageBubble.tsx`
- **Acceptance Criteria:**
  - [ ] Menggunakan `const bubblePreset = resolveBubblePreset(scheme);` (siap menerima `presetId` PRO vs Free di masa depan tanpa mengubah struktur komponen!).
  - [ ] Bubble terkirim (`isSelf`, non-deleted, non-media-only): merender lapisan `<Svg style={StyleSheet.absoluteFill} pointerEvents="none">` dengan `<LinearGradient id={gradId} x1="0%" y1="0%" x2="100%" y2="100%">` dari `bubblePreset.selfGradient[0]` → `bubblePreset.selfGradient[1]` (`borderRadius` di-clip lewat `overflow: 'hidden'`) dan `backgroundColor: bubblePreset.selfSolidFallback` sebagai fallback instan.
  - [ ] Kotak Reply pada bubble terkirim memakai kaca putih-biru terang (`bubblePreset.selfQuoteBg` = `rgba(255, 255, 255, 0.20)`) + bar aksen kiri putih cerah (`#ffffff`), bukan blok navy gelap!
  - [ ] Bubble masuk (`!isSelf`): latar bersih `bubblePreset.otherBg`, border halus `bubblePreset.otherBorder`, `elevation: 0` (hilangkan bayangan kusam Android), padding kompak (`paddingHorizontal: 12, paddingVertical: 8`) agar pesan pendek tidak berbentuk kotak tinggi canggung.
  - [ ] Pill reaksi (`reactionPill`): latar putih bersih melayang (`bubblePreset.reactionPillBg`, border `bubblePreset.reactionPillBorder`, `borderRadius: 999`, shadow ultra-tipis) persis gaya `🔥 4 ❤️ 2` di mockup!
  - [ ] 0 `Animated` anti-pattern baru, lulus `animated-fabric-safety.test.js` dan `group-bubble.test.js`.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/group-bubble.test.js && node scripts/test/animated-fabric-safety.test.js && npx tsc --noEmit
  ```

#### Task 7: Polish Chrome `ChatScreen.tsx` & `ChatInputBar.tsx` + Full Verification Gate
- **Scope:** Small (2 berkas — targeted style edit saja, BUKAN refactor logic!)
- **Dependencies:** Task 2, Task 6
- **Files:**
  - `mobile/src/screens/ChatScreen.tsx` (edit targeted HANYA blok style floating header & kanvas background `colors.chatCanvasBg`, jangan sentuh logic chat/WS/scroll!)
  - `mobile/src/components/ChatInputBar.tsx` (edit targeted HANYA blok style floating pill composer: `elevation: 1` + border `cardBorderSoft`, dan tombol Send/Mic bulat biru cerah beraksen SVG gradien halus `#1D86F2 → #1263DA`)
  - `mobile/scripts/test/bubble-presets.test.js` (tambah static regression check bahwa `MessageBubble.tsx` memakai `resolveBubblePreset` dan `ProfileHeroBackdrop.tsx` mengekspor `HeroBannerSource`)
- **Acceptance Criteria:**
  - [ ] Header melayang di `ChatScreen.tsx` tetap di luar `KeyboardAvoidingView`, tidak lagi berbayangan abu-abu tebal Android (`elevation: 1` + `cardBorderSoft`), dan latar kanvas memakai `colors.chatCanvasBg`.
  - [ ] Input bar `ChatInputBar.tsx` bersih, pill lembut, tombol Send/Mic menonjol segar dengan kontras ikon putih >= 4.5:1.
  - [ ] Seluruh gerbang verifikasi lulus 100%.
- **Checkpoint 3 (Final Verification Gate):**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
  bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
  ```

---

## 4. Risiko & Mitigasi
| Risiko | Dampak | Mitigasi |
| :--- | :--- | :--- |
| SVG gradient di setiap bubble terkirim dalam `FlatList` mempengaruhi 60fps di HP mid-range | Sedang | Hanya 1 `<Rect>` + `<LinearGradient>` statis (tanpa filter/blur/mask), `pointerEvents="none"`, ID konstan per preset+scheme (bukan `useId` acak yang churn native node), dan hanya dirender untuk bubble `isSelf` |
| Tombol kaca terang `heroGlassBtnBg` tidak terbaca saat halaman Profil/Grup di-scroll ke area putih | Tinggi | Gunakan state `isHeroScrolled` (`y >= 92`, hanya update saat melewati ambang) untuk beralih ke `bgSurface` + `textPrimary` (`>= 7:1`) |
| Perubahan warna `bubblePalette.ts` / `colors.ts` mematahkan unit test kontras WCAG AA | Tinggi | Seluruh nilai hex sudah diverifikasi matematis (`#126ee3` vs `#ffffff` = 4.81:1, vs `#f0f9ff` = 4.51:1; `#fde68a` vs `#92400e` = 5.69:1; `#e2d9fe` vs `#6d28d9` = 5.27:1) dan dijaga otomatis oleh `theme-palettes.test.js` & `bubble-palette-contrast.test.js` |
| Perubahan layout `FollowProfileActions` mematahkan test P5 follow | Sedang | Jalankan `follow-lifecycle.test.js`, `follow-state.test.js`, `follow-api.test.js` segera setelah Task 3; pertahankan semua `accessibilityLabel` & handler |
