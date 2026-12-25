/**
 * Bottom Sheet Flush-Bottom untuk memulai sesi Exclusive Group Live Streaming.
 * Mematuhi standar keyboard Android 11-16+, WCAG kontras, & 100% token useTheme().
 */

import React, { useState } from 'react';
import {
  ActivityIndicator,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { LivePublicConfig } from '../../api/live';
import { showLivePermissionFailure } from '../../services/liveMediaPermissions';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { validateLiveTitle, validateTicketPrice } from '../../utils/liveSession';
import { BottomSheetModal } from '../BottomSheetModal';
import { Icon } from '../Icon';

export interface CreateLiveModalProps {
  visible: boolean;
  onClose: () => void;
  config: LivePublicConfig;
  onSubmit: (input: { title: string; is_paid: boolean; ticket_price_stars: number }) => Promise<void>;
  onOpenDashboard?: () => void;
}

export const CreateLiveModal: React.FC<CreateLiveModalProps> = ({
  visible,
  onClose,
  config,
  onSubmit,
  onOpenDashboard,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const [title, setTitle] = useState('');
  const [isPaid, setIsPaid] = useState(false);
  const [priceText, setPriceText] = useState(String(config.ticket_price_min || 10));
  const [error, setError] = useState('');
  const [slotLimitHit, setSlotLimitHit] = useState(false);
  const [busy, setBusy] = useState(false);

  const handleClose = () => {
    if (busy) return;
    setError('');
    setSlotLimitHit(false);
    onClose();
  };

  const handleStart = async () => {
    if (busy) return;
    const titleErr = validateLiveTitle(title);
    if (titleErr) {
      setError(titleErr);
      return;
    }
    let price = 0;
    if (isPaid) {
      const check = validateTicketPrice(priceText, config.ticket_price_min, config.ticket_price_max);
      if (check.error || !check.price) {
        setError(check.error || 'Harga tiket tidak valid.');
        return;
      }
      price = check.price;
    }

    setError('');
    setSlotLimitHit(false);
    setBusy(true);
    try {
      await onSubmit({ title: title.trim(), is_paid: isPaid, ticket_price_stars: price });
      setTitle('');
      setIsPaid(false);
      onClose();
    } catch (err: any) {
      if (showLivePermissionFailure(err)) return;
      const code = err?.code || err?.data?.code;
      if (code === 'paused_slot_limit_reached') {
        setSlotLimitHit(true);
        setError(
          'Kuota sesi Live terjeda Anda sudah penuh. Lanjutkan/akhiri sesi yang jeda atau tambah slot di Dashboard Live.'
        );
      } else {
        setError(err?.message || 'Gagal memulai siaran Live.');
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <BottomSheetModal
      visible={visible}
      onClose={handleClose}
      title="Mulai Live Streaming Grup"
      avoidKeyboard
    >
      <View style={styles.content}>
        <Text style={styles.label}>Judul Siaran</Text>
        <TextInput
          style={styles.input}
          placeholder="Contoh: Bedah Fitur & Tanya Jawab"
          placeholderTextColor={colors.textMuted}
          value={title}
          onChangeText={setTitle}
          maxLength={120}
          editable={!busy}
        />
        <Text style={styles.helperText}>
          Eksklusif untuk anggota grup · Maks {config.max_duration_minutes} menit · Maks {config.max_viewers_per_live} penonton · {config.video_profile.max_resolution}
        </Text>

        {config.paid_live_enabled && (
          <View style={styles.toggleRow}>
            <View style={styles.toggleInfo}>
              <View style={styles.toggleTitleRow}>
                <Icon name="star" size={16} color={colors.accentPrimary} />
                <Text style={styles.toggleTitle}>Live Berbayar (Tiket Star)</Text>
              </View>
              <Text style={styles.toggleSub}>
                Anggota membayar 1× tiket untuk sesi ini hingga Anda akhiri.
              </Text>
            </View>
            <Switch
              value={isPaid}
              onValueChange={setIsPaid}
              disabled={busy}
              trackColor={{ false: colors.borderDefault, true: colors.accentFill }}
            />
          </View>
        )}

        {config.paid_live_enabled && isPaid && (
          <View style={styles.priceBox}>
            <Text style={styles.label}>
              Harga Tiket ({config.ticket_price_min}–{config.ticket_price_max} Star)
            </Text>
            <TextInput
              style={styles.input}
              keyboardType="number-pad"
              value={priceText}
              onChangeText={setPriceText}
              editable={!busy}
              placeholder={String(config.ticket_price_min)}
              placeholderTextColor={colors.textMuted}
            />
          </View>
        )}

        {error ? (
          <View style={styles.errorBox}>
            <Icon name="alert" size={16} color={colors.colorErrorText} />
            <Text style={styles.errorText}>{error}</Text>
          </View>
        ) : null}

        {slotLimitHit && onOpenDashboard ? (
          <TouchableOpacity
            style={styles.secondaryBtn}
            onPress={() => {
              onClose();
              onOpenDashboard();
            }}
            activeOpacity={0.85}
          >
            <Text style={styles.secondaryBtnText}>Buka Dashboard Live</Text>
          </TouchableOpacity>
        ) : null}

        <View style={styles.actions}>
          <TouchableOpacity
            style={styles.secondaryBtn}
            onPress={handleClose}
            disabled={busy}
            activeOpacity={0.85}
          >
            <Text style={styles.secondaryBtnText}>Batal</Text>
          </TouchableOpacity>
          <TouchableOpacity
            style={[styles.primaryBtn, busy && styles.primaryBtnBusy]}
            onPress={handleStart}
            disabled={busy}
            activeOpacity={0.85}
          >
            {busy ? (
              <ActivityIndicator size="small" color={colors.textOnAccent} />
            ) : (
              <>
                <Icon name="video" size={16} color={colors.textOnAccent} />
                <Text style={styles.primaryBtnText}>Mulai Live</Text>
              </>
            )}
          </TouchableOpacity>
        </View>
      </View>
    </BottomSheetModal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    content: {
      gap: spacing.md,
      paddingTop: spacing.xs,
    },
    label: {
      fontSize: 13,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    input: {
      backgroundColor: colors.bgInput,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      borderRadius: radius.md,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 2,
      fontSize: 15,
      color: colors.textPrimary,
    },
    helperText: {
      fontSize: 12,
      color: colors.textSecondary,
      lineHeight: 17,
    },
    toggleRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      backgroundColor: colors.bgBase,
      padding: spacing.md,
      borderRadius: radius.md,
      gap: spacing.md,
    },
    toggleInfo: {
      flex: 1,
      gap: 3,
    },
    toggleTitleRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
    },
    toggleTitle: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    toggleSub: {
      fontSize: 12,
      color: colors.textSecondary,
    },
    priceBox: {
      gap: spacing.xs,
    },
    errorBox: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: spacing.xs,
      backgroundColor: colors.tintError10,
      padding: spacing.sm + 2,
      borderRadius: radius.md,
    },
    errorText: {
      flex: 1,
      fontSize: 13,
      color: colors.colorErrorText,
      lineHeight: 18,
    },
    actions: {
      flexDirection: 'row',
      gap: spacing.sm,
      marginTop: spacing.xs,
    },
    secondaryBtn: {
      flex: 1,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      alignItems: 'center',
      justifyContent: 'center',
    },
    secondaryBtnText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    primaryBtn: {
      flex: 1.5,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      gap: 6,
    },
    primaryBtnBusy: {
      opacity: 0.85,
    },
    primaryBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
