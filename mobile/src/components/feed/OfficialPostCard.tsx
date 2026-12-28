import React, { useMemo } from 'react';
import { Image, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { FeedPost } from '../../api/types';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { VerifiedBadge } from '../VerifiedBadge';
import { IconText } from '../IconText';
import { formatPostTime } from '../../utils/feedTime';
import { safeOpenUrl } from '../../utils/linkUtils';
import { parseOfficialPostMetadata, type OfficialCategory } from '../../utils/officialAnnouncement';
import { RichAnnouncementText } from './RichAnnouncementText';
import { OfficialMediaPlayer } from './OfficialMediaPlayer';
import { useI18n } from '../../i18n';

const OFFICIAL_LOGO = require('../../../assets/icon.png');

interface Props {
  post: FeedPost;
  isActivePlayer: boolean;
  onActivatePlayer: (postId: string) => void;
  onToggleLike: (postId: string) => void;
  onOpenComments: (post: FeedPost) => void;
  onShare: (post: FeedPost) => void;
  onPressImage: (url: string, index: number, allUrls: string[]) => void;
}

const CATEGORY_COLORS: Record<OfficialCategory, { bg: string; text: string }> = {
  release: { bg: 'rgba(14, 165, 233, 0.16)', text: '#38bdf8' },
  event: { bg: 'rgba(139, 92, 246, 0.16)', text: '#a78bfa' },
  maintenance: { bg: 'rgba(245, 158, 11, 0.16)', text: '#fbbf24' },
  info: { bg: 'rgba(16, 185, 129, 0.16)', text: '#34d399' },
};

export const OfficialPostCard: React.FC<Props> = React.memo(
  ({ post, isActivePlayer, onActivatePlayer, onToggleLike, onOpenComments, onShare, onPressImage }) => {
    const { colors } = useTheme();
    const { language, t } = useI18n();
    const styles = useThemedStyles(makeStyles);

    const meta = useMemo(() => parseOfficialPostMetadata(post.metadata), [post.metadata]);
    const catStyle = CATEGORY_COLORS[meta.category] || CATEGORY_COLORS.info;
    const catLabel = t(`feed.official.cat.${meta.category}` as const);

    return (
      <View style={styles.card}>
        {/* Header Persona WuzzChat Official (non-clickable agar tidak membuka profil/DM admin) */}
        <View style={styles.headerRow}>
          <View style={styles.brandLeft}>
            <Image source={OFFICIAL_LOGO} style={styles.logo} />
            <View style={styles.brandMeta}>
              <View style={styles.nameRow}>
                <Text style={styles.brandName}>{t('feed.official.name')}</Text>
                <VerifiedBadge size={15} />
              </View>
              <Text style={styles.subMeta}>
                @wuzzchat • {formatPostTime(post.created_at, Date.now(), language)}
              </Text>
            </View>
          </View>

          <View style={styles.badgesRight}>
            {post.is_pinned && (
              <View style={styles.pinBadge}>
                <Text style={styles.pinBadgeText}>📌 Pin</Text>
              </View>
            )}
            <View style={[styles.catBadge, { backgroundColor: catStyle.bg }]}>
              <Text style={[styles.catBadgeText, { color: catStyle.text }]}>{catLabel}</Text>
            </View>
          </View>
        </View>

        {/* Judul Opsional */}
        {Boolean(meta.title) && <Text style={styles.title}>{meta.title}</Text>}

        {/* Konten Markdown Ringan */}
        <RichAnnouncementText content={post.content} />

        {/* Lampiran Media Dinamis (Gambar / Video MP4 / Embed YouTube) */}
        <OfficialMediaPlayer
          postId={post.id}
          mediaKind={meta.mediaKind}
          mediaUrls={post.media_urls}
          videoUrl={meta.videoUrl}
          videoThumbUrl={meta.videoThumbUrl}
          youtubeId={meta.youtubeId}
          isActivePlayer={isActivePlayer}
          onActivatePlayer={onActivatePlayer}
          onPressImage={onPressImage}
        />

        {/* Tombol CTA Opsional (HTTPS) */}
        {meta.cta && (
          <TouchableOpacity
            style={styles.ctaButton}
            activeOpacity={0.85}
            onPress={() => {
              void safeOpenUrl(meta.cta!.url);
            }}
          >
            <Text style={styles.ctaButtonText}>{meta.cta.label} ↗</Text>
          </TouchableOpacity>
        )}

        {/* Footer Aksi */}
        <View style={styles.footer}>
          <View style={styles.footerLeft}>
            <TouchableOpacity style={styles.actionBtn} onPress={() => onToggleLike(post.id)} activeOpacity={0.7}>
              <IconText style={styles.actionIcon}>{post.is_liked ? '❤️' : '🤍'}</IconText>
              <Text style={[styles.actionText, post.is_liked && { color: '#ef4444', fontWeight: '700' }]}>
                {post.likes_count}
              </Text>
            </TouchableOpacity>

            {meta.commentsEnabled ? (
              <TouchableOpacity style={styles.actionBtn} onPress={() => onOpenComments(post)} activeOpacity={0.7}>
                <IconText style={styles.actionIcon}>💬</IconText>
                <Text style={styles.actionText}>{post.comments_count}</Text>
              </TouchableOpacity>
            ) : (
              <View style={styles.lockedBadge}>
                <Text style={styles.lockedBadgeText}>🔒 {t('feed.official.commentsDisabled')}</Text>
              </View>
            )}
          </View>

          <TouchableOpacity style={styles.actionBtn} onPress={() => onShare(post)} activeOpacity={0.7}>
            <IconText style={styles.actionIcon}>↗️</IconText>
            <Text style={styles.actionText}>{t('feed.shareToChat')}</Text>
          </TouchableOpacity>
        </View>
      </View>
    );
  },
);

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    card: {
      backgroundColor: colors.bgCard,
      borderRadius: radius.xl,
      padding: spacing.md,
      marginBottom: spacing.md,
      borderWidth: 1,
      borderColor: colors.borderSubtle,
      gap: spacing.sm,
    },
    headerRow: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      justifyContent: 'space-between',
      gap: spacing.sm,
    },
    brandLeft: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
      flex: 1,
    },
    logo: {
      width: 40,
      height: 40,
      borderRadius: 20,
      backgroundColor: colors.accentPrimary,
    },
    brandMeta: {
      flex: 1,
    },
    nameRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
    },
    brandName: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    subMeta: {
      fontSize: 12,
      color: colors.textSecondary,
      marginTop: 1,
    },
    badgesRight: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
    },
    pinBadge: {
      backgroundColor: 'rgba(245, 158, 11, 0.16)',
      borderRadius: radius.full,
      paddingHorizontal: 8,
      paddingVertical: 3,
    },
    pinBadgeText: {
      fontSize: 11,
      fontWeight: '700',
      color: '#fbbf24',
    },
    catBadge: {
      borderRadius: radius.full,
      paddingHorizontal: 9,
      paddingVertical: 3,
    },
    catBadgeText: {
      fontSize: 11,
      fontWeight: '700',
    },
    title: {
      fontSize: 16.5,
      fontWeight: '800',
      color: colors.textPrimary,
      lineHeight: 22,
    },
    ctaButton: {
      backgroundColor: colors.accentPrimary,
      borderRadius: radius.lg,
      paddingVertical: 11,
      paddingHorizontal: spacing.md,
      alignItems: 'center',
      justifyContent: 'center',
      marginTop: spacing.xs,
    },
    ctaButtonText: {
      color: colors.textOnAccent,
      fontSize: 14,
      fontWeight: '700',
    },
    footer: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      borderTopWidth: 1,
      borderTopColor: colors.borderSubtle,
      paddingTop: spacing.sm,
      marginTop: 2,
    },
    footerLeft: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.md,
    },
    actionBtn: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 5,
      paddingVertical: 4,
      paddingHorizontal: 4,
    },
    actionIcon: {
      fontSize: 15,
    },
    actionText: {
      fontSize: 13,
      color: colors.textSecondary,
      fontWeight: '600',
    },
    lockedBadge: {
      backgroundColor: colors.bgElevated,
      borderRadius: radius.md,
      paddingHorizontal: spacing.sm,
      paddingVertical: 4,
    },
    lockedBadgeText: {
      fontSize: 11.5,
      color: colors.textSecondary,
      fontWeight: '600',
    },
  });
