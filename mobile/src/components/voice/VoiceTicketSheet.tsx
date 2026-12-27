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
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { VoiceRoom } from '../../api/voice';
import { useI18n } from '../../i18n';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';

export interface VoiceTicketSheetProps {
  visible: boolean;
  room: VoiceRoom | null;
  onClose: () => void;
  onConfirmBuy: (roomId: string) => Promise<void>;
}

export const VoiceTicketSheet: React.FC<VoiceTicketSheetProps> = ({
  visible,
  room,
  onClose,
  onConfirmBuy,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const styles = useThemedStyles(makeStyles);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (visible) {
      setError('');
      setLoading(false);
    }
  }, [visible]);

  if (!room) return null;

  const handleBuy = async () => {
    setError('');
    setLoading(true);
    try {
      await onConfirmBuy(room.id);
      onClose();
    } catch (err: any) {
      setError(err?.message || 'Gagal membeli tiket obrolan suara.');
    } finally {
      setLoading(false);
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
          <ScrollView style={styles.scroll} showsVerticalScrollIndicator={false}>
            <Text style={[styles.heading, { color: colors.textPrimary }]}>{t('voice.ticket.title')}</Text>
            <Text style={[styles.roomTitle, { color: colors.textPrimary }]}>{room.title}</Text>
            <Text style={[styles.sub, { color: colors.textSecondary }]}>{t('voice.ticket.subtitle')}</Text>
            <View style={[styles.priceBox, { backgroundColor: colors.bgElevated }]}>
              <Text style={[styles.priceText, { color: colors.textPrimary }]}>
                {t('voice.ticket.price', { price: String(room.ticket_price_stars) })}
              </Text>
            </View>
            {error ? <Text style={styles.errorText}>{error}</Text> : null}
          </ScrollView>

          <View style={styles.footerRow}>
            <TouchableOpacity
              style={[styles.secondaryBtn, { backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle }]}
              onPress={onClose}
              disabled={loading}
            >
              <Text style={[styles.secondaryBtnText, { color: colors.textPrimary }]}>{t('voice.room.cancel')}</Text>
            </TouchableOpacity>
            <TouchableOpacity
              style={[styles.primaryBtn, { backgroundColor: '#F59E0B' }]}
              onPress={handleBuy}
              disabled={loading}
            >
              {loading ? (
                <ActivityIndicator size="small" color="#0F172A" />
              ) : (
                <Text style={styles.primaryBtnText}>
                  {t('voice.ticket.buy', { price: String(room.ticket_price_stars) })}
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
    },
    handle: {
      alignSelf: 'center',
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderSubtle,
      marginBottom: spacing.sm,
    },
    scroll: {
      flexShrink: 1,
    },
    heading: {
      fontSize: 17,
      fontWeight: '800',
      marginBottom: 4,
    },
    roomTitle: {
      fontSize: 15,
      fontWeight: '700',
      marginBottom: 4,
    },
    sub: {
      fontSize: 13,
      marginBottom: spacing.md,
    },
    priceBox: {
      padding: spacing.md,
      borderRadius: radius.md,
      marginBottom: spacing.sm,
    },
    priceText: {
      fontSize: 15,
      fontWeight: '800',
    },
    errorText: {
      color: '#EF4444',
      fontSize: 12,
      fontWeight: '600',
      marginTop: 4,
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
      color: '#0F172A',
      fontSize: 14,
      fontWeight: '800',
    },
  });
