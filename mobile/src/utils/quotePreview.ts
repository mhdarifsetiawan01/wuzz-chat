/**
 * Ringkasan satu baris untuk kutipan balasan (banner di input bar, isi `reply_to`, dan kotak
 * kutipan di bubble). Satu sumber supaya media dan postingan terbagi tidak tampil sebagai
 * teks mentah (termasuk penanda `wuzzchat://post/<id>`).
 */

import { parseSharedPost } from './feedShare';
import { localizeConversationPreview } from '../i18n/serverMessages';
import { translate } from '../i18n/translate';
import type { ResolvedLanguage } from '../i18n/types';

interface QuoteSource {
  media_type?: string | null;
  media_url?: string | null;
  content?: string | null;
}

export function quotePreviewText(
  source: QuoteSource,
  language: ResolvedLanguage = 'id',
  emptyLabel: 'chat.quote.message' | 'chat.pinned.defaultSnippet' = 'chat.quote.message',
): string {
  if (source.media_type === 'audio') return translate(language, 'chats.item.voiceMessage');
  if (source.media_type === 'video') return translate(language, 'chats.item.video');
  if (source.media_type === 'file') return translate(language, 'chats.item.file');
  if (source.media_type === 'image' || source.media_url) return translate(language, 'chats.item.photo');
  if (parseSharedPost(source.content)) return translate(language, 'chats.item.communityPost');
  return source.content || translate(language, emptyLabel);
}

// Riwayat balasan lama dapat menyimpan teks ringkasan tanpa metadata sumber.
export function storedQuotePreviewText(source: QuoteSource, language: ResolvedLanguage): string {
  let { content } = source;
  if (content === '📢 Postingan Komunitas') {
    content = translate(language, 'chats.item.communityPost');
  } else if (content === '🔒 Pesan terenkripsi') {
    content = translate(language, 'chats.item.encryptedMessage');
  } else if (content) {
    content = localizeConversationPreview(content, language);
  }
  return quotePreviewText({ ...source, content }, language);
}
