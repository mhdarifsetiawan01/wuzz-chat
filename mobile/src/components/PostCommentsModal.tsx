/**
 * WuzzChat Mobile UI — PostCommentsModal
 * Milestone M-Mobile-9.3
 * 
 * Interactive Comments Sheet:
 * - Fetches comments chronologically (GET /api/feed/:id/comments)
 * - Comment creation form (max 500 characters)
 * - Auto-syncs comments_count on parent post in real-time
 * - Resilient error handling with user feedback
 */

import React, { useEffect, useRef, useState } from 'react';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import {
  ActivityIndicator,
  FlatList,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { feedApi } from '../api/feedApi';
import { FeedComment, FeedPost } from '../api/types';
import { useAuth, useFeed } from '../context';
import { ReportModal, ReportTarget } from './ReportModal';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens } from '../theme';
import { IconText } from './IconText';
import { VerifiedBadge } from './VerifiedBadge';
import { formatPostTime } from '../utils/feedTime';
import { Icon } from './Icon';
import { Avatar } from './Avatar';
import { LinkifiedText } from './LinkifiedText';
import { showAlert } from '../services/dialog';
import { useI18n } from '../i18n';

export interface PostCommentsModalProps {
  visible: boolean;
  post: FeedPost | null;
  onClose: () => void;
}

const MAX_COMMENT_CHARS = 500;

export const PostCommentsModal: React.FC<PostCommentsModalProps> = ({
  visible,
  post,
  onClose,
}) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { updatePostCommentsCount, invalidate } = useFeed();
  const { user: currentUser } = useAuth();
  const [reportTarget, setReportTarget] = useState<ReportTarget | null>(null);

  const [comments, setComments] = useState<FeedComment[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [hasMore, setHasMore] = useState(false);
  const [commentText, setCommentText] = useState('');
  const [isSubmitting, setIsSubmitting] = useState(false);

  // Cursor untuk pagination — diisi dengan created_at komentar terakhir
  const nextCursorRef = useRef<string | undefined>(undefined);
  // Guard agar onEndReached tidak trigger ganda saat sudah in-flight
  const isLoadingMoreRef = useRef(false);

  // Reset & load pertama kali saat modal dibuka
  const [loadError, setLoadError] = useState<string | null>(null);
  const loadGenRef = useRef(0);
  const request = useRef<AbortController | null>(null);
  function denied(err: unknown) {
    if ((err as { status?: number })?.status !== 404) return false;
    setComments([]);
    onClose();
    invalidate();
    return true;
  }

  useEffect(() => {
    request.current = new AbortController();
    isLoadingMoreRef.current = false;
    setIsLoadingMore(false);
    setIsSubmitting(false);
    loadGenRef.current += 1;
    if (visible && post?.id) {
      setComments([]);
      setLoadError(null);
      setHasMore(false);
      nextCursorRef.current = undefined;
      void loadFirstPage(post.id);
    } else {
      setComments([]);
      setLoadError(null);
      setCommentText('');
      setHasMore(false);
      nextCursorRef.current = undefined;
    }
    return () => {
      loadGenRef.current += 1;
      request.current?.abort();
    };
  }, [visible, post?.id]);

  const loadFirstPage = async (postId: string) => {
    const gen = ++loadGenRef.current;
    setIsLoading(true);
    setLoadError(null);
    try {
      const res = await feedApi.getComments(postId, { limit: 20 }, request.current?.signal);
      if (gen !== loadGenRef.current) return;
      setComments(res.comments || []);
      setHasMore(res.has_more ?? false);
      nextCursorRef.current = res.next_cursor;
    } catch (err) {
      if (gen !== loadGenRef.current) return;
      if (gen !== loadGenRef.current || denied(err)) return;
      console.warn('[PostCommentsModal] Error loading comments:', err);
      setLoadError(getUserErrorMessage(err, t('common.error.network')));
    } finally {
      if (gen === loadGenRef.current) setIsLoading(false);
    }
  };

  /**
   * Dipanggil oleh FlatList.onEndReached saat user scroll ke bawah.
   * Guard isLoadingMoreRef mencegah request ganda jika onEndReached
   * terpanggil berkali-kali sebelum response kembali.
   */
  const loadMoreComments = async () => {
    if (!post?.id || !hasMore || isLoadingMoreRef.current) return;

    const gen = loadGenRef.current;
    isLoadingMoreRef.current = true;
    setIsLoadingMore(true);
    try {
      const res = await feedApi.getComments(post.id, {
        before: nextCursorRef.current,
        limit: 20,
      }, request.current?.signal);
      if (gen !== loadGenRef.current) return;
      // Deduplicate: hindari komentar yang sudah ada (edge case network retry)
      const existingIds = new Set(comments.map((c) => c.id));
      const fresh = (res.comments || []).filter((c) => !existingIds.has(c.id));
      setComments((prev) => [...prev, ...fresh]);
      setHasMore(res.has_more ?? false);
      nextCursorRef.current = res.next_cursor;
    } catch (err) {
      if (gen !== loadGenRef.current || denied(err)) return;
      console.warn('[PostCommentsModal] Error loading more comments:', err);
    } finally {
      if (gen !== loadGenRef.current) return;
      setIsLoadingMore(false);
      isLoadingMoreRef.current = false;
    }
  };

  const handleSendComment = async () => {
    if (!post?.id) return;
    const trimmed = commentText.trim();
    if (!trimmed) return;

    if (trimmed.length > MAX_COMMENT_CHARS) {
      showAlert(t('feed.comments.charLimitTitle'), t('feed.comments.charLimitBody', { max: MAX_COMMENT_CHARS }));
      return;
    }

    const gen = loadGenRef.current;
    setIsSubmitting(true);
    try {
      const newComment = await feedApi.createComment(post.id, trimmed, request.current?.signal);
      if (gen !== loadGenRef.current) return;
      // Tampilkan komentar baru di paling bawah (kronologis)
      setComments((prev) => [...prev, newComment]);
      setCommentText('');

      // Realtime update comments count on feed card
      const newTotal = (post.comments_count || 0) + 1;
      updatePostCommentsCount(post.id, newTotal);
    } catch (err: any) {
      if (gen !== loadGenRef.current || denied(err)) return;
      console.warn('[PostCommentsModal] Error creating comment:', err);
      showAlert(t('feed.report.failedTitle'), getUserErrorMessage(err, t('feed.comments.sendFailedBody')));
    } finally {
      if (gen === loadGenRef.current) setIsSubmitting(false);
    }
  };

  if (!post) return null;

  /** Footer FlatList: spinner load-more atau teks "Semua komentar sudah ditampilkan" */
  const renderListFooter = () => {
    if (isLoadingMore) {
      return (
        <View style={styles.footerLoader}>
          <ActivityIndicator size="small" color={colors.accentPrimary} />
          <Text style={styles.footerLoaderText}>{t('feed.comments.loadingMore')}</Text>
        </View>
      );
    }
    if (!hasMore && comments.length > 0) {
      return (
        <Text style={styles.footerEnd}>{t('feed.comments.endOfList')}</Text>
      );
    }
    return null;
  };

  // Label header: tampilkan total dari post jika lebih besar dari yang dimuat
  const headerCount =
    post.comments_count > comments.length ? post.comments_count : comments.length;

  return (
    <Modal
      statusBarTranslucent
      visible={visible}
      animationType="slide"
      transparent={true}
      onRequestClose={onClose}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        style={styles.overlay}
      >
        <Pressable style={styles.backdrop} onPress={onClose} />

        <View style={[styles.modalCard, { paddingBottom: Math.max(insets.bottom, 12) }]}>
          {/* Header */}
          <View style={styles.header}>
            <View style={styles.headerIndicator} />
            <View style={styles.headerRow}>
              <Text style={styles.headerTitle}>
                {t('feed.comments.title')} {headerCount > 0 ? `(${headerCount})` : ''}
              </Text>
              <TouchableOpacity onPress={onClose} style={styles.closeBtn}>
                <Icon name="close" size={18} color={colors.textMuted} />
              </TouchableOpacity>
            </View>
          </View>

          {/* Post Snippet */}
          <View style={styles.postSnippet}>
            <Text style={styles.snippetAuthor}>
              @{post.author?.username || post.author?.display_name || 'pengguna'}
            </Text>
            <Text style={styles.snippetContent} numberOfLines={2}>
              {post.content}
            </Text>
          </View>

          {/* Comments List */}
          {isLoading ? (
            <View style={styles.loadingContainer}>
              <ActivityIndicator size="small" color={colors.accentPrimary} />
              <Text style={styles.loadingText}>{t('feed.comments.loading')}</Text>
            </View>
          ) : loadError && comments.length === 0 ? (
            <View style={styles.emptyContainer}>
              <IconText style={styles.emptyIcon}>⚠️</IconText>
              <Text style={styles.emptyTitle}>{t('common.error')}</Text>
              <Text style={styles.emptySubtitle}>{loadError}</Text>
              <TouchableOpacity
                onPress={() => { if (post?.id && !isLoading) void loadFirstPage(post.id); }}
                disabled={isLoading}
                activeOpacity={0.8}
                accessibilityRole="button"
                style={styles.retryBtn}
              >
                <Text style={styles.retryBtnText}>
                  {t('common.retry')}
                </Text>
              </TouchableOpacity>
            </View>
          ) : comments.length === 0 ? (
            <View style={styles.emptyContainer}>
              <IconText style={styles.emptyIcon}>💬</IconText>
              <Text style={styles.emptyTitle}>{t('feed.comments.emptyTitle')}</Text>
              <Text style={styles.emptySubtitle}>
                {t('feed.comments.emptySub')}
              </Text>
            </View>
          ) : (
            <FlatList
              data={comments}
              keyExtractor={(item) => item.id}
              contentContainerStyle={styles.listContent}
              onEndReached={loadMoreComments}
              onEndReachedThreshold={0.3}
              ListFooterComponent={renderListFooter}
              renderItem={({ item }) => (
                <View style={styles.commentItem}>
                  <Avatar
                    name={item.author?.display_name || item.author?.username || 'User'}
                    avatarUrl={item.author?.avatar_url}
                    size={36}
                    shape="circle"
                  />
                  <View style={styles.commentBody}>
                    <View style={styles.commentMetaRow}>
                      <Text style={styles.commentAuthor}>
                        {item.author?.display_name || item.author?.username || 'Pengguna'}
                      </Text>
                      {item.author?.is_verified && (
                        <VerifiedBadge size={13} style={{ marginRight: spacing.xs }} />
                      )}
                      <Text style={styles.commentTime}>
                        {formatPostTime(item.created_at, Date.now(), language)}
                      </Text>
                      {(item.author?.id || item.user_id) !== currentUser?.id ? (
                        <TouchableOpacity
                          hitSlop={8}
                          onPress={() =>
                            setReportTarget({
                              type: 'comment',
                              id: item.id,
                              userId: item.author?.id || item.user_id,
                              evidence: item.content,
                              label: t('feed.comments.reportLabel'),
                            })
                          }
                        >
                          <Text style={styles.commentTime}>  ·  {t('common.report')}</Text>
                        </TouchableOpacity>
                      ) : null}
                    </View>
                    <LinkifiedText text={item.content} style={styles.commentText} />
                  </View>
                </View>
              )}
            />
          )}

          {/* Input Bar */}
          {(() => {
            const isLocked =
              Boolean(post) &&
              (post!.post_type === 'announcement' || post!.author?.role === 'wuzz_official') &&
              post!.metadata?.comments_enabled === false;
            if (isLocked) {
              return (
                <View style={styles.lockedCommentsBar}>
                  <Text style={styles.lockedCommentsText}>🔒 {t('feed.official.commentsDisabled')}</Text>
                </View>
              );
            }
            return (
              <View style={styles.inputBar}>
                <TextInput
                  style={styles.textInput}
                  placeholder={t('feed.comments.placeholder')}
                  placeholderTextColor={colors.textMuted}
                  value={commentText}
                  onChangeText={setCommentText}
                  maxLength={MAX_COMMENT_CHARS}
                  multiline
                />
                <TouchableOpacity
                  onPress={handleSendComment}
                  disabled={isSubmitting || !commentText.trim()}
                  style={[
                    styles.sendBtn,
                    (!commentText.trim() || isSubmitting) && styles.sendBtnDisabled,
                  ]}
                >
                  {isSubmitting ? (
                    <ActivityIndicator size="small" color="#ffffff" />
                  ) : (
                    <Text style={styles.sendBtnText}>Kirim</Text>
                  )}
                </TouchableOpacity>
              </View>
            );
          })()}
        </View>
      </KeyboardAvoidingView>
      <ReportModal visible={Boolean(reportTarget)} target={reportTarget} onClose={() => setReportTarget(null)} />
    </Modal>
  );
};


const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  overlay: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  backdrop: {
    ...StyleSheet.absoluteFill,
    backgroundColor: 'rgba(15, 23, 42, 0.55)',
  },
  modalCard: {
    backgroundColor: colors.bgSurface,
    borderTopLeftRadius: 28,
    borderTopRightRadius: 28,
    height: '75%',
    shadowColor: '#000',
    shadowOffset: { width: 0, height: -4 },
    shadowOpacity: 0.15,
    shadowRadius: 16,
    elevation: 20,
  },
  header: {
    alignItems: 'center',
    paddingTop: 10,
    paddingBottom: 8,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderSubtle,
  },
  headerIndicator: {
    width: 40,
    height: 4,
    borderRadius: 2,
    backgroundColor: colors.borderStrong,
    marginBottom: 8,
  },
  headerRow: {
    width: '100%',
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 20,
  },
  headerTitle: {
    fontSize: 16,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  closeBtn: {
    padding: 6,
  },
  postSnippet: {
    backgroundColor: colors.bgBase,
    paddingHorizontal: 16,
    paddingVertical: 10,
    marginHorizontal: 16,
    marginTop: 8,
    borderRadius: 12,
    borderLeftWidth: 3,
    borderLeftColor: colors.accentPrimary,
  },
  snippetAuthor: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.accentPrimary,
    marginBottom: 2,
  },
  snippetContent: {
    fontSize: 13,
    color: colors.textSecondary,
    lineHeight: 18,
  },
  loadingContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
  },
  loadingText: {
    fontSize: 13,
    color: colors.textSecondary,
  },
  emptyContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 32,
  },
  emptyIcon: {
    fontSize: 36,
    marginBottom: 8,
  },
  emptyTitle: {
    fontSize: 15,
    fontWeight: '700',
    color: colors.textPrimary,
    marginBottom: 4,
  },
  emptySubtitle: {
    fontSize: 13,
    color: colors.textSecondary,
    textAlign: 'center',
  },
  listContent: {
    paddingHorizontal: 16,
    paddingVertical: 12,
    gap: 14,
  },
  commentItem: {
    flexDirection: 'row',
    alignItems: 'flex-start',
  },
  commentBody: {
    flex: 1,
    marginLeft: 10,
    backgroundColor: colors.bgBase,
    padding: 10,
    borderRadius: 14,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  commentMetaRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    marginBottom: 4,
  },
  commentAuthor: {
    fontSize: 13,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  commentTime: {
    fontSize: 11,
    color: colors.textMuted,
    marginLeft: 'auto',
  },
  commentText: {
    fontSize: 13,
    color: colors.textPrimary,
    lineHeight: 19,
  },
  inputBar: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 16,
    paddingTop: 8,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.borderDefault,
    backgroundColor: colors.bgSurface,
    gap: 10,
  },
  textInput: {
    flex: 1,
    backgroundColor: colors.bgInput,
    borderRadius: 20,
    paddingHorizontal: 14,
    paddingVertical: 8,
    fontSize: 14,
    color: colors.textPrimary,
    maxHeight: 90,
  },
  sendBtn: {
    backgroundColor: colors.accentFill,
    paddingHorizontal: 16,
    paddingVertical: 9,
    borderRadius: 20,
    alignItems: 'center',
    justifyContent: 'center',
  },
  sendBtnDisabled: {
    opacity: 0.45,
  },
  sendBtnText: {
    color: '#ffffff',
    fontSize: 13,
    fontWeight: '700',
  },
  lockedCommentsBar: {
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
    borderTopWidth: 1,
    borderTopColor: colors.borderSubtle,
    backgroundColor: colors.bgElevated,
    alignItems: 'center',
  },
  lockedCommentsText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  footerLoader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: 14,
    gap: 8,
  },
  footerLoaderText: {
    fontSize: 12,
    color: colors.textSecondary,
  },
  footerEnd: {
    textAlign: 'center',
    fontSize: 11,
    color: colors.textMuted,
    paddingVertical: 16,
    fontStyle: 'italic',
  },
  retryBtn: {
    marginTop: spacing.md,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
    borderRadius: radius.full,
    backgroundColor: colors.accentFill,
  },
  retryBtnText: {
    fontSize: 13.5,
    fontWeight: '700',
    color: colors.textOnAccent,
  },
});
