import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  Dimensions,
  FlatList,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { Image } from 'expo-image';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import type { StickerItem, StickerPack } from '../../api/stickers';
import { useI18n } from '../../i18n';
import { stickerStore, useStickerStore } from '../../services/stickerStore';
import { useThemedStyles, type ColorTokens } from '../../theme';
import { spacing } from '../../theme/spacing';
import { canUserSendSticker } from '../../utils/stickerHelpers';
import { EmojiPicker } from '../EmojiPicker';
import { Icon } from '../Icon';

export interface StickerPickerPanelProps {
  height?: number;
  onSelectEmoji: (emoji: string) => void;
  onBackspace: () => void;
  onSelectSticker: (sticker: StickerItem, pack: StickerPack) => void;
  onLockedProStickerPress: (sticker: StickerItem, pack: StickerPack) => void;
  onLongPressSticker?: (sticker: StickerItem, pack: StickerPack, isFavorite: boolean) => void;
  onOpenCatalog: () => void;
  onClose?: () => void;
  stickerDisabled?: boolean;
  initialTab?: 'emoji' | 'sticker';
  focusPackId?: string | null;
  focusPackNonce?: number;
}

const TAB_BAR_HEIGHT = 38;
const PACK_BAR_HEIGHT = 46;
const NUM_COLUMNS = 4;
const SCREEN_WIDTH = Dimensions.get('window').width;
const CELL_SIZE = Math.floor((SCREEN_WIDTH - spacing.md * 2 - spacing.sm * 3) / NUM_COLUMNS);

type ActiveTrayMode = 'emoji' | 'sticker';
type ActiveStickerSection = 'recent' | 'favorites' | string;

let lastUsedTrayMode: ActiveTrayMode = 'emoji';

interface StickerCellItem {
  sticker: StickerItem;
  pack: StickerPack;
}

export const StickerPickerPanel: React.FC<StickerPickerPanelProps> = ({
  height = 296,
  onSelectEmoji,
  onBackspace,
  onSelectSticker,
  onLockedProStickerPress,
  onLongPressSticker,
  onOpenCatalog,
  onClose,
  stickerDisabled = false,
  initialTab,
  focusPackId = null,
  focusPackNonce = 0,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const storeState = useStickerStore();

  const [trayMode, setTrayMode] = useState<ActiveTrayMode>(
    focusPackId ? 'sticker' : initialTab ?? lastUsedTrayMode,
  );
  const [activeSection, setActiveSection] = useState<ActiveStickerSection>(
    focusPackId || 'recent',
  );
  const [toastMsg, setToastMsg] = useState<string | null>(null);
  const toastTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const hasAutoSelectedRef = useRef(Boolean(focusPackId));

  const switchTrayMode = (mode: ActiveTrayMode) => {
    lastUsedTrayMode = mode;
    setTrayMode(mode);
  };

  useEffect(() => {
    return () => {
      if (toastTimerRef.current) {
        clearTimeout(toastTimerRef.current);
      }
    };
  }, []);

  const showInlineToast = (msg: string) => {
    if (toastTimerRef.current) clearTimeout(toastTimerRef.current);
    setToastMsg(msg);
    toastTimerRef.current = setTimeout(() => {
      setToastMsg(null);
    }, 1800);
  };

  useEffect(() => {
    if (focusPackId) {
      hasAutoSelectedRef.current = true;
      lastUsedTrayMode = 'sticker';
      setTrayMode('sticker');
      setActiveSection(focusPackId);
    }
  }, [focusPackId, focusPackNonce]);

  // Auto-select pack pertama hanya sekali saat mount awal jika Recent kosong, agar tab Terbaru tetap bisa diklik user.
  useEffect(() => {
    if (hasAutoSelectedRef.current) return;
    if (storeState.packs.length > 0) {
      hasAutoSelectedRef.current = true;
      if (storeState.recentIds.length === 0) {
        setActiveSection(storeState.packs[0].id);
      }
    }
  }, [storeState.recentIds.length, storeState.packs]);

  const stickerLookup = useMemo(() => {
    const map = new Map<string, StickerCellItem>();
    for (const pack of storeState.packs) {
      for (const sticker of pack.stickers || []) {
        map.set(sticker.id, { sticker, pack });
      }
    }
    return map;
  }, [storeState.packs]);

  const favoriteSet = useMemo(() => new Set(storeState.favoriteIds), [storeState.favoriteIds]);

  const currentPack = useMemo(
    () =>
      activeSection !== 'recent' && activeSection !== 'favorites'
        ? storeState.packs.find((p) => p.id === activeSection) || storeState.packs[0] || null
        : null,
    [activeSection, storeState.packs],
  );

  const gridItems = useMemo<StickerCellItem[]>(() => {
    if (activeSection === 'recent') {
      return storeState.recentIds
        .map((id) => stickerLookup.get(id))
        .filter((x): x is StickerCellItem => Boolean(x));
    }
    if (activeSection === 'favorites') {
      return storeState.favoriteIds
        .map((id) => stickerLookup.get(id))
        .filter((x): x is StickerCellItem => Boolean(x));
    }
    if (!currentPack) return [];
    return (currentPack.stickers || []).map((sticker) => ({ sticker, pack: currentPack }));
  }, [activeSection, storeState.recentIds, storeState.favoriteIds, stickerLookup, currentPack]);

  const renderStickerCell = ({ item }: { item: StickerCellItem }) => {
    const { sticker, pack } = item;
    const unlocked = canUserSendSticker(pack.access_tier, storeState.userPlan);
    const isFav = favoriteSet.has(sticker.id);

    return (
      <TouchableOpacity
        activeOpacity={0.75}
        disabled={stickerDisabled}
        style={[styles.gridCell, stickerDisabled && styles.cellDisabled]}
        onPress={() => {
          if (!unlocked) {
            onLockedProStickerPress(sticker, pack);
            return;
          }
          onSelectSticker(sticker, pack);
        }}
        onLongPress={() => {
          if (onLongPressSticker) {
            onLongPressSticker(sticker, pack, isFav);
            showInlineToast(
              isFav ? t('stickers.favoriteRemoved') : t('stickers.favoriteAdded'),
            );
          }
        }}
      >
        <Image
          source={{ uri: sticker.image_url }}
          style={styles.stickerImg}
          contentFit="contain"
          cachePolicy="disk"
          transition={100}
        />
        {!unlocked ? (
          <View style={styles.lockBadge}>
            <Text style={styles.lockBadgeText}>🔒</Text>
          </View>
        ) : isFav && activeSection !== 'favorites' ? (
          <View style={styles.favDotBadge}>
            <Text style={styles.favDotText}>★</Text>
          </View>
        ) : null}
      </TouchableOpacity>
    );
  };

  const sectionTitle =
    activeSection === 'recent'
      ? t('stickers.recent')
      : activeSection === 'favorites'
        ? t('stickers.favorites')
        : currentPack?.name || '';

  const safeBottom = Math.max(insets.bottom, 0);

  return (
    <View style={[styles.container, { height: height + safeBottom, paddingBottom: safeBottom }]}>
      {/* Top Mode Tabs: Emoji | Stiker + Close */}
      <View style={styles.topTabBar}>
        <TouchableOpacity
          activeOpacity={0.8}
          style={[styles.topTabBtn, trayMode === 'emoji' && styles.topTabBtnActive]}
          onPress={() => switchTrayMode('emoji')}
        >
          <Text style={[styles.topTabText, trayMode === 'emoji' && styles.topTabTextActive]}>
            {t('stickers.tabEmoji')}
          </Text>
        </TouchableOpacity>
        <TouchableOpacity
          activeOpacity={0.8}
          style={[styles.topTabBtn, trayMode === 'sticker' && styles.topTabBtnActive]}
          onPress={() => switchTrayMode('sticker')}
        >
          <Text style={[styles.topTabText, trayMode === 'sticker' && styles.topTabTextActive]}>
            {t('stickers.tabSticker')}
          </Text>
        </TouchableOpacity>
        {onClose ? (
          <TouchableOpacity
            activeOpacity={0.75}
            style={styles.closeTrayBtn}
            onPress={onClose}
            hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
            accessibilityRole="button"
            accessibilityLabel={t('common.close')}
          >
            <Icon name="close" size={16} color={styles.topTabText.color as string} />
          </TouchableOpacity>
        ) : null}
      </View>

      {trayMode === 'emoji' ? (
        <EmojiPicker
          onSelectEmoji={onSelectEmoji}
          onBackspace={onBackspace}
          height={Math.max(180, height - TAB_BAR_HEIGHT)}
        />
      ) : (
        <View style={styles.stickerArea}>
          {/* Horizontal Pack Bar */}
          <View style={styles.packBarRow}>
            <ScrollView
              horizontal
              showsHorizontalScrollIndicator={false}
              keyboardShouldPersistTaps="always"
              contentContainerStyle={styles.packBarScroll}
            >
              <TouchableOpacity
                style={[styles.packIconBtn, activeSection === 'recent' && styles.packIconBtnActive]}
                onPress={() => setActiveSection('recent')}
              >
                <Text style={styles.packEmojiIcon}>🕘</Text>
              </TouchableOpacity>
              <TouchableOpacity
                style={[
                  styles.packIconBtn,
                  activeSection === 'favorites' && styles.packIconBtnActive,
                ]}
                onPress={() => setActiveSection('favorites')}
              >
                <Text style={styles.packEmojiIcon}>⭐</Text>
              </TouchableOpacity>
              {storeState.packs.map((pack) => {
                const selected = activeSection === pack.id;
                const thumb = pack.cover_url || pack.stickers?.[0]?.image_url;
                return (
                  <TouchableOpacity
                    key={pack.id}
                    style={[styles.packIconBtn, selected && styles.packIconBtnActive]}
                    onPress={() => setActiveSection(pack.id)}
                  >
                    {thumb ? (
                      <Image
                        source={{ uri: thumb }}
                        style={styles.packThumbImg}
                        contentFit="contain"
                        cachePolicy="disk"
                      />
                    ) : (
                      <Text style={styles.packEmojiIcon}>🙂</Text>
                    )}
                    {pack.access_tier === 'pro' && (
                      <View style={styles.miniProStar}>
                        <Text style={styles.miniProStarText}>★</Text>
                      </View>
                    )}
                  </TouchableOpacity>
                );
              })}
            </ScrollView>

            <TouchableOpacity
              style={styles.catalogPlusBtn}
              onPress={onOpenCatalog}
              accessibilityLabel={t('stickers.catalogTitle')}
            >
              <Text style={styles.catalogPlusText}>＋</Text>
            </TouchableOpacity>
          </View>

          {/* Section Header */}
          <View style={styles.sectionHeader}>
            <Text style={styles.sectionTitle} numberOfLines={1}>
              {sectionTitle}
            </Text>
            {currentPack &&
              (currentPack.access_tier === 'pro' ? (
                <View style={styles.proPill}>
                  <Text style={styles.proPillText}>{t('stickers.proBadge')} ⭐</Text>
                </View>
              ) : (
                <View style={styles.freePill}>
                  <Text style={styles.freePillText}>{t('stickers.freeBadge')}</Text>
                </View>
              ))}
          </View>

          {/* Grid / States */}
          {storeState.loading && !storeState.loadedOnce ? (
            <View style={styles.stateBox}>
              <ActivityIndicator size="small" />
            </View>
          ) : storeState.error && storeState.packs.length === 0 ? (
            <View style={styles.stateBox}>
              <Text style={styles.stateText}>{t('stickers.loadFailed')}</Text>
              <TouchableOpacity
                style={styles.retryBtn}
                onPress={() => void stickerStore.refresh(true)}
              >
                <Text style={styles.retryBtnText}>{t('stickers.retry')}</Text>
              </TouchableOpacity>
            </View>
          ) : gridItems.length === 0 ? (
            <View style={styles.stateBox}>
              <Text style={styles.stateText}>
                {activeSection === 'recent'
                  ? t('stickers.emptyRecent')
                  : activeSection === 'favorites'
                    ? t('stickers.emptyFavorites')
                    : t('stickers.emptyCatalog')}
              </Text>
            </View>
          ) : (
            <FlatList
              data={gridItems}
              keyExtractor={(item) => `${activeSection}_${item.sticker.id}`}
              renderItem={renderStickerCell}
              numColumns={NUM_COLUMNS}
              columnWrapperStyle={styles.gridRow}
              keyboardShouldPersistTaps="always"
              contentContainerStyle={styles.gridContent}
              showsVerticalScrollIndicator={false}
              initialNumToRender={16}
              maxToRenderPerBatch={16}
              windowSize={5}
            />
          )}
          {toastMsg ? (
            <View style={styles.toastWrap} pointerEvents="none">
              <View style={styles.toastPill}>
                <Text style={styles.toastText}>{toastMsg}</Text>
              </View>
            </View>
          ) : null}
        </View>
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      backgroundColor: colors.bgSurface,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: colors.borderSubtle,
    },
    topTabBar: {
      height: TAB_BAR_HEIGHT,
      flexDirection: 'row',
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
    },
    topTabBtn: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
      borderBottomWidth: 2,
      borderBottomColor: 'transparent',
    },
    topTabBtnActive: {
      borderBottomColor: colors.accentPrimary,
    },
    topTabText: {
      fontSize: 13.5,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    topTabTextActive: {
      color: colors.accentPrimary,
      fontWeight: '700',
    },
    closeTrayBtn: {
      width: 40,
      height: TAB_BAR_HEIGHT,
      alignItems: 'center',
      justifyContent: 'center',
    },
    stickerArea: {
      flex: 1,
      position: 'relative',
    },
    packBarRow: {
      height: PACK_BAR_HEIGHT,
      flexDirection: 'row',
      alignItems: 'center',
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
      paddingRight: spacing.sm,
    },
    packBarScroll: {
      alignItems: 'center',
      paddingHorizontal: spacing.sm,
      gap: spacing.xs,
    },
    packIconBtn: {
      width: 36,
      height: 36,
      borderRadius: 10,
      alignItems: 'center',
      justifyContent: 'center',
      position: 'relative',
    },
    packIconBtnActive: {
      backgroundColor: colors.bgSurfaceHover,
    },
    packEmojiIcon: {
      fontSize: 18,
    },
    packThumbImg: {
      width: 28,
      height: 28,
    },
    miniProStar: {
      position: 'absolute',
      top: 1,
      right: 1,
      width: 13,
      height: 13,
      borderRadius: 7,
      backgroundColor: '#f59e0b',
      alignItems: 'center',
      justifyContent: 'center',
    },
    miniProStarText: {
      fontSize: 8.5,
      color: '#ffffff',
      fontWeight: '800',
    },
    catalogPlusBtn: {
      width: 32,
      height: 32,
      borderRadius: 16,
      backgroundColor: colors.bgSurfaceHover,
      alignItems: 'center',
      justifyContent: 'center',
      marginLeft: spacing.xs,
    },
    catalogPlusText: {
      fontSize: 17,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    sectionHeader: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs,
      paddingHorizontal: spacing.md,
      paddingTop: spacing.xs + 2,
      paddingBottom: spacing.xs,
    },
    sectionTitle: {
      fontSize: 12.5,
      fontWeight: '700',
      color: colors.textSecondary,
      flexShrink: 1,
    },
    freePill: {
      backgroundColor: 'rgba(16, 185, 129, 0.14)',
      borderRadius: 999,
      paddingHorizontal: 7,
      paddingVertical: 1.5,
    },
    freePillText: {
      fontSize: 10.5,
      fontWeight: '700',
      color: '#10b981',
    },
    proPill: {
      backgroundColor: colors.bentoVioletBg,
      borderWidth: 1,
      borderColor: colors.bentoVioletBorder,
      borderRadius: 999,
      paddingHorizontal: 7,
      paddingVertical: 1.5,
    },
    proPillText: {
      fontSize: 10.5,
      fontWeight: '700',
      color: colors.bentoVioletAccent,
    },
    gridContent: {
      paddingHorizontal: spacing.md,
      paddingBottom: spacing.md,
    },
    gridRow: {
      gap: spacing.sm,
    },
    gridCell: {
      width: CELL_SIZE,
      height: CELL_SIZE,
      marginBottom: spacing.sm,
      alignItems: 'center',
      justifyContent: 'center',
      position: 'relative',
    },
    cellDisabled: {
      opacity: 0.45,
    },
    stickerImg: {
      width: CELL_SIZE - 8,
      height: CELL_SIZE - 8,
    },
    lockBadge: {
      position: 'absolute',
      right: 2,
      bottom: 2,
      width: 18,
      height: 18,
      borderRadius: 9,
      backgroundColor: 'rgba(15, 23, 42, 0.65)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    lockBadgeText: {
      fontSize: 10,
    },
    favDotBadge: {
      position: 'absolute',
      right: 2,
      bottom: 2,
      width: 16,
      height: 16,
      borderRadius: 8,
      backgroundColor: 'rgba(15, 23, 42, 0.7)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    favDotText: {
      fontSize: 9.5,
      color: '#f59e0b',
      fontWeight: '800',
    },
    toastWrap: {
      position: 'absolute',
      left: 0,
      right: 0,
      bottom: spacing.sm,
      alignItems: 'center',
    },
    toastPill: {
      backgroundColor: 'rgba(15, 23, 42, 0.88)',
      borderRadius: 999,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.xs + 2,
    },
    toastText: {
      fontSize: 12,
      fontWeight: '600',
      color: '#ffffff',
    },
    stateBox: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.lg,
      gap: spacing.sm,
    },
    stateText: {
      fontSize: 12.5,
      color: colors.textSecondary,
      textAlign: 'center',
    },
    retryBtn: {
      backgroundColor: colors.accentPrimary,
      borderRadius: 999,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.xs + 2,
    },
    retryBtnText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
