'use client'

import { useEffect, useState } from 'react'
import { AdminIcon } from './AdminIcons'

export type AdminThemePref = 'dark' | 'light'

const THEME_STORAGE_KEY = 'wuzz_admin_theme'

export function useAdminTheme() {
  const [theme, setTheme] = useState<AdminThemePref>('dark')

  useEffect(() => {
    try {
      const saved = localStorage.getItem(THEME_STORAGE_KEY)
      if (saved === 'light' || saved === 'dark') {
        setTheme(saved)
      } else if (window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches) {
        setTheme('light')
      }
    } catch {
      // Abaikan jika storage diblokir browser
    }

    const onStorage = (e: StorageEvent) => {
      if (e.key === THEME_STORAGE_KEY && (e.newValue === 'light' || e.newValue === 'dark')) {
        setTheme(e.newValue)
      }
    }
    window.addEventListener('storage', onStorage)
    return () => window.removeEventListener('storage', onStorage)
  }, [])

  const toggleTheme = () => {
    setTheme((prev) => {
      const next: AdminThemePref = prev === 'dark' ? 'light' : 'dark'
      try {
        localStorage.setItem(THEME_STORAGE_KEY, next)
      } catch {
        // Tetap terapkan tema di sesi saat ini walau storage diblokir
      }
      return next
    })
  }

  return { theme, toggleTheme }
}

export function AdminThemeToggle({
  theme,
  onToggle,
}: {
  theme: AdminThemePref
  onToggle: () => void
}) {
  const isDark = theme === 'dark'
  return (
    <button
      type="button"
      className="adm-icon-btn"
      onClick={onToggle}
      title={isDark ? 'Ganti ke Mode Terang' : 'Ganti ke Mode Gelap'}
      aria-label={isDark ? 'Ganti ke Mode Terang' : 'Ganti ke Mode Gelap'}
    >
      <AdminIcon name={isDark ? 'sun' : 'moon'} size={17} />
    </button>
  )
}
