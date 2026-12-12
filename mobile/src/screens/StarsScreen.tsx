/**
 * WuzzChat Mobile UI — StarsScreen (Saldo & Riwayat Star, V2 Tahap 2a)
 * Dibuka dari Pengaturan (baris "Saldo Star" hanya tampil bila GET /api/me/stars tidak 404).
 *
 * Menampilkan saldo, ringkasan "Star diterima" untuk mitra kreator, dan Riwayat Star (50 entri terakhir).
 * Tahap 2b: bagian "Tambah Star" (paket dari server, harga dari Google Play) hanya tampil bila GET /api/me/stars/packages
 * tidak 404 dan perangkat Android. Star selalu dari jawaban server; pembelian yang belum selesai dipulihkan saat layar dibuka.
 * Tidak ada kata "pendapatan/tarik/cairkan" dan tidak ada metode bayar lain (STARS_WALLET.md aturan 13).
 * Kartu "Daftar menjadi Creator" (15 Nov 2026) tampil bila GET /api/me/stars/creator-application tidak 404 (grup berbayar
 * menyala) dan pengguna belum Creator; admin meninjau di /admin/stars.
 * Ketahanan jaringan: AbortController per muat, tarik-untuk-segarkan, data lama tetap tampil bila penyegaran gagal.
 * Saat aplikasi kembali aktif (mis. setelah membayar di luar layar ini), saldo dan status dimuat ulang.
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  AppState,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  CREATOR_APP_MESSAGE_MAX,
  CreatorApplicationState,
  creatorApplyErrorMessage,
  formatStars,
  formatThousands,
  isStarsUnavailable,
  starKindLabel,
  starsApi,
  StarPackage,
  StarsReceived,
  StarWallet,
  validateCreatorMessage,
} from '../api/stars';
import {
  buyStars,
  isStarBillingSupported,
  loadStarPrices,
  recoverStarPurchases,
  subscribeStarBilling,
} from '../services/starBilling';
import { groupsApi } from '../api/groups';
import { Icon } from '../components/Icon';
import { showAlert } from '../services/dialog';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';

export interface StarsScreenProps {
  onBack: () => void;
}

type LoadError = 'unavailable' | 'network' | null;

type BillingNotice = { kind: 'success' | 'info' | 'error'; text: string } | null;

/** "14 Nov 2026, 09.30" — tanggal singkat untuk baris riwayat. */
export function formatStarDate(iso: string): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '';
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  return `${d.getDate()} ${months[d.getMonth()]} ${d.getFullYear()}, ${hh}.${mm}`;
}

export const StarsScreen: React.FC<StarsScreenProps> = ({ onBack }) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();

  const [wallet, setWallet] = useState<StarWallet | null>(null);
  const [received, setReceived] = useState<StarsReceived | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [loadError, setLoadError] = useState<LoadError>(null);
  const abortRef = useRef<AbortController | null>(null);

  // Tambah Star (Tahap 2b). packages null = bagian tersembunyi (sakelar mati, bukan Android, atau gagal dimuat).
  const [packages, setPackages] = useState<StarPackage[] | null>(null);
  const [accountId, setAccountId] = useState('');
  const [prices, setPrices] = useState<Record<string, string>>({});
  const [pricesFailed, setPricesFailed] = useState(false);
  const [buyingId, setBuyingId] = useState<string | null>(null);
  const [notice, setNotice] = useState<BillingNotice>(null);

  // Daftar menjadi Creator. creator null = kartu tersembunyi (grup berbayar mati atau gagal dimuat).
  const [creator, setCreator] = useState<CreatorApplicationState | null>(null);
  const [applyOpen, setApplyOpen] = useState(false);
  const [applyText, setApplyText] = useState('');
  const [applyBusy, setApplyBusy] = useState(false);
  const [applyError, setApplyError] = useState<string | null>(null);
  const [applySent, setApplySent] = useState(false);
  const [cancellingEscrowGroupId, setCancellingEscrowGroupId] = useState<string | null>(null);

  // true = paket berhasil dimuat (fitur pembelian menyala di server).
  const loadPackages = useCallback(async (): Promise<boolean> => {
    if (!isStarBillingSupported()) return false;
    try {
      const res = await starsApi.getPackages();
      setPackages(res.packages);
      setAccountId(res.account_id);
      try {
        setPrices(await loadStarPrices(res.packages.map((p) => p.product_id)));
        setPricesFailed(false);
      } catch {
        setPricesFailed(true);
      }
      return true;
    } catch {
      setPackages(null); // 404 (sakelar mati) atau jaringan: tidak menampilkan tombol beli
      return false;
    }
  }, []);

  const load = useCallback(async (mode: 'initial' | 'refresh') => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    if (mode === 'initial') {
      setIsLoading(true);
      setLoadError(null);
    } else {
      setIsRefreshing(true);
    }
    const [walletRes, receivedRes, creatorRes] = await Promise.allSettled([
      starsApi.getWallet(controller.signal),
      starsApi.getReceived(controller.signal),
      starsApi.getCreatorApplication(controller.signal),
    ]);
    if (controller.signal.aborted) return;
    if (walletRes.status === 'fulfilled') {
      setWallet(walletRes.value);
      setLoadError(null);
    } else if (mode === 'initial' || isStarsUnavailable(walletRes.reason)) {
      setLoadError(isStarsUnavailable(walletRes.reason) ? 'unavailable' : 'network');
    }
    // Ringkasan Star diterima bersifat pelengkap: gagal memuatnya tidak menggagalkan layar.
    if (receivedRes.status === 'fulfilled') setReceived(receivedRes.value);
    if (creatorRes.status === 'fulfilled') setCreator(creatorRes.value);
    else if (isStarsUnavailable(creatorRes.reason)) setCreator(null);
    setIsLoading(false);
    setIsRefreshing(false);
  }, []);

  useEffect(() => {
    load('initial');
    // Pemulihan pembelian tertunda hanya setelah paket terbukti tersedia (tanpa memeriksa /packages dua kali).
    void loadPackages().then((ok) => {
      if (ok) void recoverStarPurchases({ packagesKnown: true });
    });
    return () => abortRef.current?.abort();
  }, [load, loadPackages]);

  // Kembali dari latar belakang: segarkan saldo, Star diterima, dan status pendaftaran Creator.
  useEffect(() => {
    const sub = AppState.addEventListener('change', (state) => {
      if (state === 'active') load('refresh');
    });
    return () => sub.remove();
  }, [load]);

  useEffect(
    () =>
      subscribeStarBilling((e) => {
        setBuyingId(null);
        switch (e.type) {
          case 'credited':
            setNotice(
              e.starsAdded > 0
                ? { kind: 'success', text: `${formatStars(e.starsAdded)} ditambahkan ke Saldo Star.` }
                : { kind: 'success', text: 'Pembelian sudah tercatat.' }
            );
            setWallet((w) => (w ? { ...w, balance: e.balance, debt: e.debt } : w));
            load('refresh');
            break;
          case 'pending':
            setNotice({ kind: 'info', text: 'Pembayaran sedang diproses Google Play. Star masuk setelah pembayaran selesai.' });
            break;
          case 'cancelled':
            setNotice(null);
            break;
          case 'failed':
            setNotice({ kind: 'error', text: e.message });
            break;
        }
      }),
    [load]
  );

  const handleBuy = async (pkg: StarPackage) => {
    if (buyingId) return;
    setNotice(null);
    setBuyingId(pkg.product_id);
    try {
      await buyStars(pkg.product_id, accountId);
      // Hasil datang lewat subscribeStarBilling; tombol tetap terkunci sampai ada peristiwa.
    } catch (err: any) {
      setBuyingId(null);
      setNotice({ kind: 'error', text: err?.message || 'Google Play tidak bisa dibuka. Coba lagi.' });
    }
  };

  const renderTopUp = () => {
    if (!packages || packages.length === 0) return null;
    return (
      <View style={styles.card}>
        <Text style={styles.cardTitle}>Tambah Star</Text>
        <Text style={styles.cardCaption}>Dibayar lewat Google Play. Star langsung masuk ke saldo setelah pembayaran selesai.</Text>
        <View style={styles.packRow}>
          {packages.map((pkg) => {
            const price = prices[pkg.product_id];
            const disabled = !!buyingId || !price;
            return (
              <TouchableOpacity
                key={pkg.product_id}
                style={[styles.packBtn, disabled && styles.packBtnDisabled]}
                onPress={() => handleBuy(pkg)}
                disabled={disabled}
                accessibilityRole="button"
                accessibilityLabel={`Tambah ${formatStars(pkg.stars)}${price ? `, ${price}` : ''}`}
              >
                {buyingId === pkg.product_id ? (
                  <ActivityIndicator color={colors.accentPrimary} />
                ) : (
                  <>
                    <Icon name="star" size={18} color={colors.accentPrimary} />
                    <Text style={styles.packStars}>{formatThousands(pkg.stars)}</Text>
                    <Text style={styles.packPrice}>{price ?? '—'}</Text>
                  </>
                )}
              </TouchableOpacity>
            );
          })}
        </View>
        {pricesFailed ? (
          <TouchableOpacity onPress={() => void loadPackages()} accessibilityRole="button">
            <Text style={styles.noticeLink}>Harga belum bisa dimuat dari Google Play. Ketuk untuk mencoba lagi.</Text>
          </TouchableOpacity>
        ) : null}
        {notice ? (
          <Text
            style={[
              styles.notice,
              notice.kind === 'error' && styles.noticeError,
              notice.kind === 'success' && styles.noticeSuccess,
            ]}
          >
            {notice.text}
          </Text>
        ) : null}
      </View>
    );
  };

  const renderReceived = () => {
    if (!received || (!received.is_creator && received.groups.length === 0)) return null;
    return (
      <View style={styles.card}>
        <Text style={styles.cardTitle}>Star diterima</Text>
        {received.groups.length === 0 ? (
          <Text style={styles.cardCaption}>
            Belum ada Star yang diterima. Star masuk saat seseorang membayar akses ke grup berbayar Anda.
          </Text>
        ) : (
          <>
            <Text style={styles.cardCaption}>Star dari akses grup berbayar Anda. Star berstatus diproses selama masa tahan.</Text>
            {received.groups.map((g) => (
              <View key={g.group_id} style={styles.receivedRow}>
                <View style={styles.receivedText}>
                  <Text style={styles.rowTitle} numberOfLines={1}>
                    {g.group_title || 'Grup'}
                  </Text>
                  <Text style={styles.rowMeta}>
                    {g.purchases} akses · {formatThousands(g.available_stars)} tersedia · {formatThousands(g.pending_stars)} diproses
                    {(g.disputed_stars ?? 0) > 0 ? ` · ${formatThousands(g.disputed_stars!)} ditinjau` : ''}
                  </Text>
                </View>
                <Text style={styles.receivedStars}>{formatStars(g.stars)}</Text>
              </View>
            ))}
          </>
        )}
      </View>
    );
  };

  const handleApply = async () => {
    if (applyBusy) return;
    const invalid = validateCreatorMessage(applyText);
    if (invalid) {
      setApplyError(invalid);
      return;
    }
    setApplyBusy(true);
    setApplyError(null);
    try {
      const res = await starsApi.submitCreatorApplication(applyText);
      setCreator(res);
      setApplyOpen(false);
      setApplyText('');
      setApplySent(true);
    } catch (err: any) {
      setApplyError(creatorApplyErrorMessage(err));
      // Status di server mungkin sudah berubah (sudah pending/Creator, atau masih dalam jeda): muat ulang.
      if (err?.status === 409 || err?.status === 429) {
        starsApi.getCreatorApplication().then(setCreator).catch(() => {});
      }
    } finally {
      setApplyBusy(false);
    }
  };

  const handleCancelEscrow = (groupId: string, groupTitle: string, stars: number) => {
    if (cancellingEscrowGroupId) return;
    showAlert(
      'Batalkan Permohonan?',
      `${formatStars(stars)} yang ditahan untuk "${groupTitle || 'grup ini'}" akan langsung dikembalikan ke Saldo Star Anda.`,
      [
        { text: 'Tidak', style: 'cancel' },
        {
          text: 'Batalkan & Kembalikan',
          style: 'destructive',
          onPress: async () => {
            setCancellingEscrowGroupId(groupId);
            try {
              await groupsApi.cancelPublicJoinRequest(groupId);
              await load('refresh');
            } catch (err: any) {
              showAlert('Gagal membatalkan', err?.detail || 'Periksa koneksi lalu coba lagi.');
            } finally {
              setCancellingEscrowGroupId(null);
            }
          },
        },
      ]
    );
  };

  const renderEscrows = () => {
    const escrows = wallet?.escrows ?? [];
    if (escrows.length === 0) return null;
    return (
      <View style={styles.card}>
        <Text style={styles.cardTitle}>Star ditahan (escrow)</Text>
        <Text style={styles.cardCaption}>
          Menunggu persetujuan admin grup. Otomatis dikembalikan bila ditolak, dibatalkan, atau tidak ditanggapi.
        </Text>
        {escrows.map((e) => {
          const busy = cancellingEscrowGroupId === e.group_id;
          return (
            <View key={e.id} style={styles.receivedRow}>
              <View style={styles.receivedText}>
                <Text style={styles.rowTitle} numberOfLines={1}>
                  {e.group_title || 'Grup'}
                </Text>
                <Text style={styles.rowMeta}>
                  {formatStars(e.stars)} · batas {formatStarDate(e.expires_at)}
                </Text>
              </View>
              <TouchableOpacity
                style={[styles.secondaryBtn, busy && styles.packBtnDisabled]}
                onPress={() => handleCancelEscrow(e.group_id, e.group_title, e.stars)}
                disabled={busy}
                accessibilityRole="button"
              >
                <Text style={styles.secondaryBtnText}>{busy ? '...' : 'Batalkan'}</Text>
              </TouchableOpacity>
            </View>
          );
        })}
      </View>
    );
  };

  const renderCreator = () => {
    if (received?.open_creators_enabled) return null;
    if (!creator || creator.is_creator) return null;
    const app = creator.application;
    const rejected = app?.status === 'rejected';
    return (
      <View style={styles.card}>
        <Text style={styles.cardTitle}>Jadi Creator</Text>
        {app?.status === 'pending' ? (
          <Text style={styles.cardCaption}>
            {applySent ? 'Permohonan terkirim. ' : ''}Permohonan Anda sedang ditinjau tim WuzzChat (diajukan{' '}
            {formatStarDate(app.created_at)}). Hasilnya tampil di sini setelah ditinjau.
          </Text>
        ) : (
          <>
            <Text style={styles.cardCaption}>
              Creator bisa membuat grup privat berbayar: anggota membayar Star untuk masuk, dan Creator menerima bagi hasil
              sesuai perjanjian dengan WuzzChat. Setiap pendaftar ditinjau lebih dulu.
            </Text>
            {rejected ? (
              <Text style={styles.notice}>
                Permohonan sebelumnya belum disetujui{app?.decision_note ? `: ${app.decision_note}` : '.'}
                {creator.retry_at ? ` Anda bisa mengajukan lagi mulai ${formatStarDate(creator.retry_at)}.` : ''}
              </Text>
            ) : null}
            {creator.can_apply && !applyOpen ? (
              <TouchableOpacity
                style={styles.primaryBtn}
                onPress={() => {
                  setApplyOpen(true);
                  setApplyError(null);
                }}
                accessibilityRole="button"
              >
                <Text style={styles.primaryBtnText}>Daftar menjadi Creator</Text>
              </TouchableOpacity>
            ) : null}
            {creator.can_apply && applyOpen ? (
              <View style={styles.applyForm}>
                <Text style={styles.rowTitle}>Ceritakan grup yang ingin Anda buat</Text>
                <TextInput
                  style={styles.applyInput}
                  value={applyText}
                  onChangeText={(text) => {
                    setApplyText(text);
                    if (applyError) setApplyError(null); // galat lama hilang begitu pengguna memperbaiki isian
                  }}
                  placeholder="Mis. topik grup, siapa calon anggotanya, dan tautan akun/konten Anda"
                  placeholderTextColor={colors.textMuted}
                  multiline
                  maxLength={CREATOR_APP_MESSAGE_MAX}
                  editable={!applyBusy}
                  textAlignVertical="top"
                  accessibilityLabel="Cerita rencana grup Anda"
                />
                <Text style={styles.rowMeta}>
                  {Array.from(applyText.trim()).length}/{CREATOR_APP_MESSAGE_MAX}
                </Text>
                {applyError ? <Text style={[styles.notice, styles.noticeError]}>{applyError}</Text> : null}
                <View style={styles.applyActions}>
                  <TouchableOpacity
                    style={[styles.secondaryBtn, styles.applyBtn]}
                    onPress={() => setApplyOpen(false)}
                    disabled={applyBusy}
                    accessibilityRole="button"
                  >
                    <Text style={styles.secondaryBtnText}>Batal</Text>
                  </TouchableOpacity>
                  <TouchableOpacity
                    style={[styles.primaryBtn, styles.applySubmit, applyBusy && styles.packBtnDisabled]}
                    onPress={handleApply}
                    disabled={applyBusy}
                    accessibilityRole="button"
                  >
                    {applyBusy ? <ActivityIndicator color={colors.textOnAccent} /> : <Text style={styles.primaryBtnText}>Kirim</Text>}
                  </TouchableOpacity>
                </View>
              </View>
            ) : null}
            {!applyOpen && applyError ? <Text style={[styles.notice, styles.noticeError]}>{applyError}</Text> : null}
          </>
        )}
      </View>
    );
  };

  const renderBody = () => {
    if (isLoading) {
      return (
        <View style={styles.center}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
        </View>
      );
    }
    if (loadError === 'unavailable') {
      return (
        <View style={styles.center}>
          <Icon name="star" size={40} color={colors.textMuted} />
          <Text style={styles.stateTitle}>Star belum tersedia</Text>
          <Text style={styles.stateText}>Fitur ini belum aktif untuk akun Anda.</Text>
        </View>
      );
    }
    if (loadError === 'network' || !wallet) {
      return (
        <View style={styles.center}>
          <Icon name="alert" size={40} color={colors.textMuted} />
          <Text style={styles.stateTitle}>Gagal memuat Saldo Star</Text>
          <Text style={styles.stateText}>Periksa koneksi internet Anda lalu coba lagi.</Text>
          <TouchableOpacity style={styles.secondaryBtn} onPress={() => load('initial')} accessibilityRole="button">
            <Text style={styles.secondaryBtnText}>Coba Lagi</Text>
          </TouchableOpacity>
        </View>
      );
    }

    return (
      <ScrollView
        contentContainerStyle={[styles.content, { paddingBottom: insets.bottom + 32 }]}
        refreshControl={
          <RefreshControl refreshing={isRefreshing} onRefresh={() => load('refresh')} tintColor={colors.accentPrimary} colors={[colors.accentPrimary]} />
        }
      >
        <View style={styles.balanceCard}>
          <Icon name="star" size={28} color={colors.accentPrimary} />
          <Text style={styles.balanceLabel}>Saldo Star</Text>
          <Text style={styles.balanceValue} accessibilityLabel={`Saldo ${formatStars(wallet.balance)}`}>
            {formatThousands(wallet.balance)}
          </Text>
          <Text style={styles.balanceCaption}>Star dipakai untuk masuk grup berbayar di WuzzChat.</Text>
          {(wallet.held_stars ?? 0) > 0 ? (
            <Text style={styles.rowMeta}>Ditahan di escrow: {formatStars(wallet.held_stars!)}</Text>
          ) : null}
        </View>

        {renderEscrows()}

        {wallet.debt > 0 ? (
          <View style={styles.debtCard}>
            <Text style={styles.debtTitle}>Ada pembelian Star yang dibatalkan</Text>
            <Text style={styles.debtText}>
              {formatStars(wallet.debt)} perlu dilunasi. Star dari penambahan berikutnya dipakai untuk melunasinya lebih dulu, dan
              selama itu Star belum bisa dipakai untuk masuk grup.
            </Text>
          </View>
        ) : null}

        {renderTopUp()}

        {renderReceived()}

        {renderCreator()}

        <View style={styles.card}>
          <Text style={styles.cardTitle}>Riwayat Star</Text>
          {wallet.history.length === 0 ? (
            <Text style={styles.cardCaption}>Belum ada riwayat.</Text>
          ) : (
            wallet.history.map((e, idx) => (
              <View key={e.id} style={[styles.historyRow, idx > 0 && styles.historyDivider]}>
                <View style={styles.historyText}>
                  <Text style={styles.rowTitle} numberOfLines={1}>
                    {starKindLabel(e.kind)}
                    {e.group_title ? ` · ${e.group_title}` : ''}
                  </Text>
                  <Text style={styles.rowMeta} numberOfLines={1}>
                    {formatStarDate(e.created_at)}
                  </Text>
                </View>
                <Text style={[styles.delta, e.delta >= 0 ? styles.deltaPlus : styles.deltaMinus]}>
                  {e.delta >= 0 ? '+' : '−'}
                  {formatThousands(Math.abs(e.delta))}
                </Text>
              </View>
            ))
          )}
        </View>
      </ScrollView>
    );
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top }]}>
      <View style={styles.header}>
        <TouchableOpacity onPress={onBack} hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }} accessibilityLabel="Kembali">
          <Icon name="back" size={24} color={colors.textPrimary} />
        </TouchableOpacity>
        <Text style={styles.headerTitle}>Saldo Star</Text>
        <View style={styles.headerSpacer} />
      </View>
      {renderBody()}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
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
    headerTitle: { fontSize: 16, fontWeight: '700', color: colors.textPrimary },
    headerSpacer: { width: 24 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 32, gap: 12 },
    stateTitle: { fontSize: 17, fontWeight: '700', color: colors.textPrimary, textAlign: 'center' },
    stateText: { fontSize: 14, lineHeight: 20, color: colors.textSecondary, textAlign: 'center' },
    secondaryBtn: {
      marginTop: 8,
      minHeight: 46,
      borderRadius: 14,
      backgroundColor: colors.tintAccent10,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: 20,
    },
    secondaryBtnText: { fontSize: 15, fontWeight: '600', color: colors.accentPrimary },
    content: { padding: 16, gap: 16 },
    balanceCard: {
      alignItems: 'center',
      paddingVertical: 24,
      paddingHorizontal: 16,
      borderRadius: 16,
      backgroundColor: colors.tintAccent10,
    },
    balanceLabel: { fontSize: 14, fontWeight: '600', color: colors.textSecondary, marginTop: 8 },
    balanceValue: { fontSize: 36, fontWeight: '800', color: colors.textPrimary, marginTop: 4 },
    balanceCaption: { fontSize: 13, lineHeight: 18, color: colors.textSecondary, textAlign: 'center', marginTop: 8 },
    card: {
      padding: 16,
      borderRadius: 16,
      backgroundColor: colors.bgCard,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderDefault,
    },
    cardTitle: { fontSize: 15, fontWeight: '700', color: colors.textPrimary },
    cardCaption: { fontSize: 13, lineHeight: 18, color: colors.textSecondary, marginTop: 6 },
    receivedRow: { flexDirection: 'row', alignItems: 'center', gap: 12, marginTop: 12 },
    receivedText: { flex: 1 },
    receivedStars: { fontSize: 14, fontWeight: '700', color: colors.textPrimary },
    rowTitle: { fontSize: 14, fontWeight: '600', color: colors.textPrimary },
    rowMeta: { fontSize: 12, color: colors.textSecondary, marginTop: 2 },
    historyRow: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 10 },
    historyDivider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderDefault },
    historyText: { flex: 1 },
    delta: { fontSize: 15, fontWeight: '700' },
    deltaPlus: { color: colors.accentPrimary },
    deltaMinus: { color: colors.textPrimary },
    packRow: { flexDirection: 'row', gap: 8, marginTop: 12 },
    packBtn: {
      flex: 1,
      minHeight: 84,
      borderRadius: 14,
      backgroundColor: colors.tintAccent10,
      alignItems: 'center',
      justifyContent: 'center',
      paddingVertical: 10,
      gap: 2,
    },
    packBtnDisabled: { opacity: 0.6 },
    packStars: { fontSize: 18, fontWeight: '800', color: colors.textPrimary },
    packPrice: { fontSize: 12, fontWeight: '600', color: colors.textSecondary },
    notice: { fontSize: 13, lineHeight: 18, color: colors.textSecondary, marginTop: 12 },
    noticeError: { color: colors.colorErrorText },
    noticeSuccess: { color: colors.accentPrimary },
    noticeLink: { fontSize: 13, color: colors.accentPrimary, marginTop: 10 },
    primaryBtn: {
      marginTop: 12,
      minHeight: 46,
      borderRadius: 14,
      backgroundColor: colors.accentPrimary,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: 20,
    },
    primaryBtnText: { fontSize: 15, fontWeight: '700', color: colors.textOnAccent },
    applyForm: { marginTop: 12, gap: 6 },
    applyInput: {
      minHeight: 110,
      padding: 12,
      borderRadius: 10,
      backgroundColor: colors.bgInput,
      fontSize: 15,
      color: colors.textPrimary,
    },
    applyActions: { flexDirection: 'row', gap: 8, alignItems: 'center' },
    applyBtn: { marginTop: 0 },
    applySubmit: { flex: 1, marginTop: 0 },
    debtCard: { padding: 16, borderRadius: 16, backgroundColor: colors.tintWarning10 },
    debtTitle: { fontSize: 14, fontWeight: '700', color: colors.colorWarningText },
    debtText: { fontSize: 13, lineHeight: 18, color: colors.textSecondary, marginTop: 6 },
  });
