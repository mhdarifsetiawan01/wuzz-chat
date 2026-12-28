/**
 * WuzzChat Mobile - SharedPostCard
 * Kartu postingan feed di dalam bubble chat. Cuplikan berasal dari isi pesan; thumbnail dan
 * status terkini (mis. sudah dihapus) diambil dari GET /api/feed/:id dengan cache in-memory.
 */

import React, { useEffect, useState } from 'react';
import { ActivityIndicator, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Image } from 'expo-image';
import { feedApi } from '../api/feedApi';
import { FeedPost } from '../api/types';
import { useTheme, useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { useI18n } from '../i18n';
import { getBubblePalette } from '../theme/bubblePalette';
import { IconText } from './IconText';
import { spacing } from '../theme/spacing';
import {
  buildYouTubeThumbnailUrl,
  isOfficialPost,
  parseOfficialPostMetadata,
} from '../utils/officialAnnouncement';

type PostState = { status: 'ok'; post: FeedPost } | { status: 'gone' } | { status: 'error' };

const postCache = new Map<string, PostState>();
const inflight = new Map<string, Promise<PostState>>();

function loadPost(postId: string): Promise<PostState> {
  const pending = inflight.get(postId);
  if (pending) return pending;

  const request = feedApi
    .getPost(postId)
    .then((post): PostState => ({ status: 'ok', post }))
    .catch((err: any): PostState => (err?.status === 404 ? { status: 'gone' } : { status: 'error' }))
    .then((state) => {
      // Gagal jaringan tidak di-cache agar bisa dicoba lagi saat kartu dirender ulang
      if (state.status !== 'error') postCache.set(postId, state);
      inflight.delete(postId);
      return state;
    });
  inflight.set(postId, request);
  return request;
}

interface SharedPostCardProps {
  postId: string;
  text: string;
  isSelf?: boolean;
  onPress?: (postId: string, post?: FeedPost) => void;
  /** Tekan lama diteruskan ke bubble (menu aksi pesan); tanpa ini TouchableOpacity menelannya. */
  onLongPress?: () => void;
}

export const SharedPostCard: React.FC<SharedPostCardProps> = ({ postId, text, isSelf = false, onPress, onLongPress }) => {
  const { colors, scheme } = useTheme();
  const { t } = useI18n();
  const bubblePalette = getBubblePalette(scheme);
  const styles = useThemedStyles(makeStyles);
  const [state, setState] = useState<PostState | null>(postCache.get(postId) ?? null);
  const [imageError, setImageError] = useState(false);

  useEffect(() => {
    let mounted = true;
    const cached = postCache.get(postId);
    if (cached) {
      setState(cached);
      return;
    }
    setState(null);
    loadPost(postId).then((result) => {
      if (mounted) setState(result);
    });
    return () => {
      mounted = false;
    };
  }, [postId]);

  const gone = state?.status === 'gone';
  const post = state?.status === 'ok' ? state.post : undefined;
  const official = isOfficialPost(post);
  const officialMeta = official ? parseOfficialPostMetadata(post?.metadata) : null;
  const thumb =
    (officialMeta?.youtubeId ? buildYouTubeThumbnailUrl(officialMeta.youtubeId) : null) ||
    officialMeta?.videoThumbUrl ||
    post?.media_urls?.[0];
  const authorName = official ? t('feed.official.name') : post?.author?.display_name || post?.author?.username;
  // Baris pertama pesan ("📢 Postingan Komunitas oleh @…") sudah diwakili label kartu; buang agar tidak ganda
  const rawSnippet = text.replace(/^📢[^\n]*\n+/, '').trim() || text;
  const snippetText = officialMeta?.title ? `${officialMeta.title} — ${rawSnippet}` : rawSnippet;

  return (
    <TouchableOpacity
      style={[styles.card, isSelf ? styles.cardSelf : styles.cardOther, gone && styles.cardGone]}
      activeOpacity={0.85}
      onPress={() => onPress?.(postId, post)}
      onLongPress={onLongPress}
      delayLongPress={280}
    >
      {thumb && !imageError && !gone ? (
        <Image source={{ uri: thumb }} style={styles.thumbnail} contentFit="cover" onError={() => setImageError(true)} />
      ) : null}

      <View style={styles.body}>
        <View style={styles.headerRow}>
          <IconText icon="megaphone" style={[styles.label, isSelf && styles.labelSelf]} numberOfLines={1}>
            {authorName ? t('feed.sharedCard.postBy', { name: authorName }) : t('feed.sharedCard.communityPost')}
          </IconText>
          {state === null ? <ActivityIndicator size="small" color={isSelf ? bubblePalette.self.textSecondary : colors.accentPrimary} /> : null}
        </View>

        {gone ? (
          <Text style={[styles.goneText, isSelf && styles.textSelf]}>{t('feed.sharedCard.deleted')}</Text>
        ) : (
          <Text style={[styles.snippet, isSelf && styles.textSelf]} numberOfLines={4}>
            {snippetText}
          </Text>
        )}

        {!gone ? (
          <Text style={[styles.cta, isSelf && styles.labelSelf]}>{t('feed.sharedCard.tapToRead')}</Text>
        ) : null}
      </View>
    </TouchableOpacity>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const bubblePalette = getBubblePalette(scheme);
  return StyleSheet.create({
  card: {
    marginTop: spacing.xs,
    marginBottom: spacing.xs,
    borderRadius: 10,
    overflow: 'hidden',
    borderWidth: 1,
    minWidth: 220,
  },
  cardSelf: {
    backgroundColor: bubblePalette.self.card,
    borderColor: bubblePalette.self.cardBorder,
  },
  cardOther: {
    backgroundColor: bubblePalette.other.card,
    borderColor: bubblePalette.other.cardBorder,
  },
  cardGone: {
    opacity: 0.65,
  },
  thumbnail: {
    width: '100%',
    height: 140,
    backgroundColor: 'rgba(0, 0, 0, 0.05)',
  },
  body: {
    padding: spacing.sm,
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: 3,
  },
  label: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.textSecondary,
    flex: 1,
  },
  labelSelf: {
    color: bubblePalette.self.textSecondary,
  },
  snippet: {
    fontSize: 13,
    lineHeight: 18,
    color: colors.textPrimary,
  },
  textSelf: {
    color: bubblePalette.self.text,
  },
  goneText: {
    fontSize: 13,
    fontStyle: 'italic',
    color: colors.textSecondary,
  },
  cta: {
    marginTop: 4,
    fontSize: 11,
    fontWeight: '600',
    color: bubblePalette.other.link,
  },
});
};
