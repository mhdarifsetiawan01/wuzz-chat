/**
 * Utilitas murni untuk persiapan upload gambar (tanpa dependency native agar dapat diuji langsung di Node).
 */

export type ImageUploadProfile = 'feed' | 'chat' | 'avatar';

export interface ImageCompressionOptions {
  compressionMethod: 'manual';
  maxWidth: number;
  maxHeight: number;
  quality: number;
  output: 'jpg';
}

const VALID_IMAGE_EXTS = new Set(['.jpg', '.jpeg', '.png', '.webp', '.gif', '.heic', '.heif']);

const MIME_TO_EXT: Record<string, string> = {
  'image/jpeg': '.jpg',
  'image/jpg': '.jpg',
  'image/png': '.png',
  'image/webp': '.webp',
  'image/gif': '.gif',
  'image/heic': '.heic',
  'image/heif': '.heif',
};

function getExt(name: string): string {
  const dot = name.lastIndexOf('.');
  if (dot <= 0 || dot === name.length - 1) return '';
  return name.slice(dot).toLowerCase();
}

/**
 * Normalisasi nama file gambar: bersihkan karakter tidak aman & pastikan selalu memiliki ekstensi gambar valid.
 * Menutup kasus nama file tanpa ekstensi yang sebelumnya ditolak oleh `?purpose=feed`.
 */
export function normalizeImageFileName(
  fileName?: string | null,
  mimeType?: string | null,
  fallbackPrefix = 'image'
): string {
  const raw = (fileName || '').trim();
  const baseSafe = raw
    .replace(/[/\\]+/g, '_')
    .replace(/[^\w.-]+/g, '_')
    .replace(/\.{2,}/g, '.')
    .replace(/^\.+|\.+$/g, '');

  const normalizedMime = (mimeType || '').split(';')[0].trim().toLowerCase();
  const fallbackExt = MIME_TO_EXT[normalizedMime] || '.jpg';

  if (!baseSafe) {
    return `${fallbackPrefix}_${Date.now()}${fallbackExt}`;
  }

  const ext = getExt(baseSafe);
  if (VALID_IMAGE_EXTS.has(ext)) {
    return baseSafe;
  }

  // Hapus ekstensi tidak valid di ujung bila ada? Tidak — cukup tambahkan ekstensi valid agar nama asli terjaga.
  return `${baseSafe}${fallbackExt}`;
}

/**
 * Mengubah ekstensi nama file gambar ke `.jpg` setelah re-encode JPEG oleh kompresor.
 */
export function replaceExtensionWithJpg(fileName: string): string {
  const trimmed = (fileName || '').trim();
  if (!trimmed) return `image_${Date.now()}.jpg`;
  const dot = trimmed.lastIndexOf('.');
  if (dot > 0) {
    return `${trimmed.slice(0, dot)}.jpg`;
  }
  return `${trimmed}.jpg`;
}

/**
 * GIF dilewati dari kompresi JPEG agar animasi tidak hilang/pecah menjadi frame statis.
 */
export function shouldSkipImageCompression(
  fileName?: string | null,
  mimeType?: string | null
): boolean {
  const normalizedMime = (mimeType || '').split(';')[0].trim().toLowerCase();
  if (normalizedMime === 'image/gif') return true;
  if (fileName && getExt(fileName.trim()) === '.gif') return true;
  return false;
}

/**
 * Parameter kompresi standar per profil upload.
 * Re-encode JPEG otomatis menghapus metadata EXIF/GPS (menutup A1 & A4 sekaligus).
 */
export function resolveImageCompressionOptions(
  profile: ImageUploadProfile = 'chat'
): ImageCompressionOptions {
  if (profile === 'avatar') {
    return {
      compressionMethod: 'manual',
      maxWidth: 640,
      maxHeight: 640,
      quality: 0.82,
      output: 'jpg',
    };
  }
  return {
    compressionMethod: 'manual',
    maxWidth: 1600,
    maxHeight: 1600,
    quality: 0.8,
    output: 'jpg',
  };
}
