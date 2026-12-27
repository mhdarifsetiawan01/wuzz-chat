import { mediaApi } from '../api/media';
import { cleanupTempImageUri, prepareImageForUpload } from './imagePrep';

export async function uploadGroupAvatarImage(sourceUri: string): Promise<string> {
  const trimmed = (sourceUri || '').trim();
  if (!trimmed) {
    throw new Error('URI foto grup tidak valid.');
  }
  let preparedUri = trimmed;
  try {
    const prepared = await prepareImageForUpload(trimmed, {
      fileName: `group_avatar_${Date.now()}.jpg`,
      mimeType: 'image/jpeg',
      profile: 'avatar',
    });
    preparedUri = prepared.uri;
    const uploadRes = await mediaApi.uploadMedia(
      prepared.uri,
      prepared.fileName,
      prepared.mimeType,
      undefined,
      'avatar'
    );
    if (!uploadRes?.url) {
      throw new Error('Gagal mendapatkan URL foto grup.');
    }
    return uploadRes.url;
  } finally {
    await cleanupTempImageUri(trimmed, preparedUri);
  }
}
