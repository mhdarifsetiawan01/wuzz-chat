import { getCurrentLanguage, translate, type TranslationKey } from './translate';
import type { ResolvedLanguage } from './types';
import { parseLiveRecapCard, type LiveRecapCardData } from '../utils/liveSession';

const DELETED_BY_ADMIN_RAW = '🚫 Pesan ini dihapus oleh Admin';
const DELETED_GENERIC_RAW = '🚫 Pesan ini telah dihapus';

const conversationMediaPreviews = new Map<string, TranslationKey>([
  ['📷 Foto', 'chats.item.photo'],
  ['🎙️ Pesan Suara', 'chats.item.voiceMessage'],
  ['🎥 Video', 'chats.item.video'],
  ['📎 Berkas', 'chats.item.file'],
]);

// Respons daftar percakapan lama mengirim label media sebagai string tanpa tipe media.
export function localizeConversationPreview(raw: string, lang: ResolvedLanguage): string {
  const mediaKey = conversationMediaPreviews.get(raw);
  return mediaKey ? translate(lang, mediaKey) : localizeServerMessage(raw, lang);
}

const groupSystemMessages = new Map<string, TranslationKey>([
  ['Topik forum telah berakhir.', 'chat.system.forumEnded'],
  ['Topik forum telah berakhir dan memori AI sedang diproses.', 'chat.system.forumEndedMemoryQueued'],
  ['Topik forum telah berakhir. Memori AI tidak dibuat karena kuota bulan ini sudah habis.', 'chat.system.forumEndedMemoryQuota'],
  ['🧠 Memori grup baru telah divalidasi dan ditambahkan ke arsip!', 'chat.system.memoryApproved'],
  ['Anggota dikeluarkan otomatis karena pembayaran Star dibatalkan.', 'chat.system.paymentMemberRemoved'],
]);

const groupSystemTemplates: ReadonlyArray<readonly [RegExp, TranslationKey]> = [
  [/^(?<actor>.+?) melepas bisukan (?<target>.+)\.$/, 'chat.system.unmuted'],
  [/^(?<actor>.+) bergabung ke grup\.$/, 'chat.system.groupJoined'],
  [/^(?<actor>.+) bergabung ke topik forum\.$/, 'chat.system.forumJoined'],
  [/^(?<actor>.+) bergabung lewat tautan undangan\.$/, 'chat.system.inviteJoined'],
  [/^(?<actor>.+?) menambahkan (?<target>.+) ke grup\.$/, 'chat.system.memberAdded'],
  [/^(?<actor>.+) keluar dari grup\.$/, 'chat.system.groupLeft'],
  [/^(?<actor>.+?) mengeluarkan (?<target>.+) dari grup\.$/, 'chat.system.memberRemoved'],
  [/^(?<actor>.+?) mengubah role (?<target>.+) menjadi (?<role>admin|member|creator)\.$/, 'chat.system.roleUpdated'],
  [/^(?<actor>.+) memperbarui info grup\.$/, 'chat.system.infoUpdated'],
  [/^(?<actor>.+) mengubah foto grup\.$/, 'chat.system.avatarUpdated'],
  [/^(?<actor>.+) menghapus foto grup\.$/, 'chat.system.avatarRemoved'],
  [/^(?<actor>.+?) membuat topik baru: (?<title>.+)$/, 'chat.system.forumCreated'],
  [/^(?<actor>.+?) memperpanjang topik (?<title>.+) selama 1 hari\.$/, 'chat.system.forumExtendedOneDay'],
  [/^(?<actor>.+?) memperpanjang topik (?<title>.+) selama (?<count>[23]) hari\.$/, 'chat.system.forumExtended'],
];

const muteDurations = new Map<string, readonly [TranslationKey, number?]>([
  ['15 menit', ['chat.system.durationMinutes', 15]],
  ['1 jam', ['chat.system.durationHour']],
  ['24 jam', ['chat.system.durationHours', 24]],
  ['7 hari', ['chat.system.durationDays', 7]],
  ['permanen', ['chat.system.durationPermanent']],
]);

export function localizeLiveRecapDetails(recap: LiveRecapCardData, lang: ResolvedLanguage): LiveRecapCardData {
  const duration = /^Durasi (\d+:\d{2})$/.exec(recap.durationText)?.[1];
  const viewers = /^Puncak (\d+) penonton$/.exec(recap.peakViewersText)?.[1];
  return {
    ...recap,
    durationText: duration ? translate(lang, 'chat.system.liveRecapDuration', { duration }) : recap.durationText,
    peakViewersText: viewers ? translate(lang, 'chat.system.liveRecapViewers', { count: viewers }) : recap.peakViewersText,
  };
}

/** Panggil hanya untuk pesan yang sudah dikenali sebagai pesan sistem. */
export function localizeGroupSystemMessage(raw: string, lang: ResolvedLanguage): string {
  if (lang === 'id') return raw;

  const exactKey = groupSystemMessages.get(raw);
  if (exactKey) return translate(lang, exactKey);

  const recap = parseLiveRecapCard(raw);
  if (recap) {
    const { title, durationText, peakViewersText, starsText } = localizeLiveRecapDetails(recap, lang);
    return [translate(lang, 'chat.system.liveRecapTitle', { title }), durationText, peakViewersText, starsText]
      .filter(Boolean).join(' · ');
  }

  const mute = /^(?<actor>.+?) membisukan (?<target>.+) \((?<duration>[^()]+)\)\.$/.exec(raw)?.groups;
  const duration = mute && muteDurations.get(mute.duration);
  if (mute && duration) {
    const [key, count] = duration;
    return translate(lang, 'chat.system.muted', {
      actor: mute.actor,
      target: mute.target,
      duration: translate(lang, key, count === undefined ? undefined : { count }),
    });
  }

  for (const [pattern, key] of groupSystemTemplates) {
    const groups = pattern.exec(raw)?.groups;
    if (groups) return translate(lang, key, groups);
  }

  return raw;
}

/**
 * Menerjemahkan pesan sistem/tombstone yang dikirim oleh backend (dalam Bahasa Indonesia)
 * ke bahasa aktif di klien tanpa memerlukan perubahan protokol backend.
 */
export function localizeServerMessage(
  raw: string | null | undefined,
  lang: ResolvedLanguage = getCurrentLanguage()
): string {
  if (!raw) return '';
  const trimmed = raw.trim();

  if (trimmed === DELETED_BY_ADMIN_RAW || trimmed.startsWith(DELETED_BY_ADMIN_RAW)) {
    return `🚫 ${translate(lang, 'chat.bubble.deletedByAdmin')}`;
  }
  if (trimmed === DELETED_GENERIC_RAW || trimmed.startsWith(DELETED_GENERIC_RAW)) {
    return `🚫 ${translate(lang, 'chat.bubble.deleted')}`;
  }

  return raw;
}

/**
 * Menerjemahkan kode error moderasi grup dari WebSocket backend (`group_moderation.go`)
 * ke pesan user-facing dalam bahasa aktif.
 */
export function localizeModerationError(
  code: string | null | undefined,
  fallbackMessage?: string | null,
  retryAfterSec?: number,
  lang: ResolvedLanguage = getCurrentLanguage()
): string {
  switch (code) {
    case 'GROUP_MEMBER_MUTED':
      return translate(lang, 'chat.screen.mutedError');
    case 'GROUP_SEND_DISABLED':
      return translate(lang, 'chat.screen.sendDisabledError');
    case 'GROUP_MEDIA_DISABLED':
      return translate(lang, 'chat.screen.mediaDisabledError');
    case 'GROUP_LINKS_DISABLED':
      return translate(lang, 'chat.screen.linksDisabledError');
    case 'GROUP_SLOW_MODE_ACTIVE':
      return translate(lang, 'chat.screen.slowModeWait', {
        seconds: Math.max(1, Math.ceil(retryAfterSec ?? 1)),
      });
    default:
      return fallbackMessage || translate(lang, 'common.error.unknown');
  }
}
