import React, { useEffect, useMemo, useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { Image } from 'expo-image';
import { getBaseApiUrl } from '../../api/config';
import type { ProfilePostPreview } from '../../api/types';
import { useAuth } from '../../context/AuthContext';
import { useI18n } from '../../i18n';
import { radius, spacing, useTheme, useThemedStyles, type ColorTokens } from '../../theme';
import { feedThumbnailSource } from '../../utils/feedImage';
import { Icon } from '../Icon';

export type ProfileMode = 'grid' | 'list' | 'info';

export function ProfileModeTabs({ mode, onChange }: { mode: ProfileMode; onChange: (mode: ProfileMode) => void }) {
  const styles = useThemedStyles(makeStyles);
  const { colors } = useTheme();
  const { t } = useI18n();
  return (
    <View style={styles.tabs} accessibilityRole="tablist">
      {(['grid', 'list', 'info'] as const).map(key => (
        <Pressable key={key} accessibilityRole="tab" accessibilityState={{ selected: mode === key }}
          style={[styles.tab, mode === key && styles.tabActive]} onPress={() => onChange(key)}>
          <Icon name={key} size={17} color={mode === key ? colors.colorInfoText : colors.textSecondary} />
          <Text style={[styles.tabText, mode === key && styles.tabTextActive]}>{t(`feed.social.${key}`)}</Text>
        </Pressable>
      ))}
    </View>
  );
}

export const ProfilePostRow = React.memo(function ProfilePostRow({ posts, grid, visible, onOpen, onLike }: {
  posts: ProfilePostPreview[];
  grid: boolean;
  visible: boolean;
  onOpen: (id: string) => void;
  onLike: (id: string) => void;
}) {
  const styles = useThemedStyles(makeStyles);
  const { colors } = useTheme();
  const { t } = useI18n();
  const { token } = useAuth();
  const images = useMemo(() => posts.map(({ preview_image_url }) => preview_image_url
    ? feedThumbnailSource(preview_image_url, getBaseApiUrl(), token)
    : undefined), [posts, token]);
  const [hasEnteredViewport, setHasEnteredViewport] = useState(visible);
  useEffect(() => {
    if (visible) setHasEnteredViewport(true);
  }, [visible]);
  return (
    <View style={grid ? styles.gridRow : styles.listRow}>
      {posts.map((post, index) => {
        const source = images[index];
        return (
          <View key={post.id} style={grid ? [styles.tileWidth, styles.tile] : styles.card}>
            <Pressable accessibilityRole="button" accessibilityLabel={post.content || t('feed.social.openPost')}
              onPress={() => onOpen(post.id)} style={grid && styles.tileContent}>
              {post.content && (!grid || !post.has_image) ? <Text numberOfLines={grid ? 4 : 6}
                style={grid ? styles.tileText : styles.body}>{post.content}</Text> : null}
              {post.has_image ? <View style={[styles.imagePlaceholder, grid ? styles.tileImage : styles.cardImage]}>
                <Icon name="image" size={22} color={colors.textSecondary} />
                {source && (visible || hasEnteredViewport) ? <Image source={source} cachePolicy="none" recyclingKey={source.uri}
                  style={StyleSheet.absoluteFill} contentFit="cover" /> : null}
              </View> : null}
            </Pressable>
            {!grid && (
              <View style={styles.actions}>
                <Pressable style={styles.action} accessibilityRole="button" accessibilityState={{ selected: post.is_liked }}
                  accessibilityLabel={t('feed.social.like')} onPress={() => onLike(post.id)}>
                  <Icon name={post.is_liked ? 'heartFilled' : 'heart'} size={20}
                    color={post.is_liked ? colors.colorErrorText : colors.textSecondary} />
                  <Text style={styles.tabText}>{post.likes_count}</Text>
                </Pressable>
                <Pressable style={styles.action} accessibilityRole="button" accessibilityLabel={t('feed.social.comments')}
                  onPress={() => onOpen(post.id)}>
                  <Icon name="chat" size={20} color={colors.textSecondary} />
                  <Text style={styles.tabText}>{post.comments_count}</Text>
                </Pressable>
              </View>
            )}
          </View>
        );
      })}
      {grid && Array.from({ length: 3 - posts.length }, (_, index) => <View key={index} style={styles.tileWidth} />)}
    </View>
  );
});

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  tabs: { flexDirection: 'row', paddingHorizontal: spacing.lg, paddingBottom: spacing.xs, backgroundColor: colors.bgBase },
  tab: { flex: 1, minHeight: 44, flexDirection: 'row', gap: spacing.xs, alignItems: 'center', justifyContent: 'center', borderBottomWidth: 2, borderBottomColor: colors.borderDefault },
  tabActive: { borderBottomColor: colors.accentPrimary },
  tabText: { color: colors.textSecondary, fontWeight: '600', fontSize: 13, flexShrink: 1 },
  tabTextActive: { color: colors.textPrimary },
  gridRow: { flexDirection: 'row', justifyContent: 'space-between', marginHorizontal: spacing.lg, marginBottom: spacing.xs },
  tileWidth: { width: '32.5%', flexShrink: 0 },
  tile: { aspectRatio: 1, backgroundColor: colors.bgSurface, borderRadius: radius.sm, overflow: 'hidden' },
  tileContent: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  tileText: { color: colors.textPrimary, padding: spacing.sm, fontSize: 13, textAlign: 'center' },
  imagePlaceholder: { alignItems: 'center', justifyContent: 'center', backgroundColor: colors.bgSurface },
  tileImage: { width: '100%', height: '100%' },
  listRow: { marginHorizontal: spacing.lg, marginBottom: spacing.md },
  card: { backgroundColor: colors.bgSurface, borderColor: colors.borderDefault, borderWidth: 1, borderRadius: radius.md, overflow: 'hidden' },
  cardImage: { width: '100%', aspectRatio: 16 / 9 },
  body: { color: colors.textPrimary, fontSize: 15, lineHeight: 21, padding: spacing.md },
  actions: { paddingHorizontal: spacing.sm, flexDirection: 'row', gap: spacing.sm },
  action: { minWidth: 44, minHeight: 44, alignItems: 'center', flexDirection: 'row', gap: spacing.xs, paddingHorizontal: spacing.xs },
});
