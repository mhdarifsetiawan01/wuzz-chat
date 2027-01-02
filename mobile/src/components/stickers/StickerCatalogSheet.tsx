import React, { useMemo, useState } from 'react';
import {
  FlatList,
  KeyboardAvoidingView,
  Modal,
  Platform,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { Image } from 'expo-image';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';
import type { StickerPack } from '../../api/stickers';
import { useI18n } from '../../i18n';
import { useThemedStyles, type ColorTokens } from '../../theme';
import { spacing } from '../../theme/spacing';

export interface StickerCatalogSheetProps {
  visible: boolean;
  packs: StickerPack[];
  userPlan: 'free' | 'pro';
  highlightPackId?: string | null;
  onClose: () => void;
  onSelectPack: (packId: string) => void;
  onRequestUpgradePro: () => void;
}

type CatalogFilter = 'all' | 'free' | 'pro';

export const StickerCatalogSheet: React.FC<StickerCatalogSheetProps> = ({
  visible,
  packs,
  userPlan,
  highlightPackId,
  onClose,
  onSelectPack,
  onRequestUpgradePro,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const [filter, setFilter] = useState<CatalogFilter>('all');

  const filteredPacks = useMemo(() => {
    return packs.filter((p) => {
      if (filter === 'free') return p.access_tier === 'free';
      if (filter === 'pro') return p.access_tier === 'pro';
      return true;
    });
  }, [packs, filter]);

  if (!visible) return null;

  const renderPackCard = ({ item: pack }: { item: StickerPack }) => {
    const isProPack = pack.access_tier === 'pro';
    const isUnlocked = !isProPack || userPlan === 'pro';
    const isHighlighted = Boolean(highlightPackId && highlightPackId === pack.id);
    const previewStickers = (pack.stickers || []).slice(0, 4);
    const coverUri = pack.cover_url || previewStickers[0]?.image_url || '';

    return (
      <TouchableOpacity
        activeOpacity={0.85}
        style={[
          styles.packCard,
          isProPack && styles.packCardPro,
          isHighlighted && styles.packCardHighlight,
        ]}
        onPress={() => {
          if (isUnlocked) {
            onSelectPack(pack.id);
          } else {
            onRequestUpgradePro();
          }
        }}
      >
        <View style={styles.packHeaderRow}>
          {coverUri ? (
            <Image
              source={{ uri: coverUri }}
              style={styles.packThumb}
              contentFit="contain"
              cachePolicy="disk"
            />
          ) : (
            <View style={[styles.packThumb, styles.packThumbPlaceholder]}>
              <Text style={{ fontSize: 20 }}>🙂</Text>
            </View>
          )}

          <View style={styles.packInfoCol}>
            <View style={styles.packTitleRow}>
              <Text style={styles.packName} numberOfLines={1}>
                {pack.name}
              </Text>
              {isProPack ? (
                <View style={styles.proPill}>
                  <Text style={styles.proPillText}>{t('stickers.proBadge')} ⭐</Text>
                </View>
              ) : (
                <View style={styles.freePill}>
                  <Text style={styles.freePillText}>{t('stickers.freeBadge')}</Text>
                </View>
              )}
            </View>
            <Text style={styles.packSubtitle} numberOfLines={1}>
              {t('stickers.stickersCount').replace(
                '{count}',
                String(pack.sticker_count || pack.stickers?.length || 0),
              )}{' '}
              · {isProPack ? t('stickers.exclusivePro') : t('stickers.officialLabel')}
            </Text>
          </View>
        </View>

        <View style={styles.previewRow}>
          <View style={styles.previewStickers}>
            {previewStickers.map((stk) => (
              <View key={stk.id} style={styles.previewItemWrap}>
                <Image
                  source={{ uri: stk.image_url }}
                  style={styles.previewImg}
                  contentFit="contain"
                  cachePolicy="disk"
                />
                {!isUnlocked && (
                  <View style={styles.previewLock}>
                    <Text style={styles.previewLockText}>🔒</Text>
                  </View>
                )}
              </View>
            ))}
          </View>
          {isUnlocked && (
            <Text style={styles.availableText}>{t('stickers.available')}</Text>
          )}
        </View>

        {!isUnlocked && (
          <TouchableOpacity
            activeOpacity={0.88}
            style={styles.proGradBtn}
            onPress={onRequestUpgradePro}
          >
            <Svg style={StyleSheet.absoluteFill} width="100%" height="100%">
              <Defs>
                <LinearGradient id={`proGrad_${pack.id}`} x1="0" y1="0" x2="1" y2="0">
                  <Stop offset="0%" stopColor="#30AFFF" />
                  <Stop offset="100%" stopColor="#7c3aed" />
                </LinearGradient>
              </Defs>
              <Rect width="100%" height="100%" rx={12} fill={`url(#proGrad_${pack.id})`} />
            </Svg>
            <Text style={styles.proGradBtnText}>{t('stickers.unlockWithPro')}</Text>
          </TouchableOpacity>
        )}
      </TouchableOpacity>
    );
  };

  return (
    <Modal
      visible={visible}
      transparent
      animationType="slide"
      statusBarTranslucent={true}
      onRequestClose={onClose}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        style={styles.kavOverlay}
      >
        <TouchableOpacity
          style={styles.backdrop}
          activeOpacity={1}
          onPress={onClose}
          accessibilityLabel="Tutup Katalog Stiker"
        />

        <View
          style={[
            styles.sheetCard,
            { paddingBottom: Math.max(insets.bottom, spacing.lg) },
          ]}
        >
          <View style={styles.handlePill} />

          <View style={styles.headerRow}>
            <Text style={styles.headerTitle}>{t('stickers.catalogTitle')}</Text>
            <TouchableOpacity style={styles.closeBtn} onPress={onClose}>
              <Text style={styles.closeBtnText}>✕</Text>
            </TouchableOpacity>
          </View>

          <View style={styles.filterRow}>
            {(['all', 'free', 'pro'] as const).map((key) => {
              const active = filter === key;
              const label =
                key === 'all'
                  ? t('stickers.filterAll')
                  : key === 'free'
                    ? t('stickers.filterFree')
                    : t('stickers.filterPro');
              return (
                <TouchableOpacity
                  key={key}
                  style={[styles.filterPill, active && styles.filterPillActive]}
                  onPress={() => setFilter(key)}
                >
                  <Text style={[styles.filterText, active && styles.filterTextActive]}>
                    {label}
                  </Text>
                </TouchableOpacity>
              );
            })}
          </View>

          <FlatList
            data={filteredPacks}
            keyExtractor={(item) => item.id}
            renderItem={renderPackCard}
            style={styles.list}
            contentContainerStyle={styles.listContent}
            showsVerticalScrollIndicator={false}
            ListEmptyComponent={
              <View style={styles.emptyBox}>
                <Text style={styles.emptyText}>{t('stickers.emptyCatalog')}</Text>
              </View>
            }
          />
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    kavOverlay: {
      flex: 1,
      justifyContent: 'flex-end',
    },
    backdrop: {
      ...StyleSheet.absoluteFill,
      backgroundColor: 'rgba(2, 6, 23, 0.55)',
    },
    sheetCard: {
      backgroundColor: colors.bgSurface,
      borderTopLeftRadius: 24,
      borderTopRightRadius: 24,
      paddingTop: spacing.sm,
      paddingHorizontal: spacing.lg,
      maxHeight: '82%',
      borderTopWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderSubtle,
    },
    handlePill: {
      alignSelf: 'center',
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderSubtle,
      marginBottom: spacing.sm,
    },
    headerRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      marginBottom: spacing.md,
    },
    headerTitle: {
      fontSize: 18,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    closeBtn: {
      width: 30,
      height: 30,
      borderRadius: 15,
      backgroundColor: colors.bgSurfaceHover,
      alignItems: 'center',
      justifyContent: 'center',
    },
    closeBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textSecondary,
    },
    filterRow: {
      flexDirection: 'row',
      gap: spacing.sm,
      marginBottom: spacing.md,
    },
    filterPill: {
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.xs + 2,
      borderRadius: 999,
      backgroundColor: colors.bgSurfaceHover,
    },
    filterPillActive: {
      backgroundColor: colors.accentPrimary,
    },
    filterText: {
      fontSize: 13,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    filterTextActive: {
      color: colors.textOnAccent,
      fontWeight: '700',
    },
    list: {
      flexShrink: 1,
    },
    listContent: {
      gap: spacing.md,
      paddingBottom: spacing.sm,
    },
    packCard: {
      backgroundColor: colors.bgCard,
      borderWidth: 1,
      borderColor: colors.borderSubtle,
      borderRadius: 18,
      padding: spacing.md,
      gap: spacing.sm,
    },
    packCardPro: {
      backgroundColor: colors.bentoVioletBg,
      borderColor: colors.bentoVioletBorder,
    },
    packCardHighlight: {
      borderColor: colors.accentPrimary,
      borderWidth: 1.5,
    },
    packHeaderRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm + 2,
    },
    packThumb: {
      width: 44,
      height: 44,
      borderRadius: 12,
    },
    packThumbPlaceholder: {
      backgroundColor: colors.bgSurfaceHover,
      alignItems: 'center',
      justifyContent: 'center',
    },
    packInfoCol: {
      flex: 1,
      minWidth: 0,
    },
    packTitleRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs + 2,
    },
    packName: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textPrimary,
      flexShrink: 1,
    },
    freePill: {
      backgroundColor: 'rgba(16, 185, 129, 0.16)',
      borderRadius: 999,
      paddingHorizontal: 8,
      paddingVertical: 2,
    },
    freePillText: {
      fontSize: 11,
      fontWeight: '700',
      color: '#10b981',
    },
    proPill: {
      backgroundColor: colors.bentoVioletBg,
      borderWidth: 1,
      borderColor: colors.bentoVioletBorder,
      borderRadius: 999,
      paddingHorizontal: 8,
      paddingVertical: 2,
    },
    proPillText: {
      fontSize: 11,
      fontWeight: '700',
      color: colors.bentoVioletAccent,
    },
    packSubtitle: {
      fontSize: 12,
      color: colors.textSecondary,
      marginTop: 2,
    },
    previewRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      gap: spacing.sm,
    },
    previewStickers: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
    },
    previewItemWrap: {
      position: 'relative',
      width: 42,
      height: 42,
    },
    previewImg: {
      width: 42,
      height: 42,
    },
    previewLock: {
      position: 'absolute',
      right: -2,
      bottom: -2,
      width: 16,
      height: 16,
      borderRadius: 8,
      backgroundColor: 'rgba(15, 23, 42, 0.72)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    previewLockText: {
      fontSize: 9,
    },
    availableText: {
      fontSize: 12.5,
      fontWeight: '700',
      color: '#10b981',
    },
    proGradBtn: {
      height: 42,
      borderRadius: 12,
      overflow: 'hidden',
      alignItems: 'center',
      justifyContent: 'center',
      marginTop: 2,
    },
    proGradBtnText: {
      fontSize: 13.5,
      fontWeight: '700',
      color: '#ffffff',
    },
    emptyBox: {
      paddingVertical: spacing.xl,
      alignItems: 'center',
    },
    emptyText: {
      fontSize: 13,
      color: colors.textSecondary,
    },
  });
