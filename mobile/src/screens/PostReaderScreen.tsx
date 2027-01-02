/**
 * WuzzChat Mobile UI — PostReaderScreen (Mode Baca)
 * Layar penuh untuk membaca postingan feed: teks penuh (bisa diseleksi), tautan aktif,
 * pratinjau link, media dengan zoom, serta aksi suka / komentar / bagikan.
 * Data diambil dari FeedContext agar jumlah suka & komentar tetap sinkron dengan linimasa.
 */

import React, { useMemo, useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useFeedPost } from '../hooks/useFeedPost';
import { Avatar } from '../components/Avatar';
import { LinkifiedText } from '../components/LinkifiedText';
import { LinkPreviewCard } from '../components/LinkPreviewCard';
import { MediaViewerModal } from '../components/MediaViewerModal';
import { PostCommentsModal } from '../components/PostCommentsModal';
import { PostMedia } from '../components/PostMedia';
import { SharePostToChatModal } from '../components/SharePostToChatModal';
import { useAuth, useFeed } from '../context';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';
import { IconText } from '../components/IconText';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { Icon } from '../components/Icon';
import { RichAnnouncementText } from '../components/feed/RichAnnouncementText';
import { OfficialMediaPlayer } from '../components/feed/OfficialMediaPlayer';
import { isOfficialPost, parseOfficialPostMetadata } from '../utils/officialAnnouncement';
import { safeOpenUrl } from '../utils/linkUtils';
import { formatPostTime } from '../utils/feedTime';
import { extractFirstUrl } from '../utils/linkUtils';
import { showAlert } from '../services/dialog';
import { useI18n } from '../i18n';

export interface PostReaderScreenProps {
  postId: string;
  onBack: () => void;
  onOpenProfile: (userId: string) => void;
}

export const PostReaderScreen: React.FC<PostReaderScreenProps> = ({ postId, onBack, onOpenProfile }) => {
  const styles = useThemedStyles(makeStyles);
  const { language, t } = useI18n();
  const insets = useSafeAreaInsets();
  const { user, token } = useAuth();
  const { postChanges, toggleLike, deletePost } = useFeed();

  const detail = useFeedPost(postId);
  const change = postChanges.get(postId);
  const post = detail?.post && change?.patch === null ? undefined
    : detail?.post && change?.patch && change.at >= detail.requestedAt ? { ...detail.post, ...change.patch }
    : detail?.post;

  const [commentsOpen, setCommentsOpen] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [viewerState, setViewerState] = useState<{ urls: string[]; index: number } | null>(null);
  const [playerActive, setPlayerActive] = useState(false);

  React.useLayoutEffect(() => {
    setCommentsOpen(false);
    setShareOpen(false);
    setViewerState(null);
    setPlayerActive(false);
  }, [postId, detail?.scope]);

  const official = isOfficialPost(post);
  const officialMeta = useMemo(
    () => (post && official ? parseOfficialPostMetadata(post.metadata) : null),
    [post, official]
  );

  const previewUrl = useMemo(() => (post && !official ? extractFirstUrl(post.content) : null), [post?.content, official]);

  if (!post) {
    return (
      <View style={[styles.container, { paddingTop: insets.top }]}>
        <Header onBack={onBack} />
        <View style={styles.missing}>
          {detail ? <Text style={styles.missingText}>{t('feed.reader.missing')}</Text> : <ActivityIndicator />}
        </View>
      </View>
    );
  }

  const authorName = official ? t('feed.official.name') : post.author?.display_name || post.author?.username || 'Pengguna';
  const authorId = official ? undefined : post.author?.id || post.user_id;
  const canModerate =
    Boolean(user) &&
    (post.author?.id === user!.id ||
      post.user_id === user!.id ||
      user!.system_role === 'wuzz_admin' ||
      user!.system_role === 'wuzz_moderator');

  const handleDelete = () => {
    showAlert(t('feed.deletePostTitle'), t('feed.deletePostBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('common.delete'),
        style: 'destructive',
        onPress: async () => {
          try {
            if (await deletePost(post.id)) onBack();
          } catch (err) {
            console.warn('[PostReader] Delete error:', err);
          }
        },
      },
    ]);
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top }]}>
      <Header onBack={onBack} onDelete={canModerate ? handleDelete : undefined} />

      <ScrollView
        contentContainerStyle={[styles.content, { paddingBottom: insets.bottom + 24 }]}
        showsVerticalScrollIndicator={false}
      >
        <TouchableOpacity style={styles.authorRow} accessibilityRole={official ? undefined : 'button'}
          accessibilityLabel={authorName} disabled={!authorId}
          onPress={authorId ? () => onOpenProfile(authorId) : undefined}>
          <Avatar name={authorName} avatarUrl={official ? undefined : post.author?.avatar_url} size={48} shape="circle" />
          <View style={styles.authorInfo}>
            <View style={styles.authorNameRow}>
              <Text style={[styles.authorName, styles.authorNameText]} numberOfLines={1}>
                {authorName}
              </Text>
              {official || post.author?.is_verified ? <VerifiedBadge size={16} style={styles.authorBadge} /> : null}
            </View>
            <Text style={styles.meta}>
              {official ? '@wuzzchat • ' : post.author?.role ? `${post.author.role} • ` : ''}
              {formatPostTime(post.created_at, Date.now(), language)}
            </Text>
          </View>
        </TouchableOpacity>

        {official && officialMeta ? (
          <>
            {Boolean(officialMeta.title) && (
              <Text style={[styles.body, { fontSize: 18, fontWeight: '800', marginBottom: 8 }]}>
                {officialMeta.title}
              </Text>
            )}
            <RichAnnouncementText content={post.content} expandAll />
            <OfficialMediaPlayer
              postId={post.id}
              mediaKind={officialMeta.mediaKind}
              mediaUrls={post.media_urls}
              videoUrl={officialMeta.videoUrl}
              videoThumbUrl={officialMeta.videoThumbUrl}
              youtubeId={officialMeta.youtubeId}
              isActivePlayer={playerActive}
              onActivatePlayer={() => setPlayerActive(true)}
              onPressImage={(url, index, allUrls) =>
                setViewerState({ urls: allUrls.length > 0 ? allUrls : [url], index })
              }
            />
            {officialMeta.cta && (
              <TouchableOpacity
                style={{
                  marginTop: 12,
                  backgroundColor: '#0ea5e9',
                  borderRadius: 12,
                  paddingVertical: 12,
                  alignItems: 'center',
                }}
                activeOpacity={0.85}
                onPress={() => {
                  void safeOpenUrl(officialMeta.cta!.url);
                }}
              >
                <Text style={{ color: '#ffffff', fontWeight: '700', fontSize: 14 }}>
                  {officialMeta.cta.label} ↗
                </Text>
              </TouchableOpacity>
            )}
          </>
        ) : (
          <>
            <LinkifiedText text={post.content} style={styles.body} selectable />

            {previewUrl ? <LinkPreviewCard key={previewUrl} url={previewUrl} personalFeed /> : null}

            <PostMedia
              urls={post.media_urls}
              large
              onPressImage={(url, index, allUrls) =>
                setViewerState({ urls: allUrls.length > 0 ? allUrls : [url], index })
              }
            />
          </>
        )}

        <View style={styles.actions}>
          <TouchableOpacity style={styles.actionBtn} onPress={() => toggleLike(post.id)} activeOpacity={0.7}>
            <IconText style={styles.actionIcon}>{post.is_liked ? '❤️' : '🤍'}</IconText>
            <Text style={[styles.actionCount, post.is_liked && styles.liked]}>{post.likes_count}</Text>
          </TouchableOpacity>
          {official && officialMeta && !officialMeta.commentsEnabled ? (
            <View style={styles.actionBtn}>
              <Text style={styles.actionCount}>🔒 {t('feed.official.commentsDisabled')}</Text>
            </View>
          ) : (
            <TouchableOpacity style={styles.actionBtn} onPress={() => setCommentsOpen(true)} activeOpacity={0.7}>
              <IconText style={styles.actionIcon}>💬</IconText>
              <Text style={styles.actionCount}>{t('feed.reader.commentsCount', { count: post.comments_count })}</Text>
            </TouchableOpacity>
          )}
          <TouchableOpacity style={styles.shareBtn} onPress={() => setShareOpen(true)} activeOpacity={0.7}>
            <IconText style={styles.shareText}>{t('feed.reader.shareBtn')}</IconText>
          </TouchableOpacity>
        </View>
      </ScrollView>

      <MediaViewerModal
        feedToken={official ? undefined : token}
        visible={Boolean(viewerState)}
        mediaUrl={viewerState ? viewerState.urls[viewerState.index] ?? null : null}
        mediaUrls={viewerState?.urls}
        initialIndex={viewerState?.index ?? 0}
        senderName={authorName}
        timestamp={post.created_at}
        onClose={() => setViewerState(null)}
      />
      <PostCommentsModal visible={commentsOpen} post={post} onClose={() => setCommentsOpen(false)} />
      <SharePostToChatModal visible={shareOpen} post={post} onClose={() => setShareOpen(false)} />
    </View>
  );
};

const Header: React.FC<{ onBack: () => void; onDelete?: () => void }> = ({ onBack, onDelete }) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  return (
    <View style={styles.header}>
      <TouchableOpacity onPress={onBack} hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }} accessibilityLabel="Kembali">
        <Icon name="back" size={24} color={colors.textPrimary} />
      </TouchableOpacity>
      <Text style={styles.headerTitle}>Postingan</Text>
      {onDelete ? (
        <TouchableOpacity onPress={onDelete} hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }} accessibilityLabel="Hapus postingan">
          <IconText style={styles.trash}>🗑️</IconText>
        </TouchableOpacity>
      ) : (
        <View style={styles.headerSpacer} />
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  container: { flex: 1, backgroundColor: colors.bgSurface },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 16,
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderDefault,
  },
  back: { fontSize: 24, color: colors.textPrimary },
  headerTitle: { fontSize: 16, fontWeight: '700', color: colors.textPrimary },
  trash: { fontSize: 18 },
  headerSpacer: { width: 24 },
  content: { paddingHorizontal: 20, paddingTop: 16 },
  authorRow: { flexDirection: 'row', alignItems: 'center', marginBottom: 16 },
  authorInfo: { marginLeft: 12, flex: 1 },
  authorName: { fontSize: 16, fontWeight: '700', color: colors.textPrimary },
  authorNameRow: { flexDirection: 'row', alignItems: 'center' },
  authorNameText: { flexShrink: 1 },
  authorBadge: { marginLeft: 6 },
  meta: { fontSize: 12, color: colors.textSecondary, marginTop: 2 },
  body: { fontSize: 17, lineHeight: 27, color: colors.textPrimary, marginBottom: 16 },
  actions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 20,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.borderDefault,
    paddingTop: 14,
    marginTop: 4,
  },
  actionBtn: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  actionIcon: { fontSize: 17 },
  actionCount: { fontSize: 13, fontWeight: '600', color: colors.textSecondary },
  liked: { color: colors.colorError },
  shareBtn: {
    marginLeft: 'auto',
    backgroundColor: colors.bgBase,
    paddingHorizontal: 12,
    paddingVertical: 6,
    borderRadius: 12,
  },
  shareText: { fontSize: 12.5, fontWeight: '600', color: colors.accentPrimary },
  missing: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 30 },
  missingText: { fontSize: 14, color: colors.textSecondary, textAlign: 'center' },
});
