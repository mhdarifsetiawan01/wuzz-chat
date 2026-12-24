// Konfigurasi halaman legal publik (kebijakan privasi, syarat layanan, hapus akun).
// Ubah NEXT_PUBLIC_SUPPORT_EMAIL ke alamat yang benar-benar dipantau sebelum rilis Play Store, lalu rebuild frontend.
export const SUPPORT_EMAIL = process.env.NEXT_PUBLIC_SUPPORT_EMAIL || 'support@semanticdigital.id'

// Tanggal berlaku dokumen; perbarui setiap kali isi kebijakan berubah.
// Ganti penyedia infrastruktur (DB/storage/Redis/VPS), penyedia LLM AI Memory, atau mulai memakai cadangan = perbarui /privacy bagian 4-5 juga.
export const LEGAL_EFFECTIVE_DATE = '23 Desember 2026'
export const LEGAL_EFFECTIVE_DATE_EN = 'December 23, 2026'

export type LegalSlug = 'privacy' | 'terms' | 'child-safety' | 'delete-account'
export type LegalLang = 'id' | 'en'
