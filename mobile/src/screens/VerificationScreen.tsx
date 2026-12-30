/**
 * WuzzChat Mobile UI — VerificationScreen (Centang Biru / Account Verification)
 * Mengikuti mobile/DESIGN.md Bagian 9 (Telegram Modern):
 *  - ProfileHeroBackdrop + Avatar 88dp + live preview VerifiedBadge + pil status
 *  - Semua 6 state utama: none, pending_review, active (berbayar/H-3/permanen), pending_rereview, rejected, revoked
 *  - 0 raw hex, 0 emoji mentah, 100% i18n ID & EN
 */

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  AppState,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  newVerificationIdempotencyKey,
  SubmitVerificationResponse,
  verificationApi,
  VerificationCategory,
  VerificationMeResponse,
} from '../api/verification';
import { formatThousands } from '../api/stars';
import { Avatar } from '../components/Avatar';
import { EditProfileModal } from '../components/EditProfileModal';
import { Icon } from '../components/Icon';
import { GroupedRow, GroupedSection } from '../components/ui/GroupedList';
import { ProfileHeroBackdrop } from '../components/ui/ProfileHeroBackdrop';
import { VerificationApplyModal } from '../components/VerificationApplyModal';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { useAuth } from '../context/AuthContext';
import { formatCalendarDate, useI18n } from '../i18n';
import { showAlert } from '../services/dialog';
import { isAbortedByCaller } from '../utils/errorNormalizer';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../theme';
import {
  formatRemainingCooldown,
  verificationErrorMessage,
} from '../utils/verificationUi';

export interface VerificationScreenProps {
  onBack: () => void;
  onOpenStars: () => void;
}

export const VerificationScreen: React.FC<VerificationScreenProps> = ({
  onBack,
  onOpenStars,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { t, language } = useI18n();
  const { user, updateCurrentUser } = useAuth();

  const [data, setData] = useState<VerificationMeResponse | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [isMutating, setIsMutating] = useState(false);
  const [applyVisible, setApplyVisible] = useState(false);
  const [editProfileVisible, setEditProfileVisible] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);

  const abortRef = useRef<AbortController | null>(null);
  const hasDataRef = useRef(false);

  const loadStatus = useCallback(
    async (opts?: { silent?: boolean }) => {
      abortRef.current?.abort();
      const ctrl = new AbortController();
      abortRef.current = ctrl;
      if (!opts?.silent && !hasDataRef.current) setIsLoading(true);
      try {
        const res = await verificationApi.getStatus(ctrl.signal);
        hasDataRef.current = true;
        setData(res);
        setLoadError(null);
      } catch (err: unknown) {
        if (isAbortedByCaller(err) || (err as { name?: string } | null)?.name === 'AbortError') return;
        setLoadError(verificationErrorMessage(err, t));
      } finally {
        setIsLoading(false);
        setIsRefreshing(false);
      }
    },
    [t],
  );

  useEffect(() => {
    void loadStatus();
    return () => {
      abortRef.current?.abort();
    };
  }, []);

  useEffect(() => {
    const sub = AppState.addEventListener('change', (nextState) => {
      if (nextState === 'active') {
        void loadStatus({ silent: true });
      }
    });
    return () => sub.remove();
  }, [loadStatus]);

  const handleRefresh = useCallback(() => {
    setIsRefreshing(true);
    void loadStatus({ silent: true });
  }, [loadStatus]);

  const verif = data?.verification;
  const plan = data?.plan;
  const uiFlags = data?.ui_flags;
  const activeApp = data?.active_application;
  const lastApp = data?.last_application;
  const wallet = data?.wallet;

  const isPendingReview = activeApp?.status === 'pending_review' && activeApp?.kind !== 'profile_rereview';
  const isPendingReReview = verif?.status === 'pending_rereview';
  const isActive = verif?.status === 'active';
  const isRejected = !isActive && !isPendingReview && !isPendingReReview && lastApp?.status === 'rejected';
  const isRevoked = !isActive && !isPendingReview && !isPendingReReview && verif?.status === 'revoked';

  const cooldownText = useMemo(
    () => formatRemainingCooldown(verif?.cooldown_until, t),
    [verif?.cooldown_until, t],
  );

  const categoryLabel = useCallback(
    (cat?: VerificationCategory | string) => {
      switch (cat) {
        case 'business':
          return t('verification.catBusiness');
        case 'community':
          return t('verification.catCommunity');
        case 'public_figure':
          return t('verification.catPublicFigure');
        default:
          return t('verification.catIndividual');
      }
    },
    [t],
  );

  const formatDate = useCallback(
    (iso?: string | null) => {
      if (!iso) return '-';
      const d = new Date(iso);
      if (isNaN(d.getTime())) return '-';
      return formatCalendarDate(d, language);
    },
    [language],
  );

  const pillConfig = useMemo(() => {
    if (isActive && verif?.is_permanent) {
      return { text: t('verification.pillPermanent'), bg: colors.tintSuccess10, fg: colors.colorOnline };
    }
    if (isActive) {
      return { text: t('verification.pillActive'), bg: colors.tintSuccess10, fg: colors.colorOnline };
    }
    if (isPendingReview) {
      return { text: t('verification.pillPending'), bg: colors.tintWarning10, fg: colors.colorWarning };
    }
    if (isPendingReReview) {
      return { text: t('verification.pillReReview'), bg: colors.tintWarning10, fg: colors.colorWarning };
    }
    if (isRejected) {
      return { text: t('verification.pillRejected'), bg: colors.tintError10, fg: colors.colorErrorText };
    }
    if (isRevoked) {
      return { text: t('verification.pillRevoked'), bg: colors.tintError10, fg: colors.colorErrorText };
    }
    if (verif?.status === 'expired') {
      return { text: t('verification.pillExpired'), bg: colors.bgInput, fg: colors.textSecondary };
    }
    return { text: t('verification.pillNone'), bg: colors.bgInput, fg: colors.textSecondary };
  }, [colors, isActive, isPendingReReview, isPendingReview, isRejected, isRevoked, t, verif?.is_permanent, verif?.status]);

  const handleCancelPending = useCallback(() => {
    if (!activeApp) return;
    const stars = formatThousands(activeApp.stars_amount);
    showAlert(
      t('verification.cancelConfirmTitle'),
      t('verification.cancelConfirmBody', { stars }),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('verification.cancelConfirmYes'),
          style: 'destructive',
          onPress: async () => {
            setIsMutating(true);
            try {
              const res = await verificationApi.cancelApplication(activeApp.id);
              await loadStatus({ silent: true });
              showAlert(
                t('verification.title'),
                t('verification.cancelSuccess', { stars: formatThousands(res.refunded_stars) }),
              );
            } catch (err) {
              showAlert(t('verification.title'), verificationErrorMessage(err, t));
            } finally {
              setIsMutating(false);
            }
          },
        },
      ],
    );
  }, [activeApp, loadStatus, t]);

  const handleRenew = useCallback(async () => {
    const price = plan?.price_stars ?? 150;
    const balance = wallet?.balance ?? 0;
    if (balance < price) {
      onOpenStars();
      return;
    }
    setIsMutating(true);
    try {
      await verificationApi.renew(newVerificationIdempotencyKey());
      await loadStatus({ silent: true });
      if (user) {
        updateCurrentUser({ ...user, is_verified: true });
      }
      showAlert(
        t('verification.title'),
        t('verification.renewSuccess', { days: plan?.duration_days ?? 30 }),
      );
    } catch (err) {
      showAlert(t('verification.title'), verificationErrorMessage(err, t));
    } finally {
      setIsMutating(false);
    }
  }, [loadStatus, onOpenStars, plan?.duration_days, plan?.price_stars, t, updateCurrentUser, user, wallet?.balance]);

  const handleSubmitted = useCallback(
    (res: SubmitVerificationResponse) => {
      setApplyVisible(false);
      void loadStatus({ silent: true });
      if (res.instant && user) {
        updateCurrentUser({ ...user, is_verified: true });
      }
      showAlert(
        t('verification.title'),
        res.instant
          ? t('verification.applySuccessInstant')
          : t('verification.applySuccessPending', { stars: formatThousands(res.stars_charged) }),
      );
    },
    [loadStatus, t, updateCurrentUser, user],
  );

  const showLiveBadgePreview = isActive || (!isPendingReview && !isPendingReReview && !isRejected && !isRevoked);

  return (
    <View style={styles.container}>
      <ScrollView
        style={styles.scroll}
        contentContainerStyle={{ paddingBottom: Math.max(insets.bottom, spacing.xl) }}
        refreshControl={
          <RefreshControl
            refreshing={isRefreshing}
            onRefresh={handleRefresh}
            tintColor={colors.accentPrimary}
          />
        }
        showsVerticalScrollIndicator={false}
      >
        {/* Hero Atmosfer Telegram Modern */}
        <View style={[styles.heroWrap, { paddingTop: insets.top }]}>
          <ProfileHeroBackdrop height={260} />

          {/* Top Bar Transparan */}
          <View style={styles.topBar}>
            <TouchableOpacity
              onPress={onBack}
              style={styles.backBtn}
              hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
            >
              <Icon name="back" size={24} color={colors.textPrimary} />
            </TouchableOpacity>
            <Text style={styles.topBarTitle}>{t('verification.title')}</Text>
            <View style={styles.topBarSpacer} />
          </View>

          <View style={styles.heroCenter}>
            <View style={styles.avatarRing}>
              <Avatar
                avatarUrl={user?.avatar_url}
                name={user?.display_name || user?.username || 'User'}
                size={88}
                shape="circle"
              />
            </View>
            <View style={styles.nameRow}>
              <Text style={styles.heroName} numberOfLines={1}>
                {user?.display_name || user?.username || ''}
              </Text>
              {showLiveBadgePreview ? <VerifiedBadge size={18} /> : null}
            </View>
            {user?.username ? (
              <Text style={styles.heroUsername}>@{user.username}</Text>
            ) : null}
            <View style={[styles.statusPill, { backgroundColor: pillConfig.bg }]}>
              <Text style={[styles.statusPillText, { color: pillConfig.fg }]}>{pillConfig.text}</Text>
            </View>
          </View>
        </View>

        {isLoading ? (
          <View style={styles.centerBox}>
            <ActivityIndicator size="large" color={colors.accentPrimary} />
          </View>
        ) : loadError && !data ? (
          <View style={styles.errorBox}>
            <Text style={styles.errorText}>{loadError}</Text>
            <TouchableOpacity onPress={() => void loadStatus()} style={styles.retryBtn}>
              <Text style={styles.retryBtnText}>{t('common.retry')}</Text>
            </TouchableOpacity>
          </View>
        ) : (
          <>
            {/* STATE: PENDING REVIEW */}
            {isPendingReview && activeApp ? (
              <>
                <GroupedSection title={t('verification.sectionProgress')}>
                  <View style={[styles.stepRow, styles.rowBorder]}>
                    <View style={[styles.stepDot, { backgroundColor: colors.tintSuccess10 }]}>
                      <Icon name="check" size={14} color={colors.colorOnline} />
                    </View>
                    <View style={styles.stepBody}>
                      <Text style={styles.stepTitle}>{t('verification.step1Title')}</Text>
                      <Text style={styles.stepSub}>
                        {t('verification.step1Sub', { stars: formatThousands(activeApp.stars_amount) })}
                      </Text>
                    </View>
                  </View>

                  <View style={[styles.stepRow, styles.rowBorder]}>
                    <View style={[styles.stepDot, { backgroundColor: colors.tintWarning10 }]}>
                      <Icon name="clock" size={14} color={colors.colorWarning} />
                    </View>
                    <View style={styles.stepBody}>
                      <Text style={styles.stepTitle}>{t('verification.step2Title')}</Text>
                      <Text style={styles.stepSub}>
                        {activeApp.expires_at
                          ? t('verification.step2Sub', { date: formatDate(activeApp.expires_at) })
                          : t('verification.step2SubNoDate')}
                      </Text>
                    </View>
                  </View>

                  <View style={styles.stepRow}>
                    <View style={[styles.stepDot, { backgroundColor: colors.bgInput }]}>
                      <Icon name="checkCircle" size={14} color={colors.textMuted} />
                    </View>
                    <View style={styles.stepBody}>
                      <Text style={[styles.stepTitle, { color: colors.textMuted }]}>
                        {t('verification.step3Title', { days: activeApp.duration_days || 30 })}
                      </Text>
                    </View>
                  </View>
                </GroupedSection>

                <GroupedSection title={t('verification.sectionSummary')}>
                  <GroupedRow
                    title={t('verification.summaryCategory')}
                    value={categoryLabel(activeApp.category)}
                    showChevron={false}
                  />
                  <GroupedRow
                    title={t('verification.summaryLinks')}
                    value={
                      activeApp.evidence?.length
                        ? activeApp.evidence.map((e) => e.url).join(', ')
                        : t('verification.summaryNoLinks')
                    }
                    showChevron={false}
                  />
                  <GroupedRow
                    title={t('verification.summaryHeldStars')}
                    value={`${formatThousands(activeApp.stars_amount)} ★`}
                    showChevron={false}
                    isLast
                  />
                </GroupedSection>

                <View style={styles.ctaPad}>
                  <TouchableOpacity
                    onPress={handleCancelPending}
                    disabled={isMutating}
                    style={styles.dangerOutlineBtn}
                    activeOpacity={0.8}
                  >
                    {isMutating ? (
                      <ActivityIndicator size="small" color={colors.colorErrorText} />
                    ) : (
                      <Text style={styles.dangerOutlineText}>
                        {t('verification.ctaCancelApp', {
                          stars: formatThousands(activeApp.stars_amount),
                        })}
                      </Text>
                    )}
                  </TouchableOpacity>
                </View>
              </>
            ) : null}

            {/* STATE: PENDING RE-REVIEW */}
            {isPendingReReview ? (
              <View style={styles.warningCard}>
                <View style={styles.bannerHeader}>
                  <Icon name="alert" size={18} color={colors.colorWarning} />
                  <Text style={[styles.bannerTitle, { color: colors.colorWarning }]}>
                    {t('verification.reReviewBannerTitle')}
                  </Text>
                </View>
                <Text style={styles.bannerBody}>{t('verification.reReviewBannerBody')}</Text>
                {activeApp?.prev_display_name || activeApp?.new_display_name ? (
                  <Text style={styles.diffText}>
                    "{activeApp.prev_display_name || '-'}" → "{activeApp.new_display_name || '-'}"
                  </Text>
                ) : null}
                {verif && verif.days_remaining > 0 ? (
                  <Text style={styles.bannerMuted}>
                    {t('verification.reReviewSafeDays', { days: verif.days_remaining })}
                  </Text>
                ) : null}
              </View>
            ) : null}

            {/* STATE: ACTIVE */}
            {isActive && verif ? (
              <>
                {verif.is_expiring_soon && !verif.is_permanent ? (
                  <View style={styles.warningCard}>
                    <View style={styles.bannerHeader}>
                      <Icon name="alert" size={18} color={colors.colorWarning} />
                      <Text style={[styles.bannerTitle, { color: colors.colorWarning }]}>
                        {t('verification.expiringBannerTitle', { days: verif.days_remaining })}
                      </Text>
                    </View>
                    <Text style={styles.bannerBody}>{t('verification.expiringBannerBody')}</Text>
                  </View>
                ) : null}

                <GroupedSection title={t('verification.sectionMembership')}>
                  <GroupedRow
                    title={t('verification.fieldTrack')}
                    value={
                      verif.is_permanent
                        ? t('verification.trackManual')
                        : t('verification.trackPaidStar')
                    }
                    showChevron={false}
                    isLast={verif.is_permanent}
                  />
                  {!verif.is_permanent ? (
                    <>
                      <GroupedRow
                        title={t('verification.fieldActiveSince')}
                        value={formatDate(verif.verified_at)}
                        showChevron={false}
                      />
                      <GroupedRow
                        title={t('verification.fieldValidUntil')}
                        value={formatDate(verif.verified_until)}
                        showChevron={false}
                      />
                      <GroupedRow
                        title={t('verification.fieldRemaining')}
                        value={t('verification.daysCount', { days: verif.days_remaining })}
                        valueColor={verif.is_expiring_soon ? colors.colorWarning : colors.accentPrimary}
                        showChevron={false}
                        isLast
                      />
                    </>
                  ) : null}
                </GroupedSection>

                {!verif.is_permanent && uiFlags?.paid_registration_enabled ? (
                  <View style={styles.ctaPad}>
                    <TouchableOpacity
                      onPress={() => void handleRenew()}
                      disabled={isMutating || !verif.can_instant_renew}
                      style={[
                        styles.primaryBtn,
                        (isMutating || !verif.can_instant_renew) && styles.btnDisabled,
                      ]}
                      activeOpacity={0.8}
                    >
                      {isMutating ? (
                        <ActivityIndicator size="small" color={colors.textOnAccent} />
                      ) : (
                        <Text style={styles.primaryBtnText}>
                          {t('verification.ctaRenew', {
                            days: plan?.duration_days ?? 30,
                            stars: formatThousands(plan?.price_stars ?? 150),
                          })}
                        </Text>
                      )}
                    </TouchableOpacity>
                    <Text style={styles.renewHint}>
                      {t('verification.renewNote', {
                        remaining: verif.days_remaining,
                        total: verif.days_remaining + (plan?.duration_days ?? 30),
                      })}
                    </Text>
                  </View>
                ) : null}

                <GroupedSection title={t('verification.sectionProfileRules')}>
                  <View style={styles.infoRow}>
                    <Icon name="info" size={18} color={colors.accentPrimary} />
                    <Text style={styles.infoRowText}>{t('verification.profileRulesBody')}</Text>
                  </View>
                </GroupedSection>
              </>
            ) : null}

            {/* STATE: NONE / EXPIRED / REJECTED / REVOKED */}
            {!isActive && !isPendingReview && !isPendingReReview ? (
              <>
                {isRejected || isRevoked ? (
                  <View style={styles.errorCard}>
                    <View style={styles.bannerHeader}>
                      <Icon name="ban" size={18} color={colors.colorErrorText} />
                      <Text style={[styles.bannerTitle, { color: colors.colorErrorText }]}>
                        {isRevoked
                          ? t('verification.revokedTitle')
                          : t('verification.rejectedTitle')}
                      </Text>
                    </View>
                    {(isRevoked ? verif?.revoke_reason : lastApp?.review_note) ? (
                      <Text style={styles.bannerBody}>
                        {t('verification.reasonPrefix', {
                          reason: (isRevoked ? verif?.revoke_reason : lastApp?.review_note) ?? '',
                        })}
                      </Text>
                    ) : null}
                    {isRejected && lastApp && lastApp.stars_amount > 0 ? (
                      <View style={styles.inlineIconNote}>
                        <Icon name="check" size={14} color={colors.colorOnline} />
                        <Text style={[styles.bannerMuted, { color: colors.colorOnline }]}>
                          {t('verification.rejectedRefundNote', {
                            stars: formatThousands(lastApp.stars_amount),
                          })}
                        </Text>
                      </View>
                    ) : null}
                    {cooldownText ? (
                      <Text style={styles.bannerMuted}>
                        {t('verification.cooldownWaitNote', { remaining: cooldownText })}
                      </Text>
                    ) : null}
                  </View>
                ) : null}

                <GroupedSection title={t('verification.sectionChooseTrack')}>
                  {uiFlags?.paid_registration_enabled ? (
                    <View style={styles.trackCardInner}>
                      <View style={styles.trackHeaderRow}>
                        <View style={[styles.trackIconBox, { backgroundColor: colors.tintAccent10 }]}>
                          <Icon name="checkCircle" size={20} color={colors.accentPrimary} />
                        </View>
                        <View style={styles.trackHeaderBody}>
                          <Text style={styles.trackTitle}>{t('verification.paidTrackTitle')}</Text>
                          <Text style={styles.trackSub}>
                            {t('verification.paidTrackSubtitle', {
                              stars: formatThousands(plan?.price_stars ?? 150),
                              days: plan?.duration_days ?? 30,
                            })}
                          </Text>
                        </View>
                        <View style={[styles.availPill, { backgroundColor: colors.tintAccent10 }]}>
                          <Text style={[styles.availPillText, { color: colors.accentPrimary }]}>
                            {t('verification.paidTrackAvailable')}
                          </Text>
                        </View>
                      </View>

                      <View style={styles.benefitList}>
                        {[
                          t('verification.paidBenefit1'),
                          t('verification.paidBenefit2'),
                          t('verification.paidBenefit3'),
                        ].map((b, i) => (
                          <View key={i} style={styles.benefitItem}>
                            <Icon name="check" size={15} color={colors.accentPrimary} />
                            <Text style={styles.benefitText}>{b}</Text>
                          </View>
                        ))}
                      </View>

                      <TouchableOpacity
                        onPress={() => setApplyVisible(true)}
                        disabled={Boolean(cooldownText)}
                        style={[styles.primaryBtn, Boolean(cooldownText) && styles.btnDisabled]}
                        activeOpacity={0.8}
                      >
                        <Text style={styles.primaryBtnText}>
                          {isRejected || isRevoked
                            ? t('verification.ctaReapply')
                            : t('verification.ctaContinueApply')}
                        </Text>
                      </TouchableOpacity>
                    </View>
                  ) : (
                    <View style={styles.infoRow}>
                      <Icon name="info" size={18} color={colors.textMuted} />
                      <Text style={styles.infoRowText}>{t('verification.closedNotice')}</Text>
                    </View>
                  )}
                </GroupedSection>

                {uiFlags?.show_free_coming_soon ? (
                  <GroupedSection>
                    <View style={[styles.trackCardInner, { opacity: 0.72 }]}>
                      <View style={styles.trackHeaderRow}>
                        <View style={[styles.trackIconBox, { backgroundColor: colors.bgInput }]}>
                          <Icon name="shield" size={20} color={colors.textMuted} />
                        </View>
                        <View style={styles.trackHeaderBody}>
                          <Text style={styles.trackTitle}>{t('verification.freeTrackTitle')}</Text>
                        </View>
                        <View style={[styles.availPill, { backgroundColor: colors.bgInput }]}>
                          <Text style={[styles.availPillText, { color: colors.textMuted }]}>
                            {t('verification.freeTrackComingSoon')}
                          </Text>
                        </View>
                      </View>
                      <Text style={styles.freeDesc}>{t('verification.freeTrackDesc')}</Text>
                    </View>
                  </GroupedSection>
                ) : null}
              </>
            ) : null}
          </>
        )}
      </ScrollView>

      <VerificationApplyModal
        visible={applyVisible}
        data={data}
        onClose={() => setApplyVisible(false)}
        onSubmitted={handleSubmitted}
        onRefreshStatus={() => loadStatus({ silent: true })}
        onCompleteProfile={() => {
          setApplyVisible(false);
          setEditProfileVisible(true);
        }}
        onOpenStars={() => {
          setApplyVisible(false);
          onOpenStars();
        }}
      />

      {user ? (
        <EditProfileModal
          visible={editProfileVisible}
          onClose={() => setEditProfileVisible(false)}
          currentDisplayName={user.display_name || ''}
          currentUsername={user.username || ''}
          currentAvatarUrl={user.avatar_url}
          currentBio={user.bio}
          currentRole={user.role}
          currentIsPrivateAccount={user.is_private_account}
          currentMetadata={user.metadata}
          onProfileUpdated={(updated) => {
            updateCurrentUser(updated);
            void loadStatus({ silent: true });
          }}
        />
      ) : null}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    scroll: {
      flex: 1,
    },
    heroWrap: {
      position: 'relative',
      paddingBottom: spacing.lg,
    },
    topBar: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: spacing.sm,
      height: 48,
    },
    backBtn: {
      width: 44,
      height: 44,
      alignItems: 'center',
      justifyContent: 'center',
    },
    topBarTitle: {
      fontSize: 17,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    topBarSpacer: {
      width: 44,
    },
    heroCenter: {
      alignItems: 'center',
      paddingHorizontal: spacing.lg,
      marginTop: spacing.xs,
    },
    avatarRing: {
      padding: 3,
      borderRadius: radius.full,
      backgroundColor: colors.bgSurface,
      marginBottom: spacing.sm + 2,
    },
    nameRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      maxWidth: '90%',
    },
    heroName: {
      fontSize: 20,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    heroUsername: {
      fontSize: 14,
      color: colors.textSecondary,
      marginTop: 2,
    },
    statusPill: {
      marginTop: spacing.sm + 2,
      paddingHorizontal: spacing.md,
      paddingVertical: 5,
      borderRadius: radius.full,
    },
    statusPillText: {
      fontSize: 12,
      fontWeight: '700',
    },
    centerBox: {
      paddingVertical: spacing.xl * 2,
      alignItems: 'center',
    },
    errorBox: {
      margin: spacing.md,
      padding: spacing.md,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      alignItems: 'center',
      gap: spacing.sm,
    },
    errorText: {
      fontSize: 14,
      color: colors.colorErrorText,
      textAlign: 'center',
    },
    retryBtn: {
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.xs + 4,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
    },
    retryBtnText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textOnAccent,
    },
    rowBorder: {
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
    },
    stepRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 4,
      gap: spacing.sm + 4,
    },
    stepDot: {
      width: 28,
      height: 28,
      borderRadius: radius.full,
      alignItems: 'center',
      justifyContent: 'center',
    },
    stepBody: {
      flex: 1,
    },
    stepTitle: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    stepSub: {
      fontSize: 12,
      color: colors.textSecondary,
      marginTop: 2,
    },
    ctaPad: {
      marginHorizontal: spacing.md,
      marginBottom: spacing.md,
      gap: spacing.xs + 2,
    },
    primaryBtn: {
      minHeight: 48,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.md,
    },
    primaryBtnText: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    btnDisabled: {
      opacity: 0.45,
    },
    dangerOutlineBtn: {
      minHeight: 46,
      borderRadius: radius.md,
      backgroundColor: colors.tintError10,
      borderWidth: 1,
      borderColor: colors.colorErrorText,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.md,
    },
    dangerOutlineText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.colorErrorText,
    },
    renewHint: {
      fontSize: 12,
      color: colors.textSecondary,
      textAlign: 'center',
    },
    warningCard: {
      marginHorizontal: spacing.md,
      marginBottom: spacing.md,
      padding: spacing.md,
      borderRadius: radius.md,
      backgroundColor: colors.tintWarning10,
      gap: spacing.xs + 2,
    },
    errorCard: {
      marginHorizontal: spacing.md,
      marginBottom: spacing.md,
      padding: spacing.md,
      borderRadius: radius.md,
      backgroundColor: colors.tintError10,
      gap: spacing.xs + 2,
    },
    bannerHeader: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs + 2,
    },
    bannerTitle: {
      fontSize: 14,
      fontWeight: '700',
    },
    bannerBody: {
      fontSize: 13,
      lineHeight: 19,
      color: colors.textPrimary,
    },
    bannerMuted: {
      fontSize: 12,
      color: colors.textSecondary,
    },
    diffText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
      marginVertical: 2,
    },
    inlineIconNote: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
    },
    infoRow: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      padding: spacing.md,
      gap: spacing.sm + 2,
    },
    infoRowText: {
      flex: 1,
      fontSize: 13,
      lineHeight: 19,
      color: colors.textSecondary,
    },
    trackCardInner: {
      padding: spacing.md,
      gap: spacing.md,
    },
    trackHeaderRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm + 2,
    },
    trackIconBox: {
      width: 38,
      height: 38,
      borderRadius: 10,
      alignItems: 'center',
      justifyContent: 'center',
    },
    trackHeaderBody: {
      flex: 1,
    },
    trackTitle: {
      fontSize: 16,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    trackSub: {
      fontSize: 13,
      color: colors.textSecondary,
      marginTop: 2,
    },
    availPill: {
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: 4,
      borderRadius: radius.full,
    },
    availPillText: {
      fontSize: 12,
      fontWeight: '700',
    },
    benefitList: {
      gap: spacing.xs + 4,
    },
    benefitItem: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: spacing.sm,
    },
    benefitText: {
      flex: 1,
      fontSize: 13,
      lineHeight: 19,
      color: colors.textPrimary,
    },
    freeDesc: {
      fontSize: 13,
      lineHeight: 19,
      color: colors.textSecondary,
    },
  });
