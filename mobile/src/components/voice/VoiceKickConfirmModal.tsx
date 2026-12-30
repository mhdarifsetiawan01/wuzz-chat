import React, { useState } from 'react';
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
import { VoiceParticipant } from '../../api/voice';
import { useI18n } from '../../i18n';
import { showAlert } from '../../services/dialog';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { getUserErrorMessage } from '../../utils/errorNormalizer';
import { Avatar } from '../Avatar';
import { Icon } from '../Icon';

export interface VoiceKickConfirmModalProps {
  visible: boolean;
  participant: VoiceParticipant | null;
  displayName: string;
  onClose: () => void;
  onConfirmKick: (userId: string, allowRejoin: boolean) => Promise<void>;
}

type KickSubmittingMode = 'temporary' | 'permanent' | null;

export const VoiceKickConfirmModal: React.FC<VoiceKickConfirmModalProps> = ({
  visible,
  participant,
  displayName,
  onClose,
  onConfirmKick,
}) => {
  const { colors, isDark } = useTheme();
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const styles = useThemedStyles(makeStyles);
  const [submittingMode, setSubmittingMode] = useState<KickSubmittingMode>(null);

  if (!participant) return null;

  const isBusy = submittingMode !== null;

  const handleClose = () => {
    if (isBusy) return;
    onClose();
  };

  const handleConfirm = async (allowRejoin: boolean) => {
    if (isBusy) return;
    setSubmittingMode(allowRejoin ? 'temporary' : 'permanent');
    try {
      await onConfirmKick(participant.user_id, allowRejoin);
      setSubmittingMode(null);
      onClose();
    } catch (err) {
      setSubmittingMode(null);
      showAlert('Info', getUserErrorMessage(err));
    }
  };

  const permTitleColor = isDark ? '#F87171' : '#DC2626';
  const permCardBg = isDark ? 'rgba(239, 68, 68, 0.12)' : 'rgba(239, 68, 68, 0.06)';

  return (
    <Modal
      visible={visible}
      transparent
      statusBarTranslucent
      animationType="slide"
      onRequestClose={handleClose}
    >
      <KeyboardAvoidingView
        style={styles.kavRoot}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <Pressable style={[StyleSheet.absoluteFill, styles.backdrop]} onPress={handleClose} />
        <View style={[styles.card, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
          <View style={styles.handle} />

          <View style={styles.headerRow}>
            <Avatar
              name={displayName || participant.user_id || '?'}
              avatarUrl={participant.avatar_url}
              size={44}
              shape="circle"
            />
            <View style={styles.headerTextWrap}>
              <Text style={[styles.heading, { color: colors.textPrimary }]} numberOfLines={1}>
                {t('voice.kickConfirm.title', { name: displayName })}
              </Text>
              <Text style={[styles.subtitle, { color: colors.textSecondary }]}>
                {t('voice.kickConfirm.subtitle')}
              </Text>
            </View>
          </View>

          <ScrollView style={styles.scroll} showsVerticalScrollIndicator={false}>
            <View style={styles.optionsList}>
              <TouchableOpacity
                style={[
                  styles.optionCard,
                  styles.tempOptionCard,
                  isBusy && styles.optionDisabled,
                ]}
                activeOpacity={0.82}
                disabled={isBusy}
                onPress={() => void handleConfirm(true)}
                accessibilityRole="button"
                accessibilityLabel={`${t('voice.kickConfirm.tempTitle')} - ${t('voice.kickConfirm.tempDesc')}`}
              >
                <View style={[styles.iconBadge, styles.tempIconBadge]}>
                  <Icon name="exit" size={20} color="#F59E0B" />
                </View>
                <View style={styles.optionTextWrap}>
                  <Text style={[styles.optionTitle, { color: colors.textPrimary }]}>
                    {t('voice.kickConfirm.tempTitle')}
                  </Text>
                  <Text style={[styles.optionDesc, { color: colors.textSecondary }]}>
                    {t('voice.kickConfirm.tempDesc')}
                  </Text>
                </View>
                {submittingMode === 'temporary' ? (
                  <ActivityIndicator size="small" color="#F59E0B" />
                ) : null}
              </TouchableOpacity>

              <TouchableOpacity
                style={[
                  styles.optionCard,
                  styles.permOptionCard,
                  { backgroundColor: permCardBg },
                  isBusy && styles.optionDisabled,
                ]}
                activeOpacity={0.82}
                disabled={isBusy}
                onPress={() => void handleConfirm(false)}
                accessibilityRole="button"
                accessibilityLabel={`${t('voice.kickConfirm.permTitle')} - ${t('voice.kickConfirm.permDesc')}`}
              >
                <View style={[styles.iconBadge, styles.permIconBadge]}>
                  <Icon name="ban" size={20} color="#EF4444" />
                </View>
                <View style={styles.optionTextWrap}>
                  <Text style={[styles.optionTitle, { color: permTitleColor }]}>
                    {t('voice.kickConfirm.permTitle')}
                  </Text>
                  <Text style={[styles.optionDesc, { color: colors.textSecondary }]}>
                    {t('voice.kickConfirm.permDesc')}
                  </Text>
                </View>
                {submittingMode === 'permanent' ? (
                  <ActivityIndicator size="small" color="#EF4444" />
                ) : null}
              </TouchableOpacity>
            </View>
          </ScrollView>

          <TouchableOpacity
            style={[
              styles.cancelBtn,
              { backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle },
              isBusy && styles.optionDisabled,
            ]}
            activeOpacity={0.8}
            disabled={isBusy}
            onPress={handleClose}
            accessibilityRole="button"
          >
            <Text style={[styles.cancelText, { color: colors.textPrimary }]}>
              {t('voice.kickConfirm.cancel')}
            </Text>
          </TouchableOpacity>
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
      backgroundColor: 'rgba(2, 6, 23, 0.62)',
    },
    card: {
      backgroundColor: colors.bgSurface,
      borderTopLeftRadius: radius.xl,
      borderTopRightRadius: radius.xl,
      paddingHorizontal: spacing.lg,
      paddingTop: spacing.sm,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: colors.borderSubtle,
    },
    handle: {
      alignSelf: 'center',
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderSubtle,
      marginBottom: spacing.md,
    },
    headerRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 12,
      marginBottom: spacing.md,
    },
    headerTextWrap: {
      flex: 1,
      minWidth: 0,
    },
    heading: {
      fontSize: 17,
      fontWeight: '800',
    },
    subtitle: {
      fontSize: 12.5,
      fontWeight: '500',
      marginTop: 2,
      lineHeight: 17,
    },
    scroll: {
      flexShrink: 1,
    },
    optionsList: {
      gap: 10,
      marginBottom: spacing.md,
    },
    optionCard: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 12,
      paddingVertical: 14,
      paddingHorizontal: 14,
      borderRadius: radius.lg,
      borderWidth: 1,
    },
    tempOptionCard: {
      backgroundColor: colors.bgElevated,
      borderColor: 'rgba(245, 158, 11, 0.35)',
    },
    permOptionCard: {
      borderColor: 'rgba(239, 68, 68, 0.38)',
    },
    optionDisabled: {
      opacity: 0.6,
    },
    iconBadge: {
      width: 40,
      height: 40,
      borderRadius: 20,
      alignItems: 'center',
      justifyContent: 'center',
    },
    tempIconBadge: {
      backgroundColor: 'rgba(245, 158, 11, 0.14)',
    },
    permIconBadge: {
      backgroundColor: 'rgba(239, 68, 68, 0.16)',
    },
    optionTextWrap: {
      flex: 1,
      minWidth: 0,
    },
    optionTitle: {
      fontSize: 15,
      fontWeight: '700',
    },
    optionDesc: {
      fontSize: 12,
      fontWeight: '500',
      marginTop: 2,
      lineHeight: 16,
    },
    cancelBtn: {
      paddingVertical: 13,
      borderRadius: radius.md,
      borderWidth: 1,
      alignItems: 'center',
      justifyContent: 'center',
    },
    cancelText: {
      fontSize: 14,
      fontWeight: '700',
    },
  });
