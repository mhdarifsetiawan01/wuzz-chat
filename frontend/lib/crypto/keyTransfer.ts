/**
 * E2EE Key Transfer Manager (Opsi 2: QR Code Device Migration)
 * Memungkinkan migrasi keypair E2EE antar perangkat secara Zero-Knowledge.
 */

import { apiRequest } from '../api'
import { getOrCreateDeviceId, importAndSaveTransferredKeyPair } from './keyStore'

export interface EncryptedTransferPayload {
  ciphertext: string // Base64
  iv: string         // Base64
  salt: string       // Base64
  v: number
}

// Generate 32-byte (256-bit entropy) session token dalam format Hex string
export function generateTransferSessionToken(): string {
  if (typeof window === 'undefined' || !window.crypto) {
    throw new Error('Web Crypto API tidak didukung di lingkungan ini')
  }
  const bytes = new Uint8Array(32)
  window.crypto.getRandomValues(bytes)
  return Array.from(bytes)
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('')
}

// Derive AES-GCM key menggunakan HKDF-SHA256 (v2, instant <1ms) atau PBKDF2 (v1 fallback)
async function deriveTransferAESKey(
  sessionToken: string,
  salt: Uint8Array,
  version: number = 2
): Promise<CryptoKey> {
  const enc = new TextEncoder()
  const tokenBytes = enc.encode(sessionToken)

  if (version === 1) {
    const baseKey = await window.crypto.subtle.importKey(
      'raw',
      tokenBytes,
      { name: 'PBKDF2' },
      false,
      ['deriveKey']
    )
    return window.crypto.subtle.deriveKey(
      {
        name: 'PBKDF2',
        salt: salt as any,
        iterations: 100000,
        hash: 'SHA-256',
      },
      baseKey,
      { name: 'AES-GCM', length: 256 },
      false,
      ['encrypt', 'decrypt']
    )
  }

  // Version 2 (Default): HKDF-SHA256 (RFC 5869) - Instant (<1ms)
  const baseKey = await window.crypto.subtle.importKey(
    'raw',
    tokenBytes,
    { name: 'HKDF' },
    false,
    ['deriveKey']
  )
  return window.crypto.subtle.deriveKey(
    {
      name: 'HKDF',
      hash: 'SHA-256',
      salt: salt as any,
      info: enc.encode('wuzz-transfer-aes-v1') as any,
    },
    baseKey,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt']
  )
}

// Helper konversi Uint8Array <-> Base64
function uint8ToBase64(bytes: Uint8Array): string {
  let binary = ''
  for (let i = 0; i < bytes.byteLength; i++) {
    binary += String.fromCharCode(bytes[i])
  }
  return btoa(binary)
}

function base64ToUint8(b64: string): Uint8Array {
  const binary = atob(b64)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i)
  }
  return bytes
}

// Enkripsi keypair bundle di device lama sebelum diupload ke server
export async function encryptKeyBundleForTransfer(
  privateKeyJWK: string,
  publicKeyJWK: string,
  sessionToken: string
): Promise<string> {
  if (!privateKeyJWK || !publicKeyJWK || !sessionToken) {
    throw new Error('Data kunci atau session token tidak valid')
  }

  const salt = new Uint8Array(16)
  const iv = new Uint8Array(12)
  window.crypto.getRandomValues(salt)
  window.crypto.getRandomValues(iv)

  const aesKey = await deriveTransferAESKey(sessionToken, salt, 2)

  const payload = JSON.stringify({
    privateKeyJWK,
    publicKeyJWK,
    createdAt: Date.now(),
  })

  const enc = new TextEncoder()
  const ciphertextBuffer = await window.crypto.subtle.encrypt(
    { name: 'AES-GCM', iv: iv as any },
    aesKey,
    enc.encode(payload)
  )

  const result: EncryptedTransferPayload = {
    ciphertext: uint8ToBase64(new Uint8Array(ciphertextBuffer)),
    iv: uint8ToBase64(iv),
    salt: uint8ToBase64(salt),
    v: 2,
  }

  return JSON.stringify(result)
}

// Dekripsi keypair bundle di device baru setelah didownload dari server
export async function decryptKeyBundleFromTransfer(
  encryptedBundleJSON: string,
  sessionToken: string
): Promise<{ privateKeyJWK: string; publicKeyJWK: string }> {
  let payload: EncryptedTransferPayload
  try {
    payload = JSON.parse(encryptedBundleJSON)
  } catch {
    throw new Error('Format bundle terenkripsi tidak valid')
  }

  if (!payload.ciphertext || !payload.iv || !payload.salt) {
    throw new Error('Komponen enkripsi (ciphertext, iv, salt) tidak lengkap')
  }

  const salt = base64ToUint8(payload.salt)
  const iv = base64ToUint8(payload.iv)
  const ciphertext = base64ToUint8(payload.ciphertext)

  const aesKey = await deriveTransferAESKey(sessionToken, salt, payload.v || 1)

  try {
    const decryptedBuffer = await window.crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: iv as any },
      aesKey,
      ciphertext as any
    )

    const dec = new TextDecoder()
    const jsonStr = dec.decode(decryptedBuffer)
    const rawData = JSON.parse(jsonStr)

    if (!rawData.privateKeyJWK || !rawData.publicKeyJWK) {
      throw new Error('Struktur kunci JWK yang didekripsi tidak valid')
    }

    // Verifikasi kecocokan pasangan kunci publik/privat P-256 (LOW-13)
    const privJwk = typeof rawData.privateKeyJWK === 'string' ? JSON.parse(rawData.privateKeyJWK) : rawData.privateKeyJWK
    const pubJwk = typeof rawData.publicKeyJWK === 'string' ? JSON.parse(rawData.publicKeyJWK) : rawData.publicKeyJWK
    if (
      !privJwk ||
      !pubJwk ||
      privJwk.kty !== 'EC' ||
      pubJwk.kty !== 'EC' ||
      privJwk.crv !== 'P-256' ||
      pubJwk.crv !== 'P-256' ||
      !privJwk.d ||
      !privJwk.x ||
      !privJwk.y ||
      privJwk.x !== pubJwk.x ||
      privJwk.y !== pubJwk.y
    ) {
      throw new Error('Pasangan kunci publik dan privat tidak cocok atau bukan kurva P-256')
    }

    return {
      privateKeyJWK: rawData.privateKeyJWK,
      publicKeyJWK: rawData.publicKeyJWK,
    }
  } catch (err) {
    console.error('[KeyTransfer] Gagal mendekripsi bundle:', err)
    throw new Error('Gagal mendekripsi kunci keamanan. Token sesi mungkin salah atau bundle rusak.')
  }
}

// Upload bundle terenkripsi ke server (device lama)
export async function uploadTransferSession(
  sessionToken: string,
  encryptedBundle: string
): Promise<{ expires_in: number }> {
  const res = await apiRequest<{ status: string; expires_in: number; error?: string }>(
    '/api/users/transfer/create',
    {
      method: 'POST',
      body: JSON.stringify({
        session_token: sessionToken,
        encrypted_bundle: encryptedBundle,
      }),
    }
  )

  if (res.error) {
    throw new Error(res.error)
  }

  return { expires_in: res.data?.expires_in || 300 }
}

const HEX_TOKEN_RE = /^[a-fA-F0-9]{16,128}$/

export interface ParsedTransferCode {
  sessionToken: string
  wrappingKey: string
}

/**
 * Pisahkan kode transfer menjadi sessionToken (lookup server) dan wrappingKey (client-only).
 * Kompatibel mundur dengan token tunggal 64-hex legacy (wrappingKey = sessionToken).
 */
export function splitTransferCode(rawData: string): ParsedTransferCode | null {
  if (!rawData || typeof rawData !== 'string') return null
  const clean = rawData.trim()
  if (!clean) return null

  // 1. Format URL: https://.../transfer?token=<sessionToken>#k=<wrappingKey>
  if (clean.includes('token=')) {
    const tokenMatch = clean.match(/[?&]token=([a-fA-F0-9]{16,128})/)
    if (tokenMatch && tokenMatch[1]) {
      const sessionToken = tokenMatch[1].toLowerCase()
      const keyMatch = clean.match(/[#&]k=([a-fA-F0-9]{16,128})/)
      const wrappingKey = keyMatch && keyMatch[1] ? keyMatch[1].toLowerCase() : sessionToken
      return { sessionToken, wrappingKey }
    }
  }

  // 2. Format JSON: {"token":"...","k":"..."}
  if (clean.startsWith('{') && clean.endsWith('}')) {
    try {
      const obj = JSON.parse(clean)
      const token = obj.token || obj.session_token || obj.sessionToken
      const key = obj.k || obj.wrapping_key || obj.wrappingKey || token
      if (
        typeof token === 'string' &&
        typeof key === 'string' &&
        HEX_TOKEN_RE.test(token.trim()) &&
        HEX_TOKEN_RE.test(key.trim())
      ) {
        return {
          sessionToken: token.trim().toLowerCase(),
          wrappingKey: key.trim().toLowerCase(),
        }
      }
    } catch {
      // ignore
    }
  }

  // 3. Format gabungan Zero-Knowledge manual: <sessionToken>.<wrappingKey>
  if (clean.includes('.')) {
    const parts = clean.split('.')
    if (parts.length === 2 && HEX_TOKEN_RE.test(parts[0]) && HEX_TOKEN_RE.test(parts[1])) {
      return {
        sessionToken: parts[0].toLowerCase(),
        wrappingKey: parts[1].toLowerCase(),
      }
    }
  }

  // 4. Legacy single Hex token
  if (HEX_TOKEN_RE.test(clean)) {
    const lower = clean.toLowerCase()
    return { sessionToken: lower, wrappingKey: lower }
  }

  return null
}

export function formatTransferCode(sessionToken: string, wrappingKey?: string): string {
  const s = sessionToken.trim().toLowerCase()
  const k = wrappingKey ? wrappingKey.trim().toLowerCase() : ''
  return k && k !== s ? `${s}.${k}` : s
}

export function buildTransferQRUrl(origin: string, sessionToken: string, wrappingKey: string): string {
  const cleanOrigin = origin.replace(/\/+$/, '')
  return `${cleanOrigin}/transfer?token=${sessionToken.toLowerCase()}#k=${wrappingKey.toLowerCase()}`
}

export function parseTransferQRData(scannedData: string): string | null {
  const parsed = splitTransferCode(scannedData)
  if (!parsed) return null
  return formatTransferCode(parsed.sessionToken, parsed.wrappingKey)
}

// Ambil bundle terenkripsi dari server (device baru) dan selesaikan migrasi (Zero-Knowledge)
export async function consumeAndImportTransfer(
  userId: string,
  rawCode: string
): Promise<{ publicKeyJWK: string }> {
  const parsed = splitTransferCode(rawCode)
  if (!parsed) {
    throw new Error('Format kode transfer tidak valid')
  }
  const deviceId = getOrCreateDeviceId()

  // HANYA kirim sessionToken ke server; wrappingKey tidak pernah meninggalkan perangkat klien
  const res = await apiRequest<{
    status: string
    encrypted_bundle?: string
    error?: string
    code?: string
  }>('/api/users/transfer/consume', {
    method: 'POST',
    body: JSON.stringify({
      session_token: parsed.sessionToken,
      device_id: deviceId,
    }),
  })

  if (res.error) {
    throw new Error(res.error)
  }

  if (!res.data?.encrypted_bundle) {
    throw new Error('Server tidak mengembalikan bundle terenkripsi')
  }

  // Dekripsi bundle lokal menggunakan wrappingKey
  const { privateKeyJWK, publicKeyJWK } = await decryptKeyBundleFromTransfer(
    res.data.encrypted_bundle,
    parsed.wrappingKey
  )

  // Simpan ke IndexedDB & CacheStorage
  await importAndSaveTransferredKeyPair(userId, privateKeyJWK, publicKeyJWK)

  return { publicKeyJWK }
}
