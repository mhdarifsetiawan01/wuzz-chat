/**
 * WuzzChat Mobile UI — FeedScreen
 * Milestone M-Mobile-9.3: Real Production Community Social Feed
 * 
 * Features:
 * - Account-scoped FeedContext, SQLite only for official announcements
 * - Sticky Pinned posts & official badges (Announcement, Article, Sponsored)
 * - Image media grid previews
 * - Moderation controls (Delete Post) for Author, wuzz_admin, and wuzz_moderator
 * - 0ms Optimistic Like reaction
 * - Floating Action Button (FAB +) with safe-area spacing
 * - CreatePostModal, PostCommentsModal, and SharePostToChatModal integrations
 */

import React, { useCallback, useRef, useState } from 'react';
import {
  ActivityIndicator,
  FlatList,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
  type ViewToken,
} from 'react-native';
import { useFocusEffect, useNavigation } from '@react-navigation/native';
import { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { FeedPost, FeedTabKey } from '../api/types';
import { Avatar } from '../components/Avatar';
import { ReportModal, ReportTarget } from '../components/ReportModal';
import { CreatePostModal } from '../components/CreatePostModal';
import { GameEntryCard } from '../components/game/GameEntryCard';
import { ExpandableText } from '../components/ExpandableText';
import { LinkPreviewCard } from '../components/LinkPreviewCard';
import { MediaViewerModal } from '../components/MediaViewerModal';
import { PostMedia } from '../components/PostMedia';
import { PostCommentsModal } from '../components/PostCommentsModal';
import { SharePostToChatModal } from '../components/SharePostToChatModal';
import { useAuth, useFeed } from '../context';
import { RootStackParamList } from '../navigation/types';
import { spacing, useTheme, useThemedStyles, ColorTokens } from '../theme';
import { makeFabStyle, getFabBottom } from '../theme/fab';
import { IconText } from '../components/IconText';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { OfficialPostCard } from '../components/feed/OfficialPostCard';
import { isOfficialPost } from '../utils/officialAnnouncement';
import { formatPostTime } from '../utils/feedTime';
import { extractFirstUrl } from '../utils/linkUtils';
import { showAlert } from '../services/dialog';
import { useI18n } from '../i18n';

const COLLAPSED_LINES = 6;

export const FeedScreen: React.FC = () => {
  const { accountId } = useFeed();
  return accountId ? <AccountFeedScreen key={accountId} /> : null;
};

const AccountFeedScreen: React.FC = () => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { user, token } = useAuth();
  const {
    policy, setFocused,
    activeTab,
    forYouSort,
    visit,
    tabViews,
    saveScroll,
    setActiveTab,
    setForYouSort,
    hasUnreadOfficial,
    refreshFeed,
    loadMore,
    toggleLike,
    deletePost,
  } = useFeed();

  const initialOffsets = useRef({
    for_you: { x: 0, y: tabViews.for_you.scrollY },
    following: { x: 0, y: tabViews.following.scrollY },
    explore: { x: 0, y: tabViews.explore.scrollY },
    official: { x: 0, y: tabViews.official.scrollY },
  });
  const forYouListRef = useRef<FlatList<FeedPost> | null>(null);
  const lastForYouSortRef = useRef(forYouSort);
  React.useEffect(() => {
    if (lastForYouSortRef.current === forYouSort) return;
    lastForYouSortRef.current = forYouSort;
    initialOffsets.current.for_you = { x: 0, y: 0 };
    forYouListRef.current?.scrollToOffset({ offset: 0, animated: false });
  }, [forYouSort]);

  // Modal states
  const [isCreateModalOpen, setIsCreateModalOpen] = useState(false);
  const [activeCommentsPost, setActiveCommentsPost] = useState<FeedPost | null>(null);
  const [activeSharePost, setActiveSharePost] = useState<FeedPost | null>(null);
  const [viewerState, setViewerState] = useState<{ urls: string[]; index: number } | null>(null);
  const [reportTarget, setReportTarget] = useState<ReportTarget | null>(null);
  const [activeMediaPostId, setActiveMediaPostId] = useState<string | null>(null);
  React.useLayoutEffect(() => {
    setActiveCommentsPost(null);
    setActiveSharePost(null);
    setReportTarget(null);
    setViewerState(null);
  }, [policy]);
  const activeMediaPostIdRef = useRef<string | null>(null);
  activeMediaPostIdRef.current = activeMediaPostId;

  const handleActivatePlayer = useCallback((postId: string) => {
    setActiveMediaPostId(postId);
  }, []);

  const handlePressOfficialImage = useCallback((url: string, index: number, allUrls: string[]) => {
    setViewerState({ urls: allUrls.length > 0 ? allUrls : [url], index });
  }, []);

  // Hentikan otomatis video/YouTube yang sedang diputar bila kartunya keluar dari viewport
  // agar scroll tetap 60fps & hemat RAM/kuota walau ada ratusan postingan.
  const viewabilityConfigRef = useRef({ itemVisiblePercentThreshold: 20 });
  const onViewableItemsChangedRef = useRef(
    ({ viewableItems }: { viewableItems: Array<ViewToken> }) => {
      const currentActive = activeMediaPostIdRef.current;
      if (!currentActive) return;
      const stillVisible = viewableItems.some((v) => v.item && (v.item as FeedPost).id === currentActive && v.isViewable);
      if (!stillVisible) {
        setActiveMediaPostId(null);
      }
    }
  );

  useFocusEffect(
    useCallback(() => {
      setFocused(true);
      return () => {
        setFocused(false);
        setActiveMediaPostId(null);
      };
    }, [setFocused])
  );

  const openGame = useCallback(() => navigation.navigate('Game'), [navigation]);

  const openReader = useCallback(
    (post: FeedPost) => navigation.navigate('PostReader', { postId: post.id }),
    [navigation]
  );

  const canModeratePost = (post: FeedPost): boolean => {
    if (!user) return false;
    const isAuthor =
      (post.author?.id && post.author.id === user.id) ||
      (post.user_id && post.user_id === user.id);
    const isStaff =
      user.system_role === 'wuzz_admin' || user.system_role === 'wuzz_moderator';
    return Boolean(isAuthor || isStaff);
  };

  const handleDeletePress = (post: FeedPost) => {
    showAlert(
      t('feed.deletePostTitle'),
      t('feed.deletePostBody'),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('common.delete'),
          style: 'destructive',
          onPress: async () => {
            try {
              await deletePost(post.id);
            } catch (err: any) {
              console.warn('[FeedScreen] Delete error:', err);
            }
          },
        },
      ]
    );
  };

  const renderBadge = (post: FeedPost) => {
    if (post.post_type === 'announcement') {
      return (
        <View style={[styles.badgeBase, styles.announcementBadge]}>
          <IconText style={styles.announcementBadgeText}>{t('feed.badge.announcement')}</IconText>
        </View>
      );
    }
    if (post.post_type === 'sponsored') {
      return (
        <View style={[styles.badgeBase, styles.sponsoredBadge]}>
          <IconText style={styles.sponsoredBadgeText}>{t('feed.badge.sponsored')}</IconText>
        </View>
      );
    }
    if (post.post_type === 'article') {
      return (
        <View style={[styles.badgeBase, styles.articleBadge]}>
          <IconText style={styles.articleBadgeText}>{t('feed.badge.article')}</IconText>
        </View>
      );
    }
    return null;
  };

  const renderLinkPreview = (post: FeedPost) => {
    const url = extractFirstUrl(post.content);
    return url ? <LinkPreviewCard key={url} url={url} personalFeed={post.post_type !== 'announcement'} /> : null;
  };

  const renderPostItem = ({ item }: { item: FeedPost }) => {
    if (isOfficialPost(item)) {
      return (
        <OfficialPostCard
          post={item}
          isActivePlayer={activeTab === 'official' && activeMediaPostId === item.id}
          onActivatePlayer={handleActivatePlayer}
          onToggleLike={toggleLike}
          onOpenComments={setActiveCommentsPost}
          onShare={setActiveSharePost}
          onPressImage={handlePressOfficialImage}
        />
      );
    }
    const isPinned = item.is_pinned;
    const authorName = item.author?.display_name || item.author?.username || 'Pengguna';
    const isVerified = Boolean(item.author?.is_verified);
    const roleText = item.author?.role;

    return (
      <View style={[styles.postCard, isPinned && styles.postCardPinned]}>
        {/* Pinned Indicator Header */}
        {isPinned && (
          <View style={styles.pinnedHeader}>
            <IconText style={styles.pinnedIcon}>📌</IconText>
            <Text style={styles.pinnedText}>{t('feed.pinnedByAdmin')}</Text>
          </View>
        )}

        {/* Post Author Header */}
        <View style={styles.postAuthorRow}>
          <TouchableOpacity style={styles.postIdentityButton} accessibilityRole="button" accessibilityLabel={authorName}
            disabled={!(item.author?.id || item.user_id)}
            onPress={() => navigation.navigate('UserProfile', { userId: item.author?.id || item.user_id })}>
          <Avatar
            name={authorName}
            avatarUrl={item.author?.avatar_url}
            size={44}
            shape="circle"
          />
          <View style={styles.postAuthorInfo}>
            <View style={styles.authorNameRow}>
              <Text style={styles.authorName} numberOfLines={1}>
                {authorName}
              </Text>
              {isVerified && <VerifiedBadge size={14} style={{ marginLeft: spacing.xs }} />}
              {renderBadge(item)}
            </View>

            <View style={styles.authorSubRow}>
              {roleText ? (
                <Text style={styles.authorRole}>{roleText} • </Text>
              ) : null}
              <Text style={styles.postTimeAgo}>{formatPostTime(item.created_at, Date.now(), language)}</Text>
            </View>
          </View>

          </TouchableOpacity>
          {/* Laporkan (postingan orang lain) */}
          {!(item.author?.id === user?.id || item.user_id === user?.id) && (
            <TouchableOpacity
              style={styles.modDeleteBtn}
              onPress={() =>
                setReportTarget({
                  type: 'post',
                  id: item.id,
                  userId: item.author?.id || item.user_id,
                  evidence: item.content,
                  label: t('feed.reportPostLabel'),
                })
              }
              hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
              accessibilityLabel={t('feed.reportPostA11y')}
            >
              <IconText style={styles.modDeleteText}>🚩</IconText>
            </TouchableOpacity>
          )}

          {/* Moderation Menu */}
          {canModeratePost(item) && (
            <TouchableOpacity
              style={styles.modDeleteBtn}
              onPress={() => handleDeletePress(item)}
              hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
            >
              <IconText style={styles.modDeleteText}>🗑️</IconText>
            </TouchableOpacity>
          )}
        </View>

        {/* Post Content */}
        <ExpandableText
          text={item.content}
          cacheKey={item.id}
          numberOfLines={COLLAPSED_LINES}
          style={styles.postContent}
          onExpand={() => openReader(item)}
        />

        {/* Link preview untuk URL pertama */}
        {renderLinkPreview(item)}

        {/* Attached Media Grid (ketuk untuk zoom & geser galeri) */}
        <PostMedia
          urls={item.media_urls}
          onPressImage={(url, index, allUrls) =>
            setViewerState({ urls: allUrls.length > 0 ? allUrls : [url], index })
          }
        />

        {/* Post Actions (Like, Comment, Share to Chat) */}
        <View style={styles.postActionsRow}>
          {/* Like Button */}
          <TouchableOpacity
            style={styles.actionBtn}
            onPress={() => toggleLike(item.id)}
            activeOpacity={0.7}
          >
            <IconText style={styles.actionIcon}>{item.is_liked ? '❤️' : '🤍'}</IconText>
            <Text
              style={[
                styles.actionCount,
                item.is_liked && styles.actionCountLiked,
              ]}
            >
              {item.likes_count}
            </Text>
          </TouchableOpacity>

          {/* Comments Button */}
          <TouchableOpacity
            style={styles.actionBtn}
            onPress={() => setActiveCommentsPost(item)}
            activeOpacity={0.7}
          >
            <IconText style={styles.actionIcon}>💬</IconText>
            <Text style={styles.actionCount}>{item.comments_count}</Text>
          </TouchableOpacity>

          {/* Share to Chat Button (Viral Loop) */}
          <TouchableOpacity
            style={styles.actionBtnShare}
            onPress={() => setActiveSharePost(item)}
            activeOpacity={0.7}
          >
            <IconText style={styles.actionIconShare}>↗️</IconText>
            <Text style={styles.actionCountShare}>{t('feed.shareToChat')}</Text>
          </TouchableOpacity>
        </View>
      </View>
    );
  };

  const renderEmptyComponent = (tab: FeedTabKey, isLoading: boolean, loadFailed: boolean) => {
    if (isLoading) {
      return (
        <View accessible accessibilityLabel={t('feed.loading')} accessibilityRole="progressbar">
          <View style={[styles.postCard, styles.loadingCard]}>
            <View style={[styles.loadingLine, styles.loadingTitle]} />
            <View style={styles.loadingLine} />
            <View style={[styles.loadingLine, styles.loadingLastLine]} />
          </View>
        </View>
      );
    }

    if (loadFailed) {
      return (
        <View style={styles.emptyContainer}>
          <Text style={styles.emptyTitle}>{t('feed.loadFailed')}</Text>
          <TouchableOpacity
            accessibilityRole="button"
            style={styles.emptyCreateBtn}
            onPress={() => { void refreshFeed(visit); }}
          >
            <Text style={styles.emptyCreateBtnText}>{t('common.retry')}</Text>
          </TouchableOpacity>
        </View>
      );
    }

    if (tab === 'official') {
      return (
        <View style={styles.emptyContainer}>
          <IconText style={styles.emptyIcon}>📢</IconText>
          <Text style={styles.emptyTitle}>{t('feed.official.emptyTitle')}</Text>
          <Text style={styles.emptySubtitle}>{t('feed.official.emptySubtitle')}</Text>
        </View>
      );
    }

    if (tab === 'following') {
      return (
        <View style={styles.emptyContainer}>
          <Text style={styles.emptyTitle}>{t('feed.following.emptyTitle')}</Text>
          <Text style={styles.emptySubtitle}>{t('feed.following.emptySubtitle')}</Text>
          <TouchableOpacity
            accessibilityRole="button"
            style={styles.emptyCreateBtn}
            onPress={() => {
              setActiveMediaPostId(null);
              setActiveTab('explore');
            }}
          >
            <Text style={styles.emptyCreateBtnText}>{t('feed.following.emptyBtn')}</Text>
          </TouchableOpacity>
        </View>
      );
    }

    return (
      <View style={styles.emptyContainer}>
        <IconText style={styles.emptyIcon}>🌐</IconText>
        <Text style={styles.emptyTitle}>{t('feed.emptyTitle')}</Text>
        <Text style={styles.emptySubtitle}>
          {t('feed.emptySubtitle')}
        </Text>
        <TouchableOpacity
          style={styles.emptyCreateBtn}
          onPress={() => setIsCreateModalOpen(true)}
        >
          <Text style={styles.emptyCreateBtnText}>{t('feed.emptyCreateBtn')}</Text>
        </TouchableOpacity>
      </View>
    );
  };

  const tabItems: Array<{ key: FeedTabKey; label: string }> = [
    { key: 'for_you', label: t('feed.tab.forYou') },
    { key: 'following', label: t('feed.tab.following') },
    { key: 'explore', label: t('feed.tab.explore') },
    { key: 'official', label: t('feed.tab.official') },
  ];

  return (
    <View style={[styles.container, { paddingTop: insets.top }]}>
      {/* Top Header */}
      <View style={styles.header}>
        <View>
          <Text style={styles.headerTitle}>{t('feed.header.title')}</Text>
          <Text style={styles.headerSubtitle}>{t('feed.header.subtitle')}</Text>
        </View>

        {activeTab !== 'official' && (
          <TouchableOpacity
            style={styles.headerNewPostBtn}
            onPress={() => setIsCreateModalOpen(true)}
            activeOpacity={0.8}
          >
            <IconText style={styles.headerNewPostIcon}>✏️</IconText>
            <Text style={styles.headerNewPostText}>{t('feed.header.createBtn')}</Text>
          </TouchableOpacity>
        )}
      </View>

      {/* Segmented Pill Tab Bar (4 Horizontal Scrollable Tabs): Untuk Anda | Mengikuti | Jelajah | Resmi */}
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={styles.tabsScroll}
        contentContainerStyle={styles.tabsContainer}
      >
        {tabItems.map((item) => {
          const isActive = activeTab === item.key;
          return (
            <TouchableOpacity
              key={item.key}
              accessibilityRole="tab"
              accessibilityState={{ selected: isActive }}
              style={[styles.tabPill, isActive && styles.tabPillActive]}
              onPress={() => {
                setActiveMediaPostId(null);
                setActiveTab(item.key);
              }}
              activeOpacity={0.75}
            >
              <Text
                style={[
                  styles.tabPillText,
                  isActive && styles.tabPillTextActive,
                ]}
              >
                {item.label}
              </Text>
              {item.key === 'official' && hasUnreadOfficial && activeTab !== 'official' && (
                <View style={styles.unreadDot} />
              )}
            </TouchableOpacity>
          );
        })}
      </ScrollView>

      {/* Sort Toggle for 'Untuk Anda': Rekomendasi | Terbaru */}
      {activeTab === 'for_you' && (
        <View style={styles.sortToggleRow}>
          <TouchableOpacity
            accessibilityRole="button"
            accessibilityState={{ selected: forYouSort === 'recommended' }}
            style={[styles.sortChip, forYouSort === 'recommended' && styles.sortChipActive]}
            onPress={() => setForYouSort('recommended')}
            activeOpacity={0.75}
          >
            <Text style={[styles.sortChipText, forYouSort === 'recommended' && styles.sortChipTextActive]}>
              {t('feed.sort.recommended')}
            </Text>
          </TouchableOpacity>
          <TouchableOpacity
            accessibilityRole="button"
            accessibilityState={{ selected: forYouSort === 'latest' }}
            style={[styles.sortChip, forYouSort === 'latest' && styles.sortChipActive]}
            onPress={() => setForYouSort('latest')}
            activeOpacity={0.75}
          >
            <Text style={[styles.sortChipText, forYouSort === 'latest' && styles.sortChipTextActive]}>
              {t('feed.sort.latest')}
            </Text>
          </TouchableOpacity>
        </View>
      )}

      {/* Keep measured cell heights and native scroll position when changing tabs. */}
      <View style={styles.listViewport}>
        {Object.values(tabViews).filter((tab) => tab.visited).map((tab) => {
          const selected = tab.key === activeTab;
          const official = tab.key === 'official';
          return (
            <View
              key={tab.key}
              collapsable={false}
              style={[StyleSheet.absoluteFill, styles.listLayer, !selected && styles.hiddenList]}
              pointerEvents={selected ? 'auto' : 'none'}
              accessibilityElementsHidden={!selected}
              importantForAccessibility={selected ? 'auto' : 'no-hide-descendants'}
            >
              <FlatList
                ref={tab.key === 'for_you' ? forYouListRef : undefined}
                data={tab.posts}
                contentOffset={initialOffsets.current[tab.key]}
                onScroll={selected ? ({ nativeEvent }) => saveScroll(visit, nativeEvent.contentOffset.y) : undefined}
                scrollEventThrottle={16}
                keyExtractor={(item) => item.id}
                renderItem={renderPostItem}
                extraData={official && selected ? activeMediaPostId : null}
                contentContainerStyle={[
                  styles.listContent,
                  { paddingBottom: Math.max(insets.bottom + 112, 124) },
                ]}
                refreshControl={
                  <RefreshControl
                    enabled={selected}
                    refreshing={tab.isRefreshing}
                    onRefresh={selected ? () => refreshFeed(visit) : undefined}
                    tintColor={colors.accentPrimary}
                    colors={[colors.accentPrimary]}
                  />
                }
                initialNumToRender={5}
                maxToRenderPerBatch={5}
                windowSize={5}
                updateCellsBatchingPeriod={50}
                removeClippedSubviews={!official}
                viewabilityConfig={official ? viewabilityConfigRef.current : undefined}
                onViewableItemsChanged={official ? onViewableItemsChangedRef.current : undefined}
                onEndReached={selected ? () => loadMore(visit) : undefined}
                onEndReachedThreshold={0.4}
                ListHeaderComponent={official ? null : <GameEntryCard onPress={openGame} />}
                ListEmptyComponent={renderEmptyComponent(tab.key, tab.isLoading || (tab.key !== 'official' && tab.isRefreshing), tab.loadFailed)}
                ListFooterComponent={tab.isLoadingMore ? (
                  <View style={styles.footerLoader}>
                    <ActivityIndicator size="small" color={colors.accentPrimary} />
                  </View>
                ) : null}
              />
            </View>
          );
        })}
      </View>

      {/* Floating Action Button (FAB +) */}
      {activeTab !== 'official' && (
        <TouchableOpacity
          style={[
            styles.fab,
            { bottom: getFabBottom(insets.bottom) },
          ]}
          onPress={() => setIsCreateModalOpen(true)}
          activeOpacity={0.85}
        >
          <Text style={styles.fabIcon}>+</Text>
        </TouchableOpacity>
      )}

      {/* Modals */}
      <MediaViewerModal
        feedToken={activeTab === 'official' ? undefined : token}
        visible={Boolean(viewerState)}
        mediaUrl={viewerState ? viewerState.urls[viewerState.index] ?? null : null}
        mediaUrls={viewerState?.urls}
        initialIndex={viewerState?.index ?? 0}
        onClose={() => setViewerState(null)}
      />

      <ReportModal visible={Boolean(reportTarget)} target={reportTarget} onClose={() => setReportTarget(null)} />

      <CreatePostModal
        visible={isCreateModalOpen}
        onClose={() => setIsCreateModalOpen(false)}
      />

      <PostCommentsModal
        visible={Boolean(activeCommentsPost)}
        post={activeCommentsPost}
        onClose={() => setActiveCommentsPost(null)}
      />

      <SharePostToChatModal
        visible={Boolean(activeSharePost)}
        post={activeSharePost}
        onClose={() => setActiveSharePost(null)}
      />
    </View>
  );
};

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.bgBase,
  },
  header: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingHorizontal: 20,
    paddingTop: 12,
    paddingBottom: 12,
    backgroundColor: colors.bgBase,
  },
  headerTitle: {
    fontSize: 28,
    fontWeight: '800',
    color: colors.textPrimary,
    letterSpacing: -0.5,
  },
  headerSubtitle: {
    fontSize: 12,
    color: colors.textSecondary,
    marginTop: 2,
  },
  headerNewPostBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.accentFill,
    paddingHorizontal: 14,
    paddingVertical: 7,
    borderRadius: 20,
    gap: 6,
    elevation: 2,
    shadowColor: colors.accentPrimary,
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.25,
    shadowRadius: 4,
  },
  headerNewPostIcon: {
    fontSize: 13,
    color: '#ffffff',
  },
  headerNewPostText: {
    color: '#ffffff',
    fontSize: 13,
    fontWeight: '700',
  },
  tabsScroll: {
    flexGrow: 0,
    backgroundColor: colors.bgBase,
  },
  tabsContainer: {
    flexDirection: 'row',
    paddingHorizontal: 20,
    paddingBottom: 10,
    gap: 8,
    backgroundColor: colors.bgBase,
  },
  sortToggleRow: {
    flexDirection: 'row',
    paddingHorizontal: 20,
    paddingBottom: 8,
    gap: 8,
    backgroundColor: colors.bgBase,
  },
  sortChip: {
    paddingHorizontal: 12,
    paddingVertical: 5,
    borderRadius: 14,
    backgroundColor: colors.bgSurface,
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  sortChipActive: {
    borderColor: colors.accentPrimary,
    backgroundColor: colors.tintAccent10,
  },
  sortChipText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  sortChipTextActive: {
    color: colors.colorInfoText,
    fontWeight: '700',
  },
  tabPill: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 16,
    paddingVertical: 7,
    borderRadius: 20,
    backgroundColor: colors.bgSurfaceHover,
  },
  tabPillActive: {
    backgroundColor: colors.accentFill,
    elevation: 2,
    shadowColor: colors.accentPrimary,
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.2,
    shadowRadius: 4,
  },
  tabPillText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  tabPillTextActive: {
    color: '#ffffff',
    fontWeight: '700',
  },
  unreadDot: {
    width: 8,
    height: 8,
    borderRadius: 4,
    backgroundColor: '#ef4444',
    marginLeft: 6,
  },
  listViewport: {
    flex: 1,
  },
  listLayer: {
    backgroundColor: colors.bgBase,
  },
  hiddenList: {
    opacity: 0,
  },
  listContent: {
    paddingHorizontal: 16,
    paddingTop: 6,
    gap: 12,
  },
  postCard: {
    backgroundColor: colors.bgSurface,
    borderRadius: 22,
    padding: 16,
    elevation: 1,
    shadowColor: '#0f172a',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.04,
    shadowRadius: 8,
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  postCardPinned: {
    borderColor: colors.tintAccent30,
    backgroundColor: colors.tintAccent10,
    // Latar tembus pandang + elevation membuat bayangan Android terlihat menembus kartu (bingkai abu-abu dan kotak
    // bergeser di tema terang). Tanpa elevasi, tinta biru tampil bersih di atas latar daftar.
    elevation: 0,
    shadowOpacity: 0,
  },
  pinnedHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    marginBottom: 8,
    gap: 6,
  },
  pinnedIcon: {
    fontSize: 13,
  },
  pinnedText: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.colorInfoText,
    letterSpacing: 0.2,
  },
  postIdentityButton: { flex: 1, flexDirection: 'row', alignItems: 'center', minHeight: 44, gap: spacing.md },
  postAuthorRow: {
    flexDirection: 'row',
    alignItems: 'center',
    marginBottom: 10,
  },
  postAuthorInfo: {
    marginLeft: 12,
    flex: 1,
  },
  authorNameRow: {
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: 6,
  },
  authorName: {
    fontSize: 15,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  badgeBase: {
    paddingHorizontal: 7,
    paddingVertical: 1.5,
    borderRadius: 8,
  },
  announcementBadge: {
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: colors.tintAccent30,
  },
  announcementBadgeText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.colorInfoText,
  },
  sponsoredBadge: {
    backgroundColor: colors.tintWarning10,
    borderWidth: 1,
    borderColor: colors.colorWarning,
  },
  sponsoredBadgeText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.colorWarningText,
  },
  articleBadge: {
    backgroundColor: colors.tintPurple10,
    borderWidth: 1,
    borderColor: colors.colorPurple,
  },
  articleBadgeText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.colorPurple,
  },
  authorSubRow: {
    flexDirection: 'row',
    alignItems: 'center',
    marginTop: 2,
  },
  authorRole: {
    fontSize: 11,
    color: colors.textSecondary,
    fontWeight: '600',
  },
  postTimeAgo: {
    fontSize: 11,
    color: colors.textMuted,
  },
  modDeleteBtn: {
    padding: 6,
    opacity: 0.7,
  },
  modDeleteText: {
    fontSize: 14,
  },
  postContent: {
    fontSize: 14.5,
    lineHeight: 22,
    color: colors.textPrimary,
    marginBottom: 12,
  },
  postActionsRow: {
    flexDirection: 'row',
    alignItems: 'center',
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.borderSubtle,
    paddingTop: 10,
    gap: 18,
  },
  actionBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
  },
  actionIcon: {
    fontSize: 15,
  },
  actionCount: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  actionCountLiked: {
    color: colors.colorError,
  },
  actionBtnShare: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    marginLeft: 'auto',
    backgroundColor: colors.bgBase,
    paddingHorizontal: 10,
    paddingVertical: 5,
    borderRadius: 12,
  },
  actionIconShare: {
    fontSize: 13,
  },
  actionCountShare: {
    fontSize: 11.5,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  loadingCard: {
    gap: 12,
  },
  loadingLine: {
    height: 12,
    borderRadius: 6,
    backgroundColor: colors.bgSurfaceHover,
  },
  loadingTitle: {
    width: '40%',
    height: 16,
  },
  loadingLastLine: {
    width: '70%',
  },
  emptyContainer: {
    paddingVertical: 60,
    paddingHorizontal: 30,
    alignItems: 'center',
    justifyContent: 'center',
  },
  emptyIcon: {
    fontSize: 48,
    marginBottom: 10,
  },
  emptyTitle: {
    fontSize: 17,
    fontWeight: '700',
    color: colors.textPrimary,
    marginBottom: 6,
  },
  emptySubtitle: {
    fontSize: 13,
    color: colors.textSecondary,
    textAlign: 'center',
    lineHeight: 20,
    marginBottom: 16,
  },
  emptyCreateBtn: {
    backgroundColor: colors.accentFill,
    paddingHorizontal: 20,
    paddingVertical: 10,
    borderRadius: 20,
  },
  emptyCreateBtnText: {
    color: '#ffffff',
    fontSize: 13,
    fontWeight: '700',
  },
  footerLoader: {
    paddingVertical: 16,
    alignItems: 'center',
  },
  fab: makeFabStyle(colors),
  fabIcon: {
    fontSize: 30,
    color: '#ffffff',
    lineHeight: 32,
    fontWeight: '400',
  },
});
