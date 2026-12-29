# Decision Log — Home Screen Redesign (Mockup Fidelity)

| ID | Tanggal | Keputusan | Alasan Teknis & Branding |
| :--- | :--- | :--- | :--- |
| **DEC-HM01** | 30-12-2026 | Pindahkan akses cepat **Forum** ke pojok kanan atas Header (`ForumBubble placement="header"`) dan sisakan **1 FAB utama (Chat Baru)** dengan ikon vektor `edit` di kanan bawah. | Menghilangkan tumpukan 2 bola FAB biru yang menutupi teks jam di sisi kanan daftar chat, sesuai mockup Light & Dark Mode. |
| **DEC-HM02** | 30-12-2026 | Ganti blok `KONTAK FAVORIT` statis menjadi **Tray Horizontal Aktif & Favorit** (`buildHomeTrayItems`) yang otomatis tersembunyi ketika kosong. | Menghilangkan ~85dp ruang mati teks instruksi ketika user belum punya favorit, sekaligus menonjolkan grup yang sedang live Meeting/Podcast secara instan. |
| **DEC-HM03** | 30-12-2026 | Pindahkan **Unread Badge** ke kanan bawah `ChatListItem`, gunakan **indented hairline divider** (`left: 86`), hapus kotak tag `[Grup]` berulang, dan tambah pill sesi aktif (`🎧 N` / `🎙️ N`). | Membuat avatar 100% bersih tanpa tabrakan badge, judul grup lebih lega, dan seluruh daftar chat mudah dipindai sekelas Telegram/iOS. |
| **DEC-HM04** | 30-12-2026 | Naikkan opasitas kapsul `AuroraTabBar` ke `0.96` dan tambahkan **SVG bottom fade scrim** (`pointerEvents="none"`) di balik kapsul menuju tepi bawah layar. | Mengatasi temuan langsung di screenshot `RMX3506` (teks daftar chat tembus ke belakang label tab dan bertabrakan dengan tombol navigasi Android `< □ ≡`) sambil tetap mempertahankan gaya kapsul melayang transparan Telegram. |
