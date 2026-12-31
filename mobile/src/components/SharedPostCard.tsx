import React from 'react';
import { useFeedPost } from '../hooks/useFeedPost';
import { useAuth } from '../context/AuthContext';
import { getBaseApiUrl } from '../api/config';
import { feedImageSource } from '../utils/feedImage';
import { ActivityIndicator, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Image } from 'expo-image';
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

interface SharedPostCardProps {
  postId: string;
  isSelf?: boolean;
  onPress?: (postId: string) => void;
  /** Tekan lama diteruskan ke bubble (menu aksi pesan); tanpa ini TouchableOpacity menelannya. */
  onLongPress?: () => void;
}

export const SharedPostCard: React.FC<SharedPostCardProps> = ({ postId, isSelf = false, onPress, onLongPress }) => {
  const { colors, scheme } = useTheme();
  const { t } = useI18n();
  const bubblePalette = getBubblePalette(scheme);
  const styles = useThemedStyles(makeStyles);
  const { token } = useAuth();
  const state = useFeedPost(postId);
  const gone = state?.gone;
  const post = state?.post;
  const official = isOfficialPost(post);
  const officialMeta = official ? parseOfficialPostMetadata(post?.metadata) : null;
  const thumb =
    (officialMeta?.youtubeId ? buildYouTubeThumbnailUrl(officialMeta.youtubeId) : null) ||
    officialMeta?.videoThumbUrl ||
    post?.media_urls?.[0];
  const authorName = official ? t('feed.official.name') : post?.author?.display_name || post?.author?.username;
  const snippetText = officialMeta?.title || post?.content || '';
  const source = thumb && (official ? { uri: thumb } : feedImageSource(thumb, getBaseApiUrl(), token));

  return (
    <TouchableOpacity
      style={[styles.card, isSelf ? styles.cardSelf : styles.cardOther, gone && styles.cardGone]}
      activeOpacity={0.85}
      onPress={() => onPress?.(postId)}
      onLongPress={onLongPress}
      delayLongPress={280}
    >
      {source && !gone ? (
        <Image source={source} cachePolicy="none" recyclingKey={thumb} style={styles.thumbnail} contentFit="cover" />
      ) : null}

      <View style={styles.body}>
        <View style={styles.headerRow}>
          <IconText icon="megaphone" style={[styles.label, isSelf && styles.labelSelf]} numberOfLines={1}>
            {authorName ? t('feed.sharedCard.postBy', { name: authorName }) : t('feed.sharedCard.communityPost')}
          </IconText>
          {!state ? <ActivityIndicator size="small" color={isSelf ? bubblePalette.self.textSecondary : colors.accentPrimary} /> : null}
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
