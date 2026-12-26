# Mockup UI/UX Lengkap: Verifikasi Akun (`is_verified`)

> **Tanggal:** 26 Desember 2026  
> **Acuan Design System:**
> - Mobile: [`mobile/DESIGN.md`](../../../mobile/DESIGN.md) Bagian 9 (*Pola Desain Kanonik Telegram Modern*: `ProfileHeroBackdrop`, `GroupedSection`/`GroupedRow`, ikon squircle vektor 0 emoji mentah, modal layar penuh dengan header di luar `KeyboardAvoidingView`, 100% dual-theme terang/gelap, i18n ID + EN).
> - Web Admin: [`frontend/app/admin/AdminShell.tsx`](../../../frontend/app/admin/AdminShell.tsx) & [`frontend/app/admin/admin.css`](../../../frontend/app/admin/admin.css).
> - UI Netral Play Policy: tidak pernah menyebut metode pembayaran di luar Google Play.

---

## 0. Peta Alur Layar (*User Flow*)

```mermaid
flowchart TD
    S["SettingsScreen (Row Verifikasi Akun)"] --> V["VerificationScreen"]
    P["UserProfileScreen (Baris Kontekstual Self-Only)"] --> V
    V -->|"Status: Belum aktif & klik Lanjut"| M["VerificationApplyModal (Layar Penuh - Form A)"]
    M -->|"Saldo Star cukup"| E1["POST /apply -> Star Escrow Hold"]
    M -->|"Saldo Star kurang (SKU Play)"| G["Google Play Billing (star_verified_30d)"]
    G -->|"Kredit Star sukses"| E1
    M -->|"Atau Tambah Star Biasa"| ST["StarsScreen"]
    E1 --> V2["VerificationScreen (State: Menunggu Peninjauan)"]
    V2 -->|"Klik Batalkan"| V
    V -->|"Status: Aktif & klik Perpanjang"| R["POST /renew (Instan jika profil sama)"]
    EP["EditProfileModal (User Verified ganti Nama)"] --> D["Center Dialog: Jeda Centang Biru?"]
    D -->|"Ubah & Tinjau Ulang"| V3["Status: Tinjau Ulang Profil (Pending Re-Review)"]
```

---

## 1. Mobile — Pintu Masuk Dinamis (Pilihan 2, Server-Driven)

### 1A. `SettingsScreen.tsx` (Seksi 1, tepat di bawah `Saldo Star`)
Baris hanya muncul bila `ui_flags.should_show_settings_row === true` (yaitu `show_entry_in_settings && (paid_registration_enabled || show_free_coming_soon)` **ATAU** user sudah punya status `active` / `pending_review` / `pending_rereview`).

```text
┌────────────── PENGATURAN ──────────────┐
│  ┌──────────────────────────────────┐  │
│  │ [👤] Profil Saya               › │  │  icon: "user" (tintAccent10)
│  │ ──────────────────────────────── │  │
│  │ [★ ] Saldo Star          100 ★ › │  │  icon: "star" (tintWarning10)
│  │ ──────────────────────────────── │  │
│  │ [✓ ] Verifikasi Akun     <VAL> › │  │  icon: "verified" (tintAccent10)
│  │ ──────────────────────────────── │  │
│  │ [📹] Manajemen Live            › │  │
│  │ ──────────────────────────────── │  │
│  │ [👥] Permintaan Follow         › │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

**Tabel `<VAL>` & Warna Teks di `SettingsScreen`:**

| State User | Teks ID (`value`) | Teks EN (`value`) | Warna Token |
|---|---|---|---|
| `none` / `expired` / `rejected` / `revoked` | `Belum aktif` | `Not active` | `colors.textMuted` |
| `pending_review` | `Ditinjau` | `Under review` | `colors.colorWarning` |
| `pending_rereview` | `Tinjau ulang` | `Re-review` | `colors.colorWarning` |
| `active` (berbayar, > 3 hari) | `Aktif · 24 hari` | `Active · 24d` | `colors.accentPrimary` |
| `active` (berbayar, <= 3 hari) | `Segera habis` | `Expiring soon` | `colors.colorWarning` |
| `active` (permanen / manual) | `Terverifikasi` | `Verified` | `colors.colorOnline` |

### 1B. `UserProfileScreen.tsx` (Khusus Profil Sendiri `isSelf === true`)
Tidak pernah tampil saat melihat profil orang lain. Hanya muncul bila `ui_flags.should_show_profile_row === true` (`show_entry_in_profile && paid_registration_enabled` atau status `pending_review` / `pending_rereview` / `is_expiring_soon`). Saat user sudah `active` normal (>3 hari) atau permanen, kartu ini otomatis **disembunyikan** agar profil tetap bersih (status detail tetap dapat dibuka dari `SettingsScreen`).

```text
┌───────────── PROFIL SAYA ──────────────┐
│ ←             ( Avatar )       QR Edit │
│             Arif Setiawan              │
│            @mhdarifsetiawan            │
│        120 Follower · 45 Following     │
│        [ Privasi ]  [ Permintaan ]     │
├────────────────────────────────────────┤
│ ┌────────────────────────────────────┐ │  ← GroupedSection kontekstual (isSelf only)
│ │ [✓] Dapatkan Centang Biru        › │ │    • none/expired: "Dapatkan Centang Biru"
│ │     Ajukan verifikasi akunmu       │ │      sub: "Ajukan verifikasi akunmu"
│ └────────────────────────────────────┘ │    • pending_review: "Verifikasi Ditinjau"
│ ┌────────────────────────────────────┐ │      sub: "150 Star ditahan di escrow"
│ │ @username         @mhdarifsetiawan │ │    • pending_rereview: "Perlu Tinjauan Ulang"
│ │ Bio               Developer...     │ │      sub: "Perubahan profil sedang ditinjau"
│ └────────────────────────────────────┘ │    • expiring H-3: "Centang Biru Segera Habis"
└────────────────────────────────────────┘      sub: "Sisa 2 hari · Ketuk untuk perpanjang"
```

---

## 2. Mobile — `VerificationScreen.tsx` (Semua 6 State Utama)

### 2A. State `none` (Belum Terverifikasi — Siap Mengajukan)
```text
┌────────────────────────────────────────┐
│ ←  Verifikasi Akun                     │  ← Top bar transparan (di atas ProfileHeroBackdrop)
│                                        │
│             ╭──────────╮               │
│             │  Avatar  │ (88dp circle) │
│             ╰──────────╯               │
│          Arif Setiawan  [✓]            │  ← Live preview nama + VerifiedBadge biru
│            @mhdarifsetiawan            │
│      [ Belum Terverifikasi ]           │  ← Pil status lembut (bgInput / textSecondary)
├────────────────────────────────────────┤
│  PILIH JALUR VERIFIKASI                │  ← Section header uppercase (textMuted)
│  ┌──────────────────────────────────┐  │
│  │ [✓] Verifikasi Berbayar          │  │  ← GroupedSection card (border: accentPrimary 30%)
│  │     150 Star / 30 hari           │  │    badge kanan: "Tersedia" (tintAccent10)
│  │                                  │  │
│  │  ✓ Centang biru di chat, grup &  │  │    ikon vektor check kecil (colors.accentPrimary)
│  │    linimasa                      │  │
│  │  ✓ Ditinjau tim (Star aman di    │  │
│  │    escrow, kembali jika ditolak) │  │
│  │  ✓ Perpanjang instan kapan saja  │  │
│  │    tanpa kehilangan sisa hari    │  │
│  │                                  │  │
│  │  ┌────────────────────────────┐  │  │
│  │  │  Lanjut Ajukan Verifikasi  │  │  │  ← Primary Button (bg: accentFill, text: textOnAccent)
│  │  └────────────────────────────┘  │  │
│  └──────────────────────────────────┘  │
│                                        │
│  ┌──────────────────────────────────┐  │  ← Tampil hanya bila show_free_coming_soon = true
│  │ [🛡] Verifikasi Gratis  [Segera] │  │    pil kanan: "Segera Hadir" (bgInput, textMuted)
│  │     Untuk tokoh publik, brand,   │  │    opacity konten 0.72, non-interaktif
│  │     dan komunitas resmi dengan   │  │
│  │     bukti publik. Belum dibuka.  │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

### 2B. State `pending_review` (Menunggu Peninjauan — Star di Escrow)
```text
┌────────────────────────────────────────┐
│ ←  Verifikasi Akun                     │
│             ( Avatar )                 │
│          Arif Setiawan                 │
│       [ Menunggu Peninjauan ]          │  ← Pil amber (tintWarning10 / colorWarning)
├────────────────────────────────────────┤
│  PROGRES PENGAJUAN                     │
│  ┌──────────────────────────────────┐  │
│  │ ● 1. Pengajuan diterima          │  │  ← Hijau (colorOnline)
│  │      150 Star ditahan di escrow  │  │
│  │ │                                │  │
│  │ ◉ 2. Sedang ditinjau tim         │  │  ← Amber (colorWarning)
│  │      Batas tinjau s/d 2 Jan 2027 │  │
│  │ │                                │  │
│  │ ○ 3. Centang biru aktif 30 hari  │  │  ← Abu (textMuted)
│  └──────────────────────────────────┘  │
│                                        │
│  RINGKASAN PENGAJUAN                   │
│  ┌──────────────────────────────────┐  │
│  │ Kategori       Individu / Kreator│  │
│  │ Tautan         instagram.com/... │  │
│  │ Star tertahan  150 Star          │  │
│  └──────────────────────────────────┘  │
│                                        │
│  ┌──────────────────────────────────┐  │  ← Secondary / Danger outline button
│  │   Batalkan Pengajuan (Kembali    │  │    Dialog konfirmasi -> DELETE /applications/{id}
│  │          150 Star)               │  │    -> Escrow langsung kembali ke saldo
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

### 2C. State `active` (Terverifikasi Berbayar & H-3 Segera Habis)
```text
┌────────────────────────────────────────┐
│ ←  Verifikasi Akun                     │
│             ( Avatar )                 │
│          Arif Setiawan  [✓]            │  ← VerifiedBadge aktif
│        [ Terverifikasi Aktif ]         │  ← Pil biru/hijau (tintSuccess10 / colorOnline)
├────────────────────────────────────────┤
│  ┌──────────────────────────────────┐  │  ← Banner amber HANYA muncul saat H-3 (is_expiring_soon)
│  │ ⚠ Masa aktif berakhir 2 hari lagi│  │
│  │   Perpanjang sekarang agar       │  │
│  │   centang biru tidak terputus.   │  │
│  └──────────────────────────────────┘  │
│                                        │
│  STATUS KEANGGOTAAN                    │
│  ┌──────────────────────────────────┐  │
│  │ Jalur          Berbayar (Star)   │  │
│  │ Aktif sejak    26 Des 2026       │  │
│  │ Berlaku hingga 25 Jan 2027       │  │
│  │ Sisa waktu     28 hari           │  │
│  └──────────────────────────────────┘  │
│                                        │
│  ┌──────────────────────────────────┐  │  ← Muncul bila paid_registration_enabled = true
│  │  Perpanjang 30 Hari (150 Star)   │  │    • Saldo cukup -> POST /renew (Instan, +30 hari)
│  └──────────────────────────────────┘  │    • Saldo kurang -> Beli SKU Verified / Tambah Star
│  (Sisa 28 hari tetap ditambahkan;      │
│   total menjadi 58 hari.)              │
│                                        │
│  ATURAN PROFIL                         │
│  ┌──────────────────────────────────┐  │
│  │ ℹ Mengubah nama tampilan akan    │  │
│  │   menjeda centang biru sementara │  │
│  │   untuk tinjauan ulang. Foto &   │  │
│  │   bio tetap bebas diubah.        │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

*(Jika `is_permanent === true` / manual admin: hanya tampil kartu Status `Terverifikasi Resmi · Permanen` + kotak Aturan Profil, **tanpa** tombol perpanjang.)*

### 2D. State `pending_rereview` (Pasca Ubah Nama Tampilan)
```text
┌────────────────────────────────────────┐
│ ←  Verifikasi Akun                     │
│             ( Avatar )                 │
│          Nama Baru                     │  ← VerifiedBadge dijeda sementara
│        [ Perlu Tinjauan Ulang ]        │  ← Pil amber
├────────────────────────────────────────┤
│  ┌──────────────────────────────────┐  │
│  │ ⚠ Centang biru dijeda sementara  │  │
│  │   Kami sedang meninjau perubahan │  │
│  │   nama tampilanmu:               │  │
│  │   "Arif Setiawan" → "Nama Baru"  │  │
│  │                                  │  │
│  │   Sisa masa aktif (24 hari)      │  │
│  │   tetap aman selama tinjauan.    │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

### 2E. State `rejected` (Ditolak + Cooldown) & `revoked` (Dicabut)
```text
┌────────────────────────────────────────┐
│  ┌──────────────────────────────────┐  │
│  │ ✕ Pengajuan Sebelumnya Ditolak   │  │  (atau "Lencana Verifikasi Dicabut")
│  │   Alasan: Nama tampilan menyerupai│ │
│  │   merek pihak lain tanpa bukti.  │  │
│  │                                  │  │
│  │   ✓ 150 Star telah dikembalikan  │  │  ← Hanya untuk state rejected (escrow refund)
│  │     ke saldo Star Anda.          │  │
│  │                                  │  │
│  │   Dapat mengajukan lagi dalam    │  │  ← Tampil jika now < cooldown_until
│  │   22 jam 15 menit.               │  │
│  └──────────────────────────────────┘  │
│  [ Ajukan Ulang (Disabled saat cooldown) ] │
└────────────────────────────────────────┘
```

---

## 3. Mobile — `VerificationApplyModal.tsx` (Form A — Layar Penuh Ramah Keyboard)

**Struktur KAV Wajib (`mobile/DESIGN.md` Bagian 5A & 9):**
- `<Modal visible={visible} animationType="slide" presentationStyle="fullScreen" statusBarTranslucent>`
- **Header (`Batal | Ajukan Verifikasi`) berada DI LUAR `KeyboardAvoidingView`**.
- `KeyboardAvoidingView` (`behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`) hanya membungkus `ScrollView` + footer tombol aksi dengan `paddingBottom: Math.max(insets.bottom, spacing.md)`.

```text
┌────────────────────────────────────────┐
│ Batal        Ajukan Verifikasi         │  ← Header STICKY di luar KAV (borderBottom hairline)
├────────────────────────────────────────┤
│  SYARAT KELAYAKAN                      │
│  ┌──────────────────────────────────┐  │
│  │ ✓ Akun tertaut Google            │  │  ← Jika ada yg ✕ (merah), tampil tombol pintas
│  │ ✓ Umur akun minimal 7 hari (45h) │  │    mis. "Lengkapi Profil" (buka EditProfileModal)
│  │ ✓ Profil lengkap (nama & foto)   │  │
│  │ ✓ Tanpa penangguhan & utang Star │  │
│  └──────────────────────────────────┘  │
│                                        │
│  KATEGORI AKUN (WAJIB)                 │
│  ┌──────────────────────────────────┐  │
│  │ (●) Individu / Kreator           │  │  ← Radio rows dalam GroupedSection
│  │ ( ) Bisnis / Brand               │  │
│  │ ( ) Komunitas / Organisasi       │  │
│  │ ( ) Tokoh Publik                 │  │
│  └──────────────────────────────────┘  │
│                                        │
│  TAUTAN REFERENSI (OPSIONAL, MAKS 2)   │
│  ┌──────────────────────────────────┐  │
│  │ https://instagram.com/...        │  │  ← Input borderless inline
│  │ ──────────────────────────────── │  │
│  │ + Tambah tautan kedua            │  │  ← Muncul jika links.length < 2
│  └──────────────────────────────────┘  │
│  Membantu tim memastikan keaslian      │
│  akunmu tanpa perlu mengunggah KTP.    │
│                                        │
│  CATATAN UNTUK PENINJAU (OPSIONAL)     │
│  ┌──────────────────────────────────┐  │
│  │ Tulis keterangan singkat...      │  │  ← Multiline input (maks 250 karakter)
│  │                          0 / 250 │  │
│  └──────────────────────────────────┘  │
│                                        │
│  RINGKASAN STAR                        │
│  ┌──────────────────────────────────┐  │
│  │ Biaya verifikasi (30 hari) 150 ★ │  │
│  │ Saldo Star Anda saat ini   100 ★ │  │
│  │ Status      Kurang 50 Star       │  │
│  └──────────────────────────────────┘  │
│                                        │
│  [✓] Saya memahami Star ditahan selama │  ← Checkbox wajib (target sentuh >= 44x44dp)
│      peninjauan (maks 7 hari) dan      │
│      kembali utuh jika ditolak. Ubah   │
│      nama tampilan menjeda lencana.    │
├────────────────────────────────────────┤  ← Sticky bottom bar (safe-area bottom padding)
│  ── KASUS A (Saldo >= 150 Star) ──     │
│  ┌──────────────────────────────────┐  │
│  │   Ajukan & Tahan 150 Star        │  │  ← Primary Button (accentFill / textOnAccent)
│  └──────────────────────────────────┘  │
│                                        │
│  ── KASUS B (Saldo < 150 Star) ──      │
│  ┌──────────────────────────────────┐  │
│  │ Beli Paket Star Verified         │  │  ← Primary Button: Play Billing SKU star_verified_30d
│  │ (150 Star · Rp19.000) & Ajukan   │  │    (harga lokal langsung dari Google Play!)
│  └──────────────────────────────────┘  │
│  ┌──────────────────────────────────┐  │
│  │     Atau Tambah Star Biasa       │  │  ← Secondary Button (bgSurface / textPrimary)
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

---

## 4. Mobile — Dialog *Profile Lock* di `EditProfileModal.tsx`

Muncul **hanya** jika user berstatus `is_verified === true` dan nilai `displayName.trim() !== initialDisplayName.trim()`:

```text
         ┌──────────────────────────────────┐
         │     Jeda Centang Biru Sementara? │
         │                                  │
         │  Karena kamu mengubah nama       │
         │  tampilan, centang biru akan     │
         │  dijeda sementara sampai         │
         │  ditinjau ulang oleh tim kami.   │
         │                                  │
         │  Sisa masa aktifmu tetap aman    │
         │  dan tidak hangus.               │
         │                                  │
         │  [ Batal ]  [ Ubah & Tinjau ]    │
         └──────────────────────────────────┘
```
*(Ubah `avatar_url`, `bio`, atau tautan sosial → simpan langsung tanpa dialog ini.)*

---

## 5. Web Dashboard Admin (`/admin/verifications`)

### 5A. Visibilitas Sidebar ([AdminShell.tsx](../../../frontend/app/admin/AdminShell.tsx))
- **`wuzz_admin`:** melihat semua menu seperti biasa + **`Verifikasi Akun`** di grup **`Layanan & Monetisasi`**, serta semua **4 tab** (*Antrean*, *Terverifikasi*, *Audit Log*, *Pengaturan & Delegasi*).
- **`wuzz_moderator` yang didelegasikan:** melihat `Ringkasan`, `Laporan`, `Pengguna` + **`Verifikasi Akun`** (hanya tab *Antrean* dan *Terverifikasi* baca-saja).
- **Akun reguler yang didelegasikan `wuzz_admin`:** dapat masuk di `/admin`, langsung diarahkan ke `/admin/verifications`, sidebar hanya menampilkan **`Verifikasi Akun`**, dan hanya melihat tab *Antrean* + *Terverifikasi* baca-saja.

### 5B. Tab 1 — Antrean Tinjauan (`QueueTab.tsx`)
```text
┌─────────────────────────────────────────────────────────────────────────┐
│ Verifikasi Akun                                                         │
│ [ Antrean (4) ]  [ Terverifikasi (12) ]  [ Audit Log ]  [ Pengaturan ]  │
├─────────────────────────────────────────────────────────────────────────┤
│ Filter: [ Semua (4) ] [ Pengajuan Baru (3) ] [ Tinjau Ulang Profil (1) ]│
│                                                                         │
│ ┌─────────────────────────────────────────────────────────────────────┐ │
│ │ [BARU]  (Av) Arif Setiawan (@mhdarifsetiawan)        150 ★ Escrow   │ │
│ │         Kategori: Individu/Kreator · Google: ✓ · Umur akun: 45 hari │ │
│ │         Follower: 120 · Laporan moderasi terbuka: 0                 │ │
│ │         Tautan: https://instagram.com/mhdarifsetiawan ↗             │ │
│ │         Catatan: "Akun pribadi dan pengelola komunitas WuzzChat."   │ │
│ │         Diajukan: 26 Des 2026 14:30 · Batas escrow: 2 Jan 2027      │ │
│ │                                                                     │ │
│ │         [ ✓ Setujui & Aktifkan 30 Hari ]   [ ✕ Tolak & Refund Star ]│ │
│ └─────────────────────────────────────────────────────────────────────┘ │
│                                                                         │
│ ┌─────────────────────────────────────────────────────────────────────┐ │
│ │ [TINJAU ULANG]  (Av) Nama Baru (@budi_dev)          Sisa 24 hari    │ │
│ │         Perubahan Nama: "Budi Santoso"  ──▶  "Nama Baru"            │ │
│ │         Laporan moderasi terbuka: 0 · Sumber: Berbayar (Star)       │ │
│ │                                                                     │ │
│ │         [ ✓ Setujui & Aktifkan Lagi ]      [ ✕ Tolak & Cabut ]      │ │
│ └─────────────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────────────┘
```
*(Saat klik **Tolak**, muncul inline box dengan preset cepat: `Indikasi peniruan identitas`, `Profil/nama tidak sesuai`, `Melanggar ketentuan` + kolom alasan kustom wajib isi.)*

### 5C. Tab 2 — Akun Terverifikasi (`ActiveTab.tsx`) & Panel Bypass by `@username`
- Filter sumber (`Semua`, `Berbayar Star`, `Manual / Legacy`, `Tinjau Ulang`, `Segera Habis`) + pencarian `@username`.
- Tombol header khusus `wuzz_admin`: **`+ Beri Lencana Manual (Bypass)`** membuka panel 2-langkah terproteksi:
```text
┌─── BERI LENCANA MANUAL (BYPASS — KHUSUS ADMIN UTAMA) ───────────────────┐
│ Langkah 1 — Cari Target Eksak (@username)                               │
│ [ @tokoh_resmi                          ]  [ Cek Akun ]                 │
│                                                                         │
│ ┌─ PRATINJAU TARGET ──────────────────────────────────────────────────┐ │
│ │ (Av) Tokoh Resmi (@tokoh_resmi) · Akun aktif · Belum terverifikasi  │ │
│ │      ID: 8f1a...3c2e · Google: ✓ · Laporan terbuka: 0               │ │
│ └─────────────────────────────────────────────────────────────────────┘ │
│                                                                         │
│ Langkah 2 — Detail & Konfirmasi Keamanan                                │
│ Kategori:  [ Tokoh Publik ▾ ]     Durasi: (●) Permanen  ( ) [30] hari   │
│ Alasan (wajib, min 5 kar): [ Akun resmi mitra WuzzChat                ] │
│ Password Admin (wajib):    [ •••••••••••• ]  (Step-up verification)     │
│                                                                         │
│ ℹ Bypass melewati syarat otomatis & biaya Star. Jika target punya       │
│   escrow pengajuan aktif, Star-nya akan otomatis dikembalikan utuh.     │
│   Tercatat permanen di Audit Log beserta IP & aktor.                    │
│                                                                         │
│                              [ Batal ]  [ ✓ Aktifkan Centang Biru ]     │
└─────────────────────────────────────────────────────────────────────────┘
```
- Per baris (khusus `wuzz_admin`): tombol **`Cabut Lencana`** (wajib isi alasan + checkbox opsional *"Refund transaksi Star terakhir (khusus kesalahan teknis)"*).

### 5D. Tab 3 — Audit Log (`AuditTab.tsx`, khusus `wuzz_admin`)
- Tabel kronologis terbaru: `Waktu | Aksi | Target User | Aktor | Alasan / Detail`.

### 5E. Tab 4 — Pengaturan & Delegasi (`SettingsTab.tsx`, khusus `wuzz_admin`)
```text
┌─── SAKELAR & TATA LETAK PINTU MASUK ───────────────────────────────────┐
│ [✓] Buka pendaftaran verifikasi berbayar (paid_registration_enabled)   │
│ [✓] Tampilkan kartu "Segera Hadir" jalur gratis (show_free_coming_soon)│
│ [✓] Tampilkan pintu masuk di Pengaturan (show_entry_in_settings)       │
│ [✓] Tampilkan baris kontekstual di Profil Saya (show_entry_in_profile) │
│ [✓] Wajib review admin sebelum aktif (require_admin_review)            │
│ [✓] Perpanjangan instan jika nama/username tak berubah                 │
├────────────────────────────────────────────────────────────────────────┤
│ HARGA, SKU GOOGLE PLAY & SYARAT OTOMATIS                               │
│ Harga Star: [ 150 ]   Durasi (hari): [ 30 ]   Batas Escrow (hari): [7] │
│ Play SKU Verified: [ star_verified_30d ]   Star per SKU: [ 150 ]       │
│ Umur akun min (hari): [ 7 ]   Cooldown tolak (jam): [ 24 ]             │
│ [✓] Wajib akun tertaut Google              [ Simpan Pengaturan ]       │
├────────────────────────────────────────────────────────────────────────┤
│ DELEGASI PENINJAU (Boleh Setujui/Tolak Antrean)                        │
│ Tambah peninjau: [ @username ] [ Catatan opsional ] [ + Beri Akses ]   │
│ • @mod_sinta (wuzz_moderator) · Diberikan oleh @admin · [ Cabut ]      │
│ • @staff_rani (user)          · Diberikan oleh @admin · [ Cabut ]      │
└────────────────────────────────────────────────────────────────────────┘
```

---

## 6. Checklist Kepatuhan Visual (Kontras, Tema & Aksesibilitas)
- 100% warna mobile dari `useTheme()` (`colors.bgApp`, `colors.bgCard`, `colors.bgSurface`, `colors.textPrimary`, `colors.textSecondary`, `colors.textMuted`, `colors.accentPrimary`, `colors.accentFill`, `colors.textOnAccent`, `colors.colorWarning`, `colors.colorOnline`, `colors.colorError`, `colors.tintAccent10`, `colors.tintWarning10`, `colors.tintSuccess10`) — **0 raw hex**.
- Tombol sekunder berlatar terang wajib teks gelap (`colors.textPrimary`); tombol primer/bahaya berteks putih wajib latar `colors.accentFill` / `colors.dangerFill`.
- Target sentuh seluruh tombol, radio row, checkbox, dan baris status minimal **44 × 44 dp**.
- Semua string mobile tersedia penuh di `mobile/src/i18n/locales/id/verification.ts` dan `mobile/src/i18n/locales/en/verification.ts`.
