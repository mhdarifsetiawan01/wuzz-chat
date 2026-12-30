import React, { useCallback, useEffect, useRef, useState } from 'react';
import { getUserErrorMessage } from '../../utils/errorNormalizer';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { newProIdempotencyKey, proApi, ProOffer } from '../../api/pro';
import { starsApi } from '../../api/stars';
import { useVoiceRoom } from '../../context/VoiceRoomContext';
import {
  buyStars,
  isStarBillingSupported,
  subscribeStarBilling,
} from '../../services/starBilling';
import { showAlert } from '../../services/dialog';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { Icon } from '../Icon';

export interface ProPlanModalProps {
  visible: boolean;
  onClose: () => void;
  onUpgraded?: () => void;
}

export const ProPlanModal: React.FC<ProPlanModalProps> = ({ visible, onClose, onUpgraded }) => {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const styles = useThemedStyles(makeStyles);
  const { refreshVoiceAfterProUpgrade } = useVoiceRoom();

  const [loading, setLoading] = useState(true);
  const [offer, setOffer] = useState<ProOffer | null>(null);
  const [accountId, setAccountId] = useState('');
  const [busyMode, setBusyMode] = useState<'star' | 'play' | null>(null);
  const [error, setError] = useState('');
  const [infoNotice, setInfoNotice] = useState('');
  const waitingPlayRef = useRef(false);
  const offerRef = useRef<ProOffer | null>(null);
  offerRef.current = offer;

  const loadOffer = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [off, pkg] = await Promise.all([
        proApi.getOffer(),
        starsApi.getPackages().catch(() => null),
      ]);
      setOffer(off);
      if (pkg?.account_id) {
        setAccountId(pkg.account_id);
      }
    } catch (err: any) {
      setError(getUserErrorMessage(err, 'Gagal memuat penawaran Paket PRO.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!visible) {
      waitingPlayRef.current = false;
      setBusyMode(null);
      return;
    }
    void loadOffer();
  }, [visible, loadOffer]);

  const completeProPurchase = useCallback(
    async (method: 'star_purchase' | 'play_purchase') => {
      const res = await proApi.purchaseWithStars(newProIdempotencyKey(), method);
      await refreshVoiceAfterProUpgrade();
      await loadOffer();
      onUpgraded?.();
      const upgradedCount = res.upgraded_voice_rooms?.length ?? 0;
      const extraMsg =
        upgradedCount > 0
          ? ' Ruang suara aktif Anda langsung ditingkatkan ke 24 jam!'
          : '';
      showAlert('Paket PRO Aktif!', `Paket PRO Anda berlaku sampai ${new Date(res.valid_until).toLocaleDateString('id-ID')}.${extraMsg}`);
      onClose();
    },
    [loadOffer, onClose, onUpgraded, refreshVoiceAfterProUpgrade]
  );

  useEffect(() => {
    if (!visible) return;
    const unsub = subscribeStarBilling((ev) => {
      if (!waitingPlayRef.current) return;
      if (ev.type === 'credited') {
        waitingPlayRef.current = false;
        const requiredStars = offerRef.current?.price_stars ?? 0;
        if (requiredStars > 0 && ev.balance < requiredStars) {
          setBusyMode(null);
          void loadOffer();
          setInfoNotice(`+${ev.starsAdded} Star masuk. Saldo saat ini ${ev.balance}/${requiredStars} Star.`);
          return;
        }
        void completeProPurchase('play_purchase')
          .catch((err: any) => setError(getUserErrorMessage(err, 'Gagal mengaktifkan Paket PRO setelah pembayaran.')))
          .finally(() => setBusyMode(null));
      } else if (ev.type === 'pending') {
        waitingPlayRef.current = false;
        setBusyMode(null);
        setInfoNotice('Pembayaran Google Play menunggu konfirmasi. Setelah selesai, Star masuk otomatis dan Anda dapat mengaktifkan PRO.');
      } else if (ev.type === 'cancelled') {
        waitingPlayRef.current = false;
        setBusyMode(null);
      } else if (ev.type === 'failed') {
        waitingPlayRef.current = false;
        setBusyMode(null);
        setError(ev.message);
      }
    });
    return unsub;
  }, [visible, completeProPurchase, loadOffer]);

  const handlePayWithStars = async () => {
    if (!offer || busyMode) return;
    setError('');
    setBusyMode('star');
    try {
      await completeProPurchase('star_purchase');
    } catch (err: any) {
      setError(getUserErrorMessage(err, 'Gagal mengaktifkan Paket PRO dengan Star.'));
    } finally {
      setBusyMode(null);
    }
  };

  const handlePayWithGooglePlay = async () => {
    if (!offer || busyMode || !offer.play_product_id) return;
    if (!isStarBillingSupported()) {
      setError('Pembelian Google Play hanya tersedia di Android.');
      return;
    }
    setError('');
    setBusyMode('play');
    waitingPlayRef.current = true;
    try {
      await buyStars(offer.play_product_id, accountId);
    } catch (err: any) {
      waitingPlayRef.current = false;
      setBusyMode(null);
      setError(getUserErrorMessage(err, 'Gagal memulai pembayaran Google Play.'));
    }
  };

  const canPayStars = Boolean(offer && offer.enabled && offer.star_balance >= offer.price_stars);
  const canPayPlay = Boolean(offer && offer.enabled && offer.play_billing_enabled && offer.play_product_id && isStarBillingSupported());

  return (
    <Modal visible={visible} transparent statusBarTranslucent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView style={styles.kavRoot} behavior={Platform.OS === 'ios' ? 'padding' : 'height'}>
        <Pressable style={[StyleSheet.absoluteFill, styles.backdrop]} onPress={onClose} />
        <View style={[styles.card, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
          <View style={styles.handle} />
          <View style={styles.headerRow}>
            <View style={styles.titleRow}>
              <Icon name="star" size={20} color="#F59E0B" />
              <Text style={[styles.heading, { color: colors.textPrimary }]}>Paket WuzzChat PRO</Text>
            </View>
            <TouchableOpacity onPress={onClose} hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}>
              <Icon name="close" size={20} color={colors.textSecondary} />
            </TouchableOpacity>
          </View>

          <ScrollView style={styles.scroll} showsVerticalScrollIndicator={false}>
            {loading ? (
              <View style={styles.centerBox}>
                <ActivityIndicator size="small" color={colors.accentPrimary} />
              </View>
            ) : offer ? (
              <>
                {offer.current_plan === 'pro' && offer.valid_until ? (
                  <View style={[styles.statusBanner, { backgroundColor: colors.tintAccent10 }]}>
                    <Text style={[styles.statusText, { color: colors.accentPrimary }]}>
                      PRO Aktif hingga {new Date(offer.valid_until).toLocaleDateString('id-ID')} (perpanjang akan menambah +{offer.duration_days} hari)
                    </Text>
                  </View>
                ) : null}

                <View style={[styles.benefitBox, { backgroundColor: colors.bgElevated }]}>
                  <Text style={[styles.benefitItem, { color: colors.textPrimary }]}>• Obrolan Suara hingga 24 jam nonstop</Text>
                  <Text style={[styles.benefitItem, { color: colors.textPrimary }]}>• Meeting hingga 25 peserta · Podcast hingga 50 peserta (8 pembicara)</Text>
                  <Text style={[styles.benefitItem, { color: colors.textPrimary }]}>• Hingga 5 Forum aktif & 20 ringkasan AI Memory / bulan</Text>
                </View>

                <Text style={[styles.balanceText, { color: colors.textSecondary }]}>
                  Saldo Star Anda: {offer.star_balance} ★ · Harga PRO ({offer.duration_days} hari): {offer.price_stars} ★
                </Text>

                {!offer.enabled ? (
                  <Text style={[styles.disabledText, { color: colors.colorWarningText }]}>
                    Pembelian Paket PRO mandiri sedang dinonaktifkan sementara oleh admin.
                  </Text>
                ) : null}

                {infoNotice ? <Text style={[styles.disabledText, { color: colors.accentPrimary }]}>{infoNotice}</Text> : null}
                {error ? <Text style={styles.errorText}>{error}</Text> : null}

                <View style={styles.actionsCol}>
                  <TouchableOpacity
                    style={[
                      styles.primaryBtn,
                      canPayStars
                        ? { backgroundColor: colors.accentPrimary }
                        : { backgroundColor: colors.bgElevated, borderWidth: 1, borderColor: colors.borderSubtle },
                    ]}
                    disabled={!canPayStars || busyMode !== null}
                    onPress={() => void handlePayWithStars()}
                  >
                    {busyMode === 'star' ? (
                      <ActivityIndicator size="small" color={colors.textOnAccent} />
                    ) : (
                      <Text style={[styles.primaryBtnText, { color: canPayStars ? colors.textOnAccent : colors.textSecondary }]}>
                        {canPayStars
                          ? `Aktifkan dengan ${offer.price_stars} Star`
                          : `Saldo Star Kurang (${offer.star_balance}/${offer.price_stars} ★)`}
                      </Text>
                    )}
                  </TouchableOpacity>

                  {canPayPlay ? (
                    <TouchableOpacity
                      style={[styles.secondaryBtn, { backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle }]}
                      disabled={busyMode !== null}
                      onPress={() => void handlePayWithGooglePlay()}
                    >
                      {busyMode === 'play' ? (
                        <ActivityIndicator size="small" color={colors.accentPrimary} />
                      ) : (
                        <Text style={[styles.secondaryBtnText, { color: colors.textPrimary }]}>
                          Beli via Google Play
                        </Text>
                      )}
                    </TouchableOpacity>
                  ) : null}
                </View>
              </>
            ) : (
              <Text style={styles.errorText}>{error || 'Penawaran tidak tersedia.'}</Text>
            )}
          </ScrollView>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    kavRoot: { flex: 1, justifyContent: 'flex-end' },
    backdrop: { backgroundColor: 'rgba(2, 6, 23, 0.55)' },
    card: {
      backgroundColor: colors.bgSurface,
      borderTopLeftRadius: radius.xl,
      borderTopRightRadius: radius.xl,
      paddingHorizontal: spacing.lg,
      paddingTop: spacing.sm,
    },
    handle: {
      alignSelf: 'center',
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderSubtle,
      marginBottom: spacing.sm,
    },
    headerRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginBottom: spacing.sm },
    titleRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    heading: { fontSize: 18, fontWeight: '800' },
    scroll: { flexShrink: 1 },
    centerBox: { paddingVertical: spacing.xl, alignItems: 'center' },
    statusBanner: { padding: spacing.sm, borderRadius: radius.md, marginBottom: spacing.sm },
    statusText: { fontSize: 12, fontWeight: '700' },
    benefitBox: { padding: spacing.md, borderRadius: radius.md, gap: 6, marginBottom: spacing.sm },
    benefitItem: { fontSize: 13, lineHeight: 19 },
    balanceText: { fontSize: 12, fontWeight: '600', marginBottom: spacing.sm },
    disabledText: { fontSize: 12, fontWeight: '600', marginBottom: spacing.sm },
    errorText: { color: '#EF4444', fontSize: 12, fontWeight: '600', marginBottom: spacing.sm },
    actionsCol: { gap: spacing.sm, marginTop: spacing.xs },
    primaryBtn: { paddingVertical: 13, borderRadius: radius.md, alignItems: 'center' },
    primaryBtnText: { fontSize: 14, fontWeight: '800' },
    secondaryBtn: { paddingVertical: 13, borderRadius: radius.md, borderWidth: 1, alignItems: 'center' },
    secondaryBtnText: { fontSize: 14, fontWeight: '700' },
  });
