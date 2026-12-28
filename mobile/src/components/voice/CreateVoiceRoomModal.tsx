import React, { useEffect, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { VoiceMode, VoicePublicConfig } from '../../api/voice';
import { useI18n } from '../../i18n';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';

export interface CreateVoiceRoomModalProps {
  visible: boolean;
  initialMode: VoiceMode;
  config: VoicePublicConfig | null;
  canCreatePaidVoice?: boolean;
  canSellPaidMedia: boolean;
  onClose: () => void;
  onRequestUpgradePro?: () => void;
  onSubmit: (input: {
    title: string;
    mode: VoiceMode;
    is_paid: boolean;
    ticket_price_stars: number;
  }) => Promise<void>;
}

export const CreateVoiceRoomModal: React.FC<CreateVoiceRoomModalProps> = ({
  visible,
  initialMode,
  config,
  canCreatePaidVoice = false,
  canSellPaidMedia,
  onClose,
  onRequestUpgradePro,
  onSubmit,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const styles = useThemedStyles(makeStyles);

  const [title, setTitle] = useState('');
  const mode = initialMode;
  const [isPaid, setIsPaid] = useState(false);
  const [priceStr, setPriceStr] = useState('10');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (visible) {
      setTitle('');
      setIsPaid(false);
      setPriceStr(String(config?.ticket_price_min ?? 10));
      setError('');
    }
  }, [visible, config?.ticket_price_min]);

  const paidAllowed = Boolean(config?.paid_voice_enabled && canSellPaidMedia && canCreatePaidVoice);
  const isProUser = config?.user_plan === 'pro';
  const freeRemainingMin =
    typeof config?.free_daily_remaining_seconds === 'number'
      ? Math.floor(config.free_daily_remaining_seconds / 60)
      : null;
  const quotaExhausted = !isProUser && freeRemainingMin !== null && freeRemainingMin <= 0;
  const modeMaxPart =
    mode === 'podcast'
      ? (isProUser
          ? config?.voice_pro_podcast_max_participants ?? config?.voice_pro_max_participants ?? 50
          : config?.voice_free_podcast_max_participants ?? config?.voice_free_max_participants ?? 15)
      : (isProUser
          ? config?.voice_pro_meeting_max_participants ?? config?.voice_pro_max_participants ?? 25
          : config?.voice_free_meeting_max_participants ?? config?.voice_free_max_participants ?? 8);

  const handlePressSubmit = async () => {
    const clean = title.trim();
    if (!clean) {
      setError('Topik obrolan suara wajib diisi.');
      return;
    }
    const price = isPaid ? Number(priceStr) : 0;
    if (isPaid && (!Number.isInteger(price) || price <= 0)) {
      setError('Harga tiket Star tidak valid.');
      return;
    }
    setError('');
    setSubmitting(true);
    try {
      await onSubmit({
        title: clean,
        mode,
        is_paid: isPaid,
        ticket_price_stars: price,
      });
      onClose();
    } catch (err: any) {
      setError(err?.message || 'Gagal memulai ruang obrolan suara.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal visible={visible} transparent statusBarTranslucent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView
        style={styles.kavRoot}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <Pressable style={[StyleSheet.absoluteFill, styles.backdrop]} onPress={onClose} />
        <View style={[styles.card, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
          <View style={styles.handle} />
          <Text style={[styles.heading, { color: colors.textPrimary }]}>{t('voice.create.title')}</Text>

          <ScrollView style={styles.scroll} showsVerticalScrollIndicator={false} keyboardShouldPersistTaps="handled">
            <Text style={[styles.label, { color: colors.textSecondary }]}>{t('voice.create.topicLabel')}</Text>
            <TextInput
              style={[styles.input, { color: colors.textPrimary, borderColor: colors.borderSubtle, backgroundColor: colors.bgElevated }]}
              placeholder={t('voice.create.topicPlaceholder')}
              placeholderTextColor={colors.textSecondary}
              value={title}
              onChangeText={setTitle}
              maxLength={120}
            />

            <View style={styles.rowGap}>
              <View
                style={[
                  styles.pillBtn,
                  mode === 'podcast' ? styles.pillBtnPodcast : styles.pillBtnActive,
                ]}
              >
                <Text style={styles.pillTextActive}>
                  {mode === 'podcast' ? t('voice.create.modePodcast') : t('voice.create.modeMeeting')}
                </Text>
              </View>
            </View>

            {paidAllowed ? (
              <View style={styles.rowGap}>
                <TouchableOpacity
                  style={[styles.pillBtn, !isPaid ? styles.pillBtnActive : styles.pillBtnInactive]}
                  onPress={() => setIsPaid(false)}
                >
                  <Text style={!isPaid ? styles.pillTextActive : [styles.pillTextInactive, { color: colors.textPrimary }]}>
                    {t('voice.create.accessFree')}
                  </Text>
                </TouchableOpacity>
                <TouchableOpacity
                  style={[styles.pillBtn, isPaid ? styles.pillBtnActive : styles.pillBtnInactive]}
                  onPress={() => setIsPaid(true)}
                >
                  <Text style={isPaid ? styles.pillTextActive : [styles.pillTextInactive, { color: colors.textPrimary }]}>
                    {t('voice.create.accessPaid')}
                  </Text>
                </TouchableOpacity>
              </View>
            ) : null}

            {isPaid && paidAllowed ? (
              <View style={{ marginTop: spacing.sm }}>
                <Text style={[styles.label, { color: colors.textSecondary }]}>{t('voice.create.ticketPriceLabel')}</Text>
                <TextInput
                  style={[styles.input, { color: colors.textPrimary, borderColor: colors.borderSubtle, backgroundColor: colors.bgElevated }]}
                  keyboardType="number-pad"
                  value={priceStr}
                  onChangeText={setPriceStr}
                />
              </View>
            ) : null}

            {config ? (
              <View style={[styles.infoBox, { backgroundColor: colors.bgElevated, gap: 6 }]}>
                <Text style={[styles.infoText, { color: colors.textSecondary }]}>
                  {isProUser
                    ? `${t('voice.create.proUnlimited')} · ${modeMaxPart} peserta`
                    : quotaExhausted
                      ? t('voice.create.freeExhausted')
                      : freeRemainingMin !== null
                        ? `${t('voice.create.freeRemaining', { minutes: String(freeRemainingMin) })} · ${modeMaxPart} peserta`
                        : t('voice.create.quotaInfo', {
                            tier: 'Free',
                            minutes: String(config.voice_free_base_duration_minutes),
                            participants: String(modeMaxPart),
                          })}
                </Text>
                {!isProUser && onRequestUpgradePro ? (
                  <TouchableOpacity
                    onPress={onRequestUpgradePro}
                    style={{ alignSelf: 'flex-start', paddingVertical: 4, paddingHorizontal: 10, borderRadius: radius.sm, backgroundColor: colors.tintAccent10 }}
                  >
                    <Text style={{ color: colors.accentPrimary, fontSize: 12, fontWeight: '700' }}>
                      {t('voice.create.upgradePro')}
                    </Text>
                  </TouchableOpacity>
                ) : null}
              </View>
            ) : null}

            {error ? <Text style={styles.errorText}>{error}</Text> : null}
          </ScrollView>

          <View style={styles.footerRow}>
            <TouchableOpacity
              style={[styles.secondaryBtn, { backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle }]}
              onPress={onClose}
              disabled={submitting}
            >
              <Text style={[styles.secondaryBtnText, { color: colors.textPrimary }]}>{t('voice.room.cancel')}</Text>
            </TouchableOpacity>
            <TouchableOpacity
              style={[
                styles.primaryBtn,
                quotaExhausted
                  ? { backgroundColor: colors.bgElevated, borderWidth: 1, borderColor: colors.borderSubtle }
                  : { backgroundColor: mode === 'podcast' ? '#7C3AED' : '#30AFFF' },
              ]}
              onPress={handlePressSubmit}
              disabled={submitting || quotaExhausted}
            >
              {submitting ? (
                <ActivityIndicator size="small" color="#FFFFFF" />
              ) : (
                <Text style={[styles.primaryBtnText, quotaExhausted ? { color: colors.textSecondary } : null]}>
                  {t('voice.create.submit')}
                </Text>
              )}
            </TouchableOpacity>
          </View>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    kavRoot: {
      flex: 1,
      justifyContent: 'flex-end',
    },
    backdrop: {
      backgroundColor: 'rgba(2, 6, 23, 0.55)',
    },
    card: {
      backgroundColor: colors.bgSurface,
      borderTopLeftRadius: radius.xl,
      borderTopRightRadius: radius.xl,
      paddingHorizontal: spacing.lg,
      paddingTop: spacing.sm,
      maxHeight: '85%',
    },
    handle: {
      alignSelf: 'center',
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderSubtle,
      marginBottom: spacing.sm,
    },
    heading: {
      fontSize: 17,
      fontWeight: '800',
      marginBottom: spacing.sm,
    },
    scroll: {
      flexShrink: 1,
    },
    label: {
      fontSize: 12,
      fontWeight: '600',
      marginBottom: 6,
    },
    input: {
      borderWidth: 1,
      borderRadius: radius.md,
      paddingHorizontal: spacing.md,
      paddingVertical: 10,
      fontSize: 14,
      marginBottom: spacing.md,
    },
    rowGap: {
      flexDirection: 'row',
      gap: spacing.sm,
      marginBottom: spacing.sm,
    },
    pillBtn: {
      flex: 1,
      paddingVertical: 10,
      paddingHorizontal: 8,
      borderRadius: radius.md,
      alignItems: 'center',
    },
    pillBtnActive: {
      backgroundColor: '#30AFFF',
    },
    pillBtnPodcast: {
      backgroundColor: '#7C3AED',
    },
    pillBtnInactive: {
      backgroundColor: colors.bgElevated,
      borderWidth: 1,
      borderColor: colors.borderSubtle,
    },
    pillTextActive: {
      color: '#FFFFFF',
      fontSize: 12,
      fontWeight: '700',
      textAlign: 'center',
    },
    pillTextInactive: {
      fontSize: 12,
      fontWeight: '600',
      textAlign: 'center',
    },
    infoBox: {
      padding: spacing.sm,
      borderRadius: radius.md,
      marginTop: spacing.xs,
    },
    infoText: {
      fontSize: 12,
    },
    errorText: {
      color: '#EF4444',
      fontSize: 12,
      fontWeight: '600',
      marginTop: spacing.sm,
    },
    footerRow: {
      flexDirection: 'row',
      gap: spacing.sm,
      marginTop: spacing.md,
    },
    secondaryBtn: {
      flex: 1,
      paddingVertical: 12,
      borderRadius: radius.md,
      borderWidth: 1,
      alignItems: 'center',
    },
    secondaryBtnText: {
      fontSize: 14,
      fontWeight: '700',
    },
    primaryBtn: {
      flex: 2,
      paddingVertical: 12,
      borderRadius: radius.md,
      alignItems: 'center',
    },
    primaryBtnText: {
      color: '#FFFFFF',
      fontSize: 14,
      fontWeight: '700',
    },
  });
