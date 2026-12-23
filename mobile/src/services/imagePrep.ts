/**
 * Persiapan gambar sebelum diunggah ke R2:
 * - Resize & kompresi JPEG (memakai `react-native-compressor` yang sudah terpasang; 0 dependency native baru)
 * - Re-encode otomatis menghapus metadata EXIF/GPS (A1 & A4)
 * - Normalisasi nama file tanpa ekstensi (C7)
 * - GIF dilewati agar animasi tetap utuh
 * - Fail-safe ke berkas asli bila kompresor melempar galat
 */

import * as FileSystem from 'expo-file-system/legacy';
import { Image as ImageCompressor } from 'react-native-compressor';
import {
  ImageCompressionOptions,
  ImageUploadProfile,
  normalizeImageFileName,
  replaceExtensionWithJpg,
  resolveImageCompressionOptions,
  shouldSkipImageCompression,
} from '../utils/imagePrepUtils';

export type { ImageUploadProfile, ImageCompressionOptions };
export {
  normalizeImageFileName,
  replaceExtensionWithJpg,
  resolveImageCompressionOptions,
  shouldSkipImageCompression,
};

export interface PreparedImage {
  uri: string;
  fileName: string;
  mimeType: string;
  compressed: boolean;
}

export interface PrepareImageOptions {
  fileName?: string | null;
  mimeType?: string | null;
  profile?: ImageUploadProfile;
  compressor?: (uri: string, options: ImageCompressionOptions) => Promise<string>;
}

/**
 * Mengompresi, menghapus EXIF/GPS, dan menormalkan nama file gambar sebelum upload.
 */
export async function prepareImageForUpload(
  sourceUri: string,
  opts: PrepareImageOptions = {}
): Promise<PreparedImage> {
  const profile: ImageUploadProfile = opts.profile || 'chat';
  const fallbackPrefix = profile === 'feed' ? 'feed' : profile === 'avatar' ? 'avatar' : 'image';
  const cleanMime = (opts.mimeType || 'image/jpeg').split(';')[0].trim().toLowerCase() || 'image/jpeg';
  const normalizedName = normalizeImageFileName(opts.fileName, cleanMime, fallbackPrefix);

  if (!sourceUri || shouldSkipImageCompression(normalizedName, cleanMime)) {
    return {
      uri: sourceUri,
      fileName: normalizedName,
      mimeType: shouldSkipImageCompression(normalizedName, cleanMime) ? 'image/gif' : cleanMime,
      compressed: false,
    };
  }

  const compressOptions = resolveImageCompressionOptions(profile);
  const runCompress =
    opts.compressor || ((uri: string, options: ImageCompressionOptions) => ImageCompressor.compress(uri, options));

  try {
    const outUri = await runCompress(sourceUri, compressOptions);
    if (typeof outUri === 'string' && outUri.trim().length > 0) {
      return {
        uri: outUri,
        fileName: replaceExtensionWithJpg(normalizedName),
        mimeType: 'image/jpeg',
        compressed: outUri !== sourceUri,
      };
    }
  } catch (err) {
    console.warn('[imagePrep] Kompresi gambar gagal, memakai berkas asli:', err);
  }

  return {
    uri: sourceUri,
    fileName: normalizedName,
    mimeType: cleanMime,
    compressed: false,
  };
}

/**
 * Menghapus berkas temporer hasil kompresi (best-effort). Tidak pernah menghapus berkas asli pengguna.
 */
export async function cleanupTempImageUri(originalUri: string, preparedUri: string): Promise<void> {
  if (!preparedUri || preparedUri === originalUri || !preparedUri.startsWith('file://')) {
    return;
  }
  try {
    await FileSystem.deleteAsync(preparedUri, { idempotent: true });
  } catch {
    // Abaikan: file temp OS akan dibersihkan otomatis oleh sistem.
  }
}
