import React from 'react';
import {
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
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';

export interface VoiceRaiseHandSheetProps {
  visible: boolean;
  participants: VoiceParticipant[];
  resolveName: (userId: string) => string;
  onClose: () => void;
  onGrantSpeak: (userId: string) => Promise<void>;
  onRevokeSpeak: (userId: string) => Promise<void>;
}

export const VoiceRaiseHandSheet: React.FC<VoiceRaiseHandSheetProps> = ({
  visible,
  participants,
  resolveName,
  onClose,
  onGrantSpeak,
  onRevokeSpeak,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const styles = useThemedStyles(makeStyles);

  const raisedList = participants.filter((p) => p.hand_raised);
  const speakers = participants.filter((p) => p.role === 'speaker' && p.can_speak);

  return (
    <Modal visible={visible} transparent statusBarTranslucent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView
        style={styles.kavRoot}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <Pressable style={[StyleSheet.absoluteFill, styles.backdrop]} onPress={onClose} />
        <View style={[styles.card, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
          <View style={styles.handle} />
          <Text style={[styles.heading, { color: colors.textPrimary }]}>{t('voice.raiseHand.title')}</Text>

          <ScrollView style={styles.scroll} showsVerticalScrollIndicator={false}>
            {raisedList.length === 0 ? (
              <Text style={[styles.emptyText, { color: colors.textSecondary }]}>
                {t('voice.raiseHand.empty')}
              </Text>
            ) : (
              raisedList.map((p) => (
                <View key={p.user_id} style={[styles.row, { borderBottomColor: colors.borderSubtle }]}>
                  <Text style={[styles.name, { color: colors.textPrimary }]} numberOfLines={1}>
                    ✋ {resolveName(p.user_id)}
                  </Text>
                  <TouchableOpacity
                    style={[styles.actionBtn, { backgroundColor: '#10B981' }]}
                    onPress={() => void onGrantSpeak(p.user_id)}
                  >
                    <Text style={styles.actionBtnText}>{t('voice.raiseHand.allow')}</Text>
                  </TouchableOpacity>
                </View>
              ))
            )}

            {speakers.length > 0 ? (
              <View style={{ marginTop: spacing.md }}>
                <Text style={[styles.subHeading, { color: colors.textSecondary }]}>
                  {t('voice.room.speakers')}
                </Text>
                {speakers.map((p) => (
                  <View key={p.user_id} style={[styles.row, { borderBottomColor: colors.borderSubtle }]}>
                    <Text style={[styles.name, { color: colors.textPrimary }]} numberOfLines={1}>
                      {resolveName(p.user_id)}
                    </Text>
                    <TouchableOpacity
                      style={[styles.actionBtn, { backgroundColor: colors.bgElevated }]}
                      onPress={() => void onRevokeSpeak(p.user_id)}
                    >
                      <Text style={[styles.revokeText, { color: colors.textPrimary }]}>
                        {t('voice.raiseHand.revoke')}
                      </Text>
                    </TouchableOpacity>
                  </View>
                ))}
              </View>
            ) : null}
          </ScrollView>

          <TouchableOpacity
            style={[styles.closeBtn, { backgroundColor: colors.bgElevated, borderColor: colors.borderSubtle }]}
            onPress={onClose}
          >
            <Text style={[styles.closeText, { color: colors.textPrimary }]}>{t('voice.room.cancel')}</Text>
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
      backgroundColor: 'rgba(2, 6, 23, 0.55)',
    },
    card: {
      backgroundColor: colors.bgSurface,
      borderTopLeftRadius: radius.xl,
      borderTopRightRadius: radius.xl,
      paddingHorizontal: spacing.lg,
      paddingTop: spacing.sm,
      maxHeight: '75%',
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
    subHeading: {
      fontSize: 12,
      fontWeight: '700',
      marginBottom: 4,
    },
    scroll: {
      flexShrink: 1,
    },
    emptyText: {
      fontSize: 13,
      paddingVertical: spacing.md,
    },
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingVertical: spacing.sm,
      borderBottomWidth: StyleSheet.hairlineWidth,
      gap: spacing.sm,
    },
    name: {
      flex: 1,
      fontSize: 14,
      fontWeight: '600',
    },
    actionBtn: {
      paddingHorizontal: spacing.md,
      paddingVertical: 7,
      borderRadius: radius.md,
    },
    actionBtnText: {
      color: '#FFFFFF',
      fontSize: 12,
      fontWeight: '700',
    },
    revokeText: {
      fontSize: 12,
      fontWeight: '700',
    },
    closeBtn: {
      marginTop: spacing.md,
      paddingVertical: 12,
      borderRadius: radius.md,
      borderWidth: 1,
      alignItems: 'center',
    },
    closeText: {
      fontSize: 14,
      fontWeight: '700',
    },
  });
