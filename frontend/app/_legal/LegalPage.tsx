import Link from 'next/link'
import {
  LEGAL_EFFECTIVE_DATE,
  LEGAL_EFFECTIVE_DATE_EN,
  type LegalLang,
  type LegalSlug,
} from '@/lib/legal'

interface LegalPageProps {
  title: string
  slug: LegalSlug
  lang?: LegalLang
  children: React.ReactNode
}

// Kerangka halaman dokumen legal (server component, tanpa sesi/API) yang bisa dibuka tanpa login.
export default function LegalPage({ title, slug, lang = 'id', children }: LegalPageProps) {
  const isEn = lang === 'en'
  const prefix = isEn ? '/en' : ''
  const effectiveLabel = isEn
    ? `Effective since ${LEGAL_EFFECTIVE_DATE_EN}`
    : `Berlaku sejak ${LEGAL_EFFECTIVE_DATE}`

  return (
    <main className="legal-page" lang={lang}>
      <article className="legal-card">
        <div className="legal-header">
          <div className="legal-top-row">
            <Link href="/" className="legal-brand">WuzzChat</Link>
            <nav
              className="legal-lang-switch"
              aria-label={isEn ? 'Language' : 'Bahasa'}
            >
              <Link
                href={`/${slug}`}
                aria-current={!isEn ? 'page' : undefined}
                className={!isEn ? 'legal-lang-active' : undefined}
              >
                ID
              </Link>
              <span className="legal-lang-sep" aria-hidden="true">|</span>
              <Link
                href={`/en/${slug}`}
                aria-current={isEn ? 'page' : undefined}
                className={isEn ? 'legal-lang-active' : undefined}
              >
                EN
              </Link>
            </nav>
          </div>
          <h1>{title}</h1>
          <p className="legal-meta">{effectiveLabel}</p>
        </div>
        <div className="legal-body">{children}</div>
        <nav className="legal-footer" aria-label={isEn ? 'Legal documents' : 'Dokumen legal'}>
          <Link href={`${prefix}/privacy`}>{isEn ? 'Privacy Policy' : 'Kebijakan Privasi'}</Link>
          <Link href={`${prefix}/terms`}>{isEn ? 'Terms of Service' : 'Syarat Layanan'}</Link>
          <Link href={`${prefix}/child-safety`}>{isEn ? 'Child Safety' : 'Keselamatan Anak'}</Link>
          <Link href={`${prefix}/delete-account`}>{isEn ? 'Delete Account' : 'Hapus Akun'}</Link>
        </nav>
      </article>
    </main>
  )
}
