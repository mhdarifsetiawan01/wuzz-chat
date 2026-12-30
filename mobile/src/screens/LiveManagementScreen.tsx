/**
 * LiveManagementScreen — Dashboard Manajemen Streaming bergaya Telegram Modern (mobile/DESIGN.md §9).
 * Menampilkan kuota slot sesi terjeda + pembelian slot Star, tab Aktif & Jeda (Lanjutkan / Akhiri),
 * tab Riwayat, dan tab Laporan per Host/Admin.
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import {
  ActivityIndicator,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import {
  generateLiveIdempotencyKey,
  liveApi,
  LiveDashboardData,
  LiveDashboardSession,
} from '../api/live';
import { Icon } from '../components/Icon';
import { HostReportCard } from '../components/live/HostReportCard';
import { GroupedRow, GroupedSection } from '../components/ui/GroupedList';
import { useAuth } from '../context/AuthContext';
import { useLive } from '../context/LiveContext';
import { showAlert } from '../services/dialog';
import { showLivePermissionFailure } from '../services/liveMediaPermissions';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../theme';
import { formatLiveDuration } from '../utils/liveSession';

type DashboardTab = 'active' | 'history' | 'hosts';

export interface LiveManagementScreenProps {
  onBack: () => void;
  onOpenLiveRoom: () => void;
  onOpenStarsWallet?: () => void;
}

const confirmAction = (opts: {
  title: string;
  message: string;
  confirmText: string;
  cancelText?: string;
  destructive?: boolean;
}): Promise<boolean> =>
  new Promise((resolve) => {
    showAlert(opts.title, opts.message, [
      { text: opts.cancelText || 'Batal', style: 'cancel', onPress: () => resolve(false) },
      {
        text: opts.confirmText,
        style: opts.destructive ? 'destructive' : 'default',
        emphasized: !opts.destructive,
        onPress: () => resolve(true),
      },
    ]);
  });

export const LiveManagementScreen: React.FC<LiveManagementScreenProps> = ({
  onBack,
  onOpenLiveRoom,
  onOpenStarsWallet,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const { user } = useAuth();
  const { joinLiveSession, resumeLiveSession } = useLive();

  const [tab, setTab] = useState<DashboardTab>('active');
  const [data, setData] = useState<LiveDashboardData | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const mountedRef = useRef(true);
  const loadGenRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      loadGenRef.current += 1;
    };
  }, []);

  const loadDashboard = useCallback(async (isRefresh = false) => {
    const gen = ++loadGenRef.current;
    if (isRefresh) setRefreshing(true);
    else setLoading(true);
    setLoadError(null);
    try {
      const res = await liveApi.getDashboard({ limit: 80 });
      if (!mountedRef.current || gen !== loadGenRef.current) return;
      setData(res);
    } catch (err: any) {
      if (!mountedRef.current || gen !== loadGenRef.current) return;
      const msg = getUserErrorMessage(err, 'Tidak dapat memuat data manajemen Live.');
      setLoadError(msg);
      if (isRefresh) {
        showAlert('Gagal Memuat Dashboard', msg);
      }
    } finally {
      if (mountedRef.current && gen === loadGenRef.current) {
        setLoading(false);
        setRefreshing(false);
      }
    }
  }, []);

  useEffect(() => {
    void loadDashboard(false);
  }, [loadDashboard]);

  const handleBuySlot = async () => {
    if (!data || busyId) return;
    const price = data.slot_quota.extra_slot_price_stars;
    const ok = await confirmAction({
      title: 'Tambah +1 Slot Sesi Jeda?',
      message: `Saldo Star Anda akan dipotong ${price} Star untuk menambah 1 slot sesi terjeda secara permanen.`,
      confirmText: `Beli (${price} Star)`,
      cancelText: 'Batal',
    });
    if (!ok) return;

    setBusyId('buy_slot');
    try {
      const res = await liveApi.purchasePausedSlot(1, generateLiveIdempotencyKey());
      showAlert(
        'Slot Ditambahkan',
        `Kuota sesi jeda Anda kini ${res.total_slot_limit} slot. Sisa saldo: ${res.balance} Star.`
      );
      await loadDashboard(true);
    } catch (err: any) {
      const code = err?.code || err?.data?.code;
      if (code === 'insufficient_stars' && onOpenStarsWallet) {
        const goTopup = await confirmAction({
          title: 'Saldo Star Kurang',
          message: `Anda membutuhkan ${price} Star. Buka Dompet Star untuk mengisi ulang?`,
          confirmText: 'Buka Dompet Star',
          cancelText: 'Tutup',
        });
        if (goTopup) onOpenStarsWallet();
      } else {
        showAlert('Gagal Membeli Slot', getUserErrorMessage(err, 'Tidak dapat membeli slot tambahan.'));
      }
    } finally {
      setBusyId(null);
    }
  };

  const handleResume = async (sess: LiveDashboardSession) => {
    if (busyId) return;
    setBusyId(`resume:${sess.id}`);
    try {
      if (sess.status === 'live') {
        await joinLiveSession(sess.id);
      } else {
        await resumeLiveSession(sess.id);
      }
      onOpenLiveRoom();
    } catch (err: any) {
      if (showLivePermissionFailure(err)) return;
      showAlert('Gagal Masuk Live', getUserErrorMessage(err, 'Tidak dapat melanjutkan sesi Live.'));
    } finally {
      setBusyId(null);
    }
  };

  const handleEnd = async (sess: LiveDashboardSession) => {
    if (busyId) return;
    const ok = await confirmAction({
      title: `Akhiri "${sess.title}"?`,
      message: 'Sesi akan ditutup permanen dan kartu rekap dikirim ke grup. Slot jeda Anda akan langsung kembali tersedia.',
      confirmText: 'Akhiri Permanen',
      cancelText: 'Batal',
      destructive: true,
    });
    if (!ok) return;
    setBusyId(`end:${sess.id}`);
    try {
      await liveApi.endLive(sess.id);
      await loadDashboard(true);
    } catch (err: any) {
      showAlert('Gagal Mengakhiri', getUserErrorMessage(err, 'Tidak dapat mengakhiri sesi.'));
    } finally {
      setBusyId(null);
    }
  };

  const activeSessions = (data?.sessions || []).filter((s) => s.status === 'live' || s.status === 'paused');
  const endedSessions = (data?.sessions || []).filter((s) => s.status === 'ended');

  return (
    <SafeAreaView style={styles.root} edges={['top']}>
      {/* Header bersih gaya Telegram Modern */}
      <View style={styles.header}>
        <TouchableOpacity style={styles.backBtn} onPress={onBack} activeOpacity={0.75}>
          <Icon name="back" size={22} color={colors.textPrimary} />
        </TouchableOpacity>
        <Text style={styles.headerTitle}>Manajemen Live Streaming</Text>
        <View style={styles.headerRightSpacer} />
      </View>

      {loading ? (
        <View style={styles.center}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
        </View>
      ) : !data && loadError ? (
        <View style={[styles.center, styles.errorStateWrap]}>
          <Icon name="alert" size={32} color={colors.colorError} />
          <Text style={styles.errorStateTitle}>
            Gagal Memuat Dashboard
          </Text>
          <Text style={styles.errorStateBody}>
            {loadError}
          </Text>
          <TouchableOpacity
            onPress={() => { void loadDashboard(false); }}
            activeOpacity={0.8}
            accessibilityRole="button"
            style={styles.errorRetryBtn}
          >
            <Text style={styles.errorRetryText}>
              Coba lagi
            </Text>
          </TouchableOpacity>
        </View>
      ) : (
        <ScrollView
          contentContainerStyle={styles.scrollContent}
          refreshControl={
            <RefreshControl
              refreshing={refreshing}
              onRefresh={() => void loadDashboard(true)}
              tintColor={colors.accentPrimary}
            />
          }
          showsVerticalScrollIndicator={false}
        >
          {/* Kartu Ringkasan Kuota Slot Jeda & Total Star */}
          {data && (
            <GroupedSection
              title="RINGKASAN STREAMING"
              footer="Pendapatan Star tiket & Gift masuk ke akun Creator pemilik grup. Gunakan tab Laporan per Host untuk pembagian internal Admin."
            >
              <GroupedRow
                icon="pause"
                iconColor={colors.accentPrimary}
                iconBg={colors.tintAccent10}
                title="Kuota Sesi Dijeda"
                subtitle={`Gratis ${data.slot_quota.free_slot_limit} + Ekstra ${data.slot_quota.extra_slots} slot`}
                value={`${data.slot_quota.used_paused_slots} / ${data.slot_quota.total_slot_limit}`}
                showChevron={false}
              />
              {data.slot_quota.purchase_enabled && (
                <GroupedRow
                  icon="plus"
                  iconColor={colors.colorSuccess}
                  iconBg={colors.tintSuccess10}
                  title="Tambah +1 Slot Jeda"
                  subtitle="Slot permanen (100% layanan platform)"
                  value={`${data.slot_quota.extra_slot_price_stars} Star`}
                  isLoading={busyId === 'buy_slot'}
                  onPress={handleBuySlot}
                />
              )}
              <GroupedRow
                icon="star"
                iconColor={colors.colorWarning}
                iconBg={colors.tintWarning10}
                title="Total Star dari Live"
                subtitle={`Tiket ${data.summary.total_ticket_stars} Star · Gift ${data.summary.total_gift_stars} Star`}
                value={`${data.summary.total_stars} Star`}
                showChevron={false}
                isLast
              />
            </GroupedSection>
          )}

          {/* Segmented Tabs */}
          <View style={styles.tabsRow}>
            {(
              [
                ['active', `Aktif & Jeda (${activeSessions.length})`],
                ['history', `Riwayat (${endedSessions.length})`],
                ['hosts', `Per Host (${data?.host_breakdown.length || 0})`],
              ] as Array<[DashboardTab, string]>
            ).map(([key, label]) => {
              const active = tab === key;
              return (
                <TouchableOpacity
                  key={key}
                  style={[styles.tabPill, active && styles.tabPillActive]}
                  onPress={() => setTab(key)}
                  activeOpacity={0.85}
                >
                  <Text style={[styles.tabPillText, active && styles.tabPillTextActive]} numberOfLines={1}>
                    {label}
                  </Text>
                </TouchableOpacity>
              );
            })}
          </View>

          {tab === 'active' && (
            <View style={styles.sectionList}>
              {activeSessions.length === 0 ? (
                <View style={styles.emptyCard}>
                  <Icon name="video" size={28} color={colors.textMuted} />
                  <Text style={styles.emptyTitle}>Tidak ada sesi aktif atau dijeda</Text>
                  <Text style={styles.emptySub}>
                    Mulai Live langsung dari ruang chat grup tempat Anda menjadi Creator atau Admin berizin.
                  </Text>
                </View>
              ) : (
                activeSessions.map((sess) => (
                  <View key={sess.id} style={styles.sessionCard}>
                    <View style={styles.sessionTop}>
                      <View
                        style={[
                          styles.statusBadge,
                          sess.status === 'live' ? styles.statusLive : styles.statusPaused,
                        ]}
                      >
                        <Text
                          style={[
                            styles.statusBadgeText,
                            sess.status === 'paused' && styles.statusPausedText,
                          ]}
                        >
                          {sess.status === 'live' ? 'LIVE' : 'DIJEDA'}
                        </Text>
                      </View>
                      <Text style={styles.sessionGroup} numberOfLines={1}>
                        {sess.group_title || sess.group_id}
                      </Text>
                    </View>
                    <Text style={styles.sessionTitle}>{sess.title}</Text>
                    <Text style={styles.sessionMeta}>
                      Host: {sess.host_display_name || sess.host_username || sess.host_user_id} · Durasi {formatLiveDuration(sess.active_duration_seconds)} · Puncak {sess.peak_viewers} penonton
                    </Text>
                    <Text style={styles.sessionMeta}>
                      Tiket: {sess.total_tickets_sold} ({sess.total_ticket_stars} Star) · Gift: {sess.total_gift_stars} Star
                    </Text>
                    <View style={styles.cardActions}>
                      <TouchableOpacity
                        style={styles.primaryBtn}
                        disabled={Boolean(busyId)}
                        onPress={() => void handleResume(sess)}
                      >
                        {busyId === `resume:${sess.id}` ? (
                          <ActivityIndicator size="small" color={colors.textOnAccent} />
                        ) : (
                          <Text style={styles.primaryBtnText}>
                            {sess.status === 'live' ? 'Masuk Ruang' : 'Lanjutkan'}
                          </Text>
                        )}
                      </TouchableOpacity>
                      <TouchableOpacity
                        style={styles.secondaryDangerBtn}
                        disabled={Boolean(busyId)}
                        onPress={() => void handleEnd(sess)}
                      >
                        <Text style={styles.secondaryDangerText}>Akhiri</Text>
                      </TouchableOpacity>
                    </View>
                  </View>
                ))
              )}
            </View>
          )}

          {tab === 'history' && (
            <View style={styles.sectionList}>
              {endedSessions.length === 0 ? (
                <View style={styles.emptyCard}>
                  <Icon name="clock" size={28} color={colors.textMuted} />
                  <Text style={styles.emptyTitle}>Belum ada riwayat sesi selesai</Text>
                </View>
              ) : (
                endedSessions.map((sess) => (
                  <View key={sess.id} style={styles.sessionCard}>
                    <Text style={styles.sessionGroup} numberOfLines={1}>
                      {sess.group_title || sess.group_id}
                    </Text>
                    <Text style={styles.sessionTitle}>{sess.title}</Text>
                    <Text style={styles.sessionMeta}>
                      Host: {sess.host_display_name || sess.host_username || sess.host_user_id} · Durasi {formatLiveDuration(sess.active_duration_seconds)} · Puncak {sess.peak_viewers} penonton
                    </Text>
                    <Text style={styles.sessionStars}>
                      Total {sess.total_ticket_stars + sess.total_gift_stars} Star ({sess.total_ticket_stars} tiket + {sess.total_gift_stars} gift)
                    </Text>
                  </View>
                ))
              )}
            </View>
          )}

          {tab === 'hosts' && (
            <View style={styles.sectionList}>
              {(data?.host_breakdown || []).length === 0 ? (
                <View style={styles.emptyCard}>
                  <Icon name="users" size={28} color={colors.textMuted} />
                  <Text style={styles.emptyTitle}>Belum ada laporan per Host</Text>
                </View>
              ) : (
                (data?.host_breakdown || []).map((item) => (
                  <HostReportCard
                    key={item.host_user_id}
                    item={item}
                    isCurrentUser={Boolean(user?.id && item.host_user_id === user.id)}
                  />
                ))
              )}
            </View>
          )}
        </ScrollView>
      )}
    </SafeAreaView>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    root: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 2,
      backgroundColor: colors.bgSurface,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderDefault,
    },
    backBtn: {
      width: 36,
      height: 36,
      alignItems: 'center',
      justifyContent: 'center',
    },
    headerTitle: {
      fontSize: 17,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    headerRightSpacer: {
      width: 36,
    },
    center: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
    },
    scrollContent: {
      paddingVertical: spacing.md,
      paddingBottom: spacing.xxl,
      gap: spacing.md,
    },
    tabsRow: {
      flexDirection: 'row',
      paddingHorizontal: spacing.md,
      gap: spacing.xs,
    },
    tabPill: {
      flex: 1,
      paddingVertical: spacing.sm,
      paddingHorizontal: spacing.xs,
      borderRadius: radius.full,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      alignItems: 'center',
    },
    tabPillActive: {
      backgroundColor: colors.accentFill,
      borderColor: colors.accentFill,
    },
    tabPillText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    tabPillTextActive: {
      color: colors.textOnAccent,
    },
    sectionList: {
      paddingHorizontal: spacing.md,
      gap: spacing.sm,
    },
    emptyCard: {
      backgroundColor: colors.bgSurface,
      borderRadius: radius.lg,
      padding: spacing.xl,
      alignItems: 'center',
      gap: spacing.xs,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderDefault,
    },
    emptyTitle: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textPrimary,
      textAlign: 'center',
    },
    emptySub: {
      fontSize: 13,
      color: colors.textSecondary,
      textAlign: 'center',
      lineHeight: 19,
    },
    sessionCard: {
      backgroundColor: colors.bgSurface,
      borderRadius: radius.lg,
      padding: spacing.md,
      gap: 6,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderDefault,
    },
    sessionTop: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
    },
    statusBadge: {
      paddingHorizontal: 8,
      paddingVertical: 3,
      borderRadius: radius.full,
    },
    statusLive: {
      backgroundColor: colors.dangerFill,
    },
    statusPaused: {
      backgroundColor: colors.tintWarning10,
    },
    statusBadgeText: {
      fontSize: 10.5,
      fontWeight: '800',
      color: colors.textOnAccent,
    },
    statusPausedText: {
      color: colors.textPrimary,
    },
    sessionGroup: {
      flex: 1,
      fontSize: 12,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    sessionTitle: {
      fontSize: 15.5,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    sessionMeta: {
      fontSize: 12.5,
      color: colors.textSecondary,
    },
    sessionStars: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.accentPrimary,
      marginTop: 2,
    },
    cardActions: {
      flexDirection: 'row',
      gap: spacing.sm,
      marginTop: spacing.xs,
    },
    primaryBtn: {
      flex: 1.5,
      height: 40,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    primaryBtnText: {
      fontSize: 13.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    secondaryDangerBtn: {
      flex: 1,
      height: 40,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      alignItems: 'center',
      justifyContent: 'center',
    },
    secondaryDangerText: {
      fontSize: 13.5,
      fontWeight: '700',
      color: colors.colorErrorText,
    },
    errorStateWrap: {
      paddingHorizontal: spacing.xxl,
      gap: spacing.sm,
    },
    errorStateTitle: {
      fontSize: 16,
      fontWeight: '700',
      color: colors.textPrimary,
      textAlign: 'center',
    },
    errorStateBody: {
      fontSize: 14,
      color: colors.textSecondary,
      textAlign: 'center',
      lineHeight: 20,
    },
    errorRetryBtn: {
      marginTop: spacing.xs,
      paddingHorizontal: spacing.xl,
      paddingVertical: spacing.sm + 2,
      borderRadius: radius.full,
      backgroundColor: colors.accentFill,
    },
    errorRetryText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
