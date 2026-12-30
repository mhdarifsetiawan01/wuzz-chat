/**
 * WuzzChat Mobile UI — VerificationApplyModal (Form A — Layar Penuh Ramah Keyboard)
 * Mengikuti mobile/DESIGN.md Bagian 9 & docs/plans/active/VERIFICATION_UI_MOCKUPS.md Bagian 3:
 *  - Header berada DI LUAR KeyboardAvoidingView (stabil di Android 11–16+)
 *  - KAV hanya membungkus ScrollView + sticky bottom bar (behavior='height' di Android)
 *  - 0 raw hex, 0 emoji mentah, 100% i18n ID & EN
 */

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  newVerificationIdempotencyKey,
  SubmitVerificationResponse,
  VERIFICATION_LINKS_MAX,
  VERIFICATION_NOTE_MAX,
  verificationApi,
  VerificationCategory,
  VerificationMeResponse,
} from '../api/verification';
import { formatThousands, isStarsUnavailable, starsApi } from '../api/stars';
import { Icon } from './Icon';
import { GroupedRow, GroupedSection } from './ui/GroupedList';
import { useI18n } from '../i18n';
import { showAlert } from '../services/dialog';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import {
  buyStars,
  isStarBillingSupported,
  loadStarPrices,
  subscribeStarBilling,
} from '../services/starBilling';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../theme';
import {
  validateReferenceUrl,
  verificationErrorMessage,
} from '../utils/verificationUi';

export interface VerificationApplyModalProps {
  visible: boolean;
  data: VerificationMeResponse | null;
  onClose: () => void;
  onSubmitted: (res: SubmitVerificationResponse) => void;
  onRefreshStatus: () => Promise<void>;
  onCompleteProfile: () => void;
  onOpenStars: () => void;
}

const CATEGORIES: VerificationCategory[] = [
  'individual',
  'business',
  'community',
  'public_figure',
];

export const VerificationApplyModal: React.FC<VerificationApplyModalProps> = ({
  visible,
  data,
  onClose,
  onSubmitted,
  onRefreshStatus,
  onCompleteProfile,
  onOpenStars,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { t } = useI18n();

  const [category, setCategory] = useState<VerificationCategory>('individual');
  const [links, setLinks] = useState<string[]>(['']);
  const [note, setNote] = useState('');
  const [consentChecked, setConsentChecked] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isBuyingPlay, setIsBuyingPlay] = useState(false);
  const [playPriceText, setPlayPriceText] = useState<string | null>(null);
  const [playAccountId, setPlayAccountId] = useState<string>('');
  const [linkError, setLinkError] = useState<string | null>(null);

  const idemKeyRef = useRef<string>(newVerificationIdempotencyKey());
  const pendingAutoApplyRef = useRef(false);

  const plan = data?.plan;
  const wallet = data?.wallet;
  const elig = data?.eligibility;

  const priceStars = plan?.price_stars ?? 150;
  const durationDays = plan?.duration_days ?? 30;
  const reviewExpiryDays = plan?.review_expiry_days ?? 7;
  const balance = wallet?.balance ?? 0;
  const hasEnoughStars = balance >= priceStars;
  const shortage = Math.max(0, priceStars - balance);
  const playProductId = plan?.play_product_id || 'star_verified_30d';
  const playProductStars = plan?.play_product_stars || priceStars;

  useEffect(() => {
    if (!visible) {
      pendingAutoApplyRef.current = false;
      setIsBuyingPlay(false);
      setIsSubmitting(false);
      setLinkError(null);
      return;
    }
    idemKeyRef.current = newVerificationIdempotencyKey();
  }, [visible]);

  // Muat harga lokal Play SKU saat saldo kurang & perangkat Android
  useEffect(() => {
    if (!visible || hasEnoughStars || !isStarBillingSupported()) return;
    let active = true;
    (async () => {
      try {
        const pkgRes = await starsApi.getPackages();
        if (!active) return;
        setPlayAccountId(pkgRes.account_id || '');
        const prices = await loadStarPrices([playProductId]);
        if (!active) return;
        if (prices[playProductId]) {
          setPlayPriceText(prices[playProductId]);
        }
      } catch (err) {
        if (!isStarsUnavailable(err)) {
          // Harga lokal opsional; tombol tetap tampil dengan fallback label
        }
      }
    })();
    return () => {
      active = false;
    };
  }, [visible, hasEnoughStars, playProductId]);

  const validateAndBuildLinks = useCallback((): string[] | null => {
    const cleaned: string[] = [];
    for (const raw of links) {
      const check = validateReferenceUrl(raw);
      if (!check.valid) {
        setLinkError(t('verification.errInvalidLink'));
        return null;
      }
      if (check.normalized) cleaned.push(check.normalized);
    }
    setLinkError(null);
    return cleaned.slice(0, VERIFICATION_LINKS_MAX);
  }, [links, t]);

  const submitApplication = useCallback(async () => {
    const validLinks = validateAndBuildLinks();
    if (!validLinks) return;

    setIsSubmitting(true);
    try {
      const res = await verificationApi.apply(
        {
          category,
          reference_links: validLinks,
          note: note.trim(),
        },
        idemKeyRef.current,
      );
      onSubmitted(res);
    } catch (err) {
      showAlert(t('verification.title'), verificationErrorMessage(err, t));
    } finally {
      setIsSubmitting(false);
    }
  }, [category, note, onSubmitted, t, validateAndBuildLinks]);

  // Dengarkan hasil pembelian Play Billing; saat credited, segarkan status dan langsung ajukan
  useEffect(() => {
    if (!visible) return;
    const unsub = subscribeStarBilling((evt) => {
      if (evt.type === 'credited') {
        setIsBuyingPlay(false);
        void (async () => {
          await onRefreshStatus();
          if (pendingAutoApplyRef.current) {
            pendingAutoApplyRef.current = false;
            await submitApplication();
          }
        })();
      } else if (evt.type === 'cancelled') {
        pendingAutoApplyRef.current = false;
        setIsBuyingPlay(false);
      } else if (evt.type === 'failed') {
        pendingAutoApplyRef.current = false;
        setIsBuyingPlay(false);
        showAlert(t('verification.title'), evt.message);
      }
    });
    return unsub;
  }, [visible, onRefreshStatus, submitApplication, t]);

  const handleBuyPlayAndApply = useCallback(async () => {
    const validLinks = validateAndBuildLinks();
    if (!validLinks) return;

    if (!isStarBillingSupported() || !playAccountId) {
      onOpenStars();
      return;
    }

    pendingAutoApplyRef.current = true;
    setIsBuyingPlay(true);
    try {
      await buyStars(playProductId, playAccountId);
    } catch (err: unknown) {
      pendingAutoApplyRef.current = false;
      setIsBuyingPlay(false);
      const msg = getUserErrorMessage(err, t('verification.errGeneric'));
      showAlert(t('verification.title'), msg);
    }
  }, [onOpenStars, playAccountId, playProductId, t, validateAndBuildLinks]);

  const categoryLabel = useMemo(
    () => ({
      individual: t('verification.catIndividual'),
      business: t('verification.catBusiness'),
      community: t('verification.catCommunity'),
      public_figure: t('verification.catPublicFigure'),
    }),
    [t],
  );

  const canPressPrimary = Boolean(elig?.eligible) && consentChecked && !isSubmitting && !isBuyingPlay;

  const renderCheckRow = (ok: boolean, label: string, isLast = false, action?: React.ReactNode) => (
    <View style={[styles.eligRow, !isLast && styles.rowBorder]}>
      <View style={[styles.eligBadge, { backgroundColor: ok ? colors.tintSuccess10 : colors.tintError10 }]}>
        <Icon
          name={ok ? 'check' : 'close'}
          size={14}
          color={ok ? colors.colorOnline : colors.colorErrorText}
        />
      </View>
      <Text style={[styles.eligText, !ok && { color: colors.colorErrorText }]} numberOfLines={2}>
        {label}
      </Text>
      {action}
    </View>
  );

  const primarySubmitLabel = plan?.require_admin_review
    ? t('verification.ctaSubmitHold', { stars: formatThousands(priceStars) })
    : t('verification.ctaSubmitInstant', { stars: formatThousands(priceStars) });

  const buyPlayLabel = playPriceText
    ? t('verification.ctaBuyPlayAndApply', {
        stars: formatThousands(playProductStars),
        price: playPriceText,
      })
    : t('verification.ctaBuyPlayDefault', { stars: formatThousands(playProductStars) });

  return (
    <Modal
      visible={visible}
      animationType="slide"
      presentationStyle="fullScreen"
      statusBarTranslucent
      onRequestClose={onClose}
    >
      <View style={styles.container}>
        {/* Header STICKY di luar KeyboardAvoidingView (aturan wajib Android 11–16+) */}
        <View style={[styles.header, { paddingTop: Math.max(insets.top, spacing.sm) }]}>
          <TouchableOpacity
            onPress={onClose}
            style={styles.headerBtn}
            hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
            disabled={isSubmitting || isBuyingPlay}
          >
            <Text style={styles.cancelText}>{t('common.cancel')}</Text>
          </TouchableOpacity>
          <Text style={styles.headerTitle} numberOfLines={1}>
            {t('verification.applyHeaderTitle')}
          </Text>
          <View style={styles.headerSpacer} />
        </View>

        <KeyboardAvoidingView
          style={styles.kav}
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        >
          <ScrollView
            style={styles.scroll}
            contentContainerStyle={styles.scrollContent}
            keyboardShouldPersistTaps="handled"
            showsVerticalScrollIndicator={false}
          >
            {/* 1. Syarat Kelayakan */}
            <GroupedSection title={t('verification.sectionEligibility')}>
              {renderCheckRow(Boolean(elig?.google_linked), t('verification.eligGoogle'))}
              {renderCheckRow(
                (elig?.account_age_days ?? 0) >= (elig?.min_account_age_days ?? 7),
                t('verification.eligAge', {
                  min: elig?.min_account_age_days ?? 7,
                  actual: elig?.account_age_days ?? 0,
                }),
              )}
              {renderCheckRow(
                Boolean(elig?.profile_complete),
                t('verification.eligProfile'),
                false,
                !elig?.profile_complete ? (
                  <TouchableOpacity
                    onPress={onCompleteProfile}
                    style={styles.shortcutBtn}
                    hitSlop={{ top: 6, bottom: 6, left: 6, right: 6 }}
                  >
                    <Text style={styles.shortcutBtnText}>{t('verification.completeProfileBtn')}</Text>
                  </TouchableOpacity>
                ) : null,
              )}
              {renderCheckRow(
                Boolean(elig?.not_suspended) && Boolean(elig?.no_star_debt),
                t('verification.eligClean'),
                true,
              )}
            </GroupedSection>

            {/* 2. Kategori Akun (Wajib) */}
            <GroupedSection title={t('verification.sectionCategory')}>
              {CATEGORIES.map((cat, idx) => {
                const selected = category === cat;
                const isLast = idx === CATEGORIES.length - 1;
                return (
                  <TouchableOpacity
                    key={cat}
                    onPress={() => setCategory(cat)}
                    style={[styles.radioRow, !isLast && styles.rowBorder]}
                    activeOpacity={0.7}
                  >
                    <View style={[styles.radioOuter, selected && styles.radioOuterSelected]}>
                      {selected ? <View style={styles.radioInner} /> : null}
                    </View>
                    <Text style={styles.radioLabel}>{categoryLabel[cat]}</Text>
                  </TouchableOpacity>
                );
              })}
            </GroupedSection>

            {/* 3. Tautan Referensi (Opsional, Maks 2) */}
            <GroupedSection
              title={t('verification.sectionLinks')}
              footer={linkError || t('verification.linksHelper')}
            >
              {links.map((val, idx) => {
                const isLastInput = idx === links.length - 1 && links.length >= VERIFICATION_LINKS_MAX;
                return (
                  <View key={idx} style={[styles.inputRow, !isLastInput && styles.rowBorder]}>
                    <Icon name="link" size={16} color={colors.textMuted} />
                    <TextInput
                      style={styles.inlineInput}
                      value={val}
                      onChangeText={(txt) => {
                        setLinkError(null);
                        setLinks((prev) => prev.map((item, i) => (i === idx ? txt : item)));
                      }}
                      placeholder={t('verification.linkPlaceholder')}
                      placeholderTextColor={colors.textMuted}
                      autoCapitalize="none"
                      autoCorrect={false}
                      keyboardType="url"
                    />
                    {links.length > 1 ? (
                      <TouchableOpacity
                        onPress={() => setLinks((prev) => prev.filter((_, i) => i !== idx))}
                        hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
                      >
                        <Icon name="close" size={16} color={colors.textMuted} />
                      </TouchableOpacity>
                    ) : null}
                  </View>
                );
              })}
              {links.length < VERIFICATION_LINKS_MAX ? (
                <TouchableOpacity
                  onPress={() => setLinks((prev) => [...prev, ''])}
                  style={styles.addLinkRow}
                  activeOpacity={0.7}
                >
                  <Text style={styles.addLinkText}>{t('verification.addSecondLink')}</Text>
                </TouchableOpacity>
              ) : null}
            </GroupedSection>

            {/* 4. Catatan untuk Peninjau (Opsional) */}
            <GroupedSection title={t('verification.sectionNote')}>
              <View style={styles.noteWrap}>
                <TextInput
                  style={styles.noteInput}
                  value={note}
                  onChangeText={(txt) => setNote(txt.slice(0, VERIFICATION_NOTE_MAX))}
                  placeholder={t('verification.notePlaceholder')}
                  placeholderTextColor={colors.textMuted}
                  multiline
                  maxLength={VERIFICATION_NOTE_MAX}
                  textAlignVertical="top"
                />
                <Text style={styles.charCount}>
                  {note.length} / {VERIFICATION_NOTE_MAX}
                </Text>
              </View>
            </GroupedSection>

            {/* 5. Ringkasan Star */}
            <GroupedSection title={t('verification.sectionStarSummary')}>
              <GroupedRow
                title={t('verification.costLabel', { days: durationDays })}
                value={`${formatThousands(priceStars)} ★`}
                showChevron={false}
              />
              <GroupedRow
                title={t('verification.balanceLabel')}
                value={`${formatThousands(balance)} ★`}
                showChevron={false}
              />
              <GroupedRow
                title={t('verification.shortageLabel')}
                value={
                  hasEnoughStars
                    ? t('verification.sufficientValue')
                    : t('verification.shortageValue', { stars: formatThousands(shortage) })
                }
                valueColor={hasEnoughStars ? colors.colorOnline : colors.colorWarning}
                showChevron={false}
                isLast
              />
            </GroupedSection>

            {/* 6. Checkbox Persetujuan */}
            <TouchableOpacity
              onPress={() => setConsentChecked((v) => !v)}
              style={styles.consentRow}
              activeOpacity={0.75}
            >
              <View style={[styles.checkboxBox, consentChecked && styles.checkboxBoxChecked]}>
                {consentChecked ? <Icon name="check" size={14} color={colors.textOnAccent} /> : null}
              </View>
              <Text style={styles.consentText}>
                {t('verification.consentText', { days: reviewExpiryDays })}
              </Text>
            </TouchableOpacity>
          </ScrollView>

          {/* Sticky Bottom Action Bar */}
          <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, spacing.md) }]}>
            {hasEnoughStars ? (
              <TouchableOpacity
                onPress={submitApplication}
                disabled={!canPressPrimary}
                style={[styles.primaryBtn, !canPressPrimary && styles.btnDisabled]}
                activeOpacity={0.8}
              >
                {isSubmitting ? (
                  <ActivityIndicator size="small" color={colors.textOnAccent} />
                ) : (
                  <Text style={styles.primaryBtnText}>{primarySubmitLabel}</Text>
                )}
              </TouchableOpacity>
            ) : (
              <>
                <TouchableOpacity
                  onPress={handleBuyPlayAndApply}
                  disabled={!canPressPrimary}
                  style={[styles.primaryBtn, !canPressPrimary && styles.btnDisabled]}
                  activeOpacity={0.8}
                >
                  {isBuyingPlay || isSubmitting ? (
                    <View style={styles.loadingInline}>
                      <ActivityIndicator size="small" color={colors.textOnAccent} />
                      <Text style={styles.primaryBtnText}>{t('verification.playProcessing')}</Text>
                    </View>
                  ) : (
                    <Text style={styles.primaryBtnText}>{buyPlayLabel}</Text>
                  )}
                </TouchableOpacity>

                <TouchableOpacity
                  onPress={onOpenStars}
                  disabled={isBuyingPlay || isSubmitting}
                  style={styles.secondaryBtn}
                  activeOpacity={0.75}
                >
                  <Text style={styles.secondaryBtnText}>{t('verification.ctaAddRegularStars')}</Text>
                </TouchableOpacity>
              </>
            )}
          </View>
        </KeyboardAvoidingView>
      </View>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: spacing.md,
      paddingBottom: spacing.sm + 2,
      backgroundColor: colors.bgSurface,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
    },
    headerBtn: {
      minWidth: 64,
      minHeight: 44,
      justifyContent: 'center',
    },
    cancelText: {
      fontSize: 16,
      color: colors.accentPrimary,
      fontWeight: '500',
    },
    headerTitle: {
      flex: 1,
      textAlign: 'center',
      fontSize: 17,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    headerSpacer: {
      minWidth: 64,
    },
    kav: {
      flex: 1,
    },
    scroll: {
      flex: 1,
    },
    scrollContent: {
      paddingTop: spacing.md,
      paddingBottom: spacing.xl,
    },
    rowBorder: {
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
    },
    eligRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 4,
      minHeight: 44,
      gap: spacing.sm + 2,
    },
    eligBadge: {
      width: 26,
      height: 26,
      borderRadius: radius.full,
      alignItems: 'center',
      justifyContent: 'center',
    },
    eligText: {
      flex: 1,
      fontSize: 14,
      color: colors.textPrimary,
    },
    shortcutBtn: {
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: 6,
      borderRadius: radius.full,
      backgroundColor: colors.tintAccent10,
    },
    shortcutBtnText: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.accentPrimary,
    },
    radioRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 4,
      minHeight: 48,
      gap: spacing.sm + 4,
    },
    radioOuter: {
      width: 20,
      height: 20,
      borderRadius: radius.full,
      borderWidth: 2,
      borderColor: colors.textMuted,
      alignItems: 'center',
      justifyContent: 'center',
    },
    radioOuterSelected: {
      borderColor: colors.accentPrimary,
    },
    radioInner: {
      width: 10,
      height: 10,
      borderRadius: radius.full,
      backgroundColor: colors.accentPrimary,
    },
    radioLabel: {
      fontSize: 15,
      color: colors.textPrimary,
      fontWeight: '500',
    },
    inputRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      minHeight: 48,
      gap: spacing.sm,
    },
    inlineInput: {
      flex: 1,
      fontSize: 15,
      color: colors.textPrimary,
      paddingVertical: spacing.sm + 2,
    },
    addLinkRow: {
      paddingHorizontal: spacing.md,
      minHeight: 44,
      justifyContent: 'center',
    },
    addLinkText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.accentPrimary,
    },
    noteWrap: {
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm,
    },
    noteInput: {
      minHeight: 78,
      fontSize: 15,
      color: colors.textPrimary,
    },
    charCount: {
      alignSelf: 'flex-end',
      fontSize: 12,
      color: colors.textMuted,
      marginTop: 4,
    },
    consentRow: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      marginHorizontal: spacing.md,
      marginTop: spacing.xs,
      marginBottom: spacing.md,
      gap: spacing.sm + 2,
      minHeight: 44,
    },
    checkboxBox: {
      width: 22,
      height: 22,
      borderRadius: 6,
      borderWidth: 2,
      borderColor: colors.textMuted,
      alignItems: 'center',
      justifyContent: 'center',
      marginTop: 2,
    },
    checkboxBoxChecked: {
      backgroundColor: colors.accentFill,
      borderColor: colors.accentFill,
    },
    consentText: {
      flex: 1,
      fontSize: 13,
      lineHeight: 19,
      color: colors.textSecondary,
    },
    footer: {
      backgroundColor: colors.bgSurface,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: colors.borderSubtle,
      paddingHorizontal: spacing.md,
      paddingTop: spacing.sm + 2,
      gap: spacing.sm,
    },
    primaryBtn: {
      minHeight: 48,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 2,
    },
    btnDisabled: {
      opacity: 0.45,
    },
    primaryBtnText: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textOnAccent,
      textAlign: 'center',
    },
    loadingInline: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
    },
    secondaryBtn: {
      minHeight: 44,
      borderRadius: radius.md,
      backgroundColor: colors.bgInput,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.md,
    },
    secondaryBtnText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
  });
