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
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { groupsApi } from '../../api/groups';
import { SoftDeleteGroupResponse } from '../../api/types';
import { useI18n } from '../../i18n';
import { showAlert } from '../../services/dialog';
import { getUserErrorMessage } from '../../utils/errorNormalizer';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import {
  doesConfirmTitleMatch,
  extractOwnershipErrorCode,
  formatOwnershipDate,
} from '../../utils/groupOwnership';
import { Icon } from '../Icon';

export interface DeleteGroupModalProps {
  visible: boolean;
  groupId: string;
  groupTitle: string;
  isPaid?: boolean;
  onClose: () => void;
  onDeleted: (result: SoftDeleteGroupResponse) => void;
}

export const DeleteGroupModal: React.FC<DeleteGroupModalProps> = ({
  visible,
  groupId,
  groupTitle,
  isPaid = false,
  onClose,
  onDeleted,
}) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();

  const [confirmInput, setConfirmInput] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const canConfirm = doesConfirmTitleMatch(confirmInput, groupTitle) && !submitting;

  const handleClose = () => {
    if (submitting) return;
    setConfirmInput('');
    onClose();
  };

  const handleDelete = async () => {
    if (!canConfirm) return;
    setSubmitting(true);
    try {
      const res = await groupsApi.deleteGroup(groupId, confirmInput.trim());
      setConfirmInput('');
      onDeleted(res);
    } catch (err: any) {
      const parsed = extractOwnershipErrorCode(err);
      if (parsed.code === 'active_live_session') {
        showAlert(t('common.error'), t('groups.ownership.errActiveLive'));
      } else if (parsed.code === 'pending_creator_earnings') {
        const msg = parsed.earliestClearAt
          ? t('groups.ownership.errPendingEarnings', {
              date: formatOwnershipDate(parsed.earliestClearAt, language === 'en' ? 'en' : 'id'),
            })
          : t('groups.ownership.errPendingEarningsNoDate');
        showAlert(t('common.error'), msg);
      } else {
        showAlert(t('common.error'), getUserErrorMessage(err, t('common.error')));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      visible={visible}
      transparent
      statusBarTranslucent
      animationType="slide"
      onRequestClose={handleClose}
    >
      <KeyboardAvoidingView
        style={styles.overlay}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <Pressable style={StyleSheet.absoluteFill} onPress={handleClose} />
        <View style={[styles.card, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
          <View style={styles.handle} />
          <View style={styles.header}>
            <Text style={styles.title}>{t('groups.ownership.deleteSheetTitle')}</Text>
            <TouchableOpacity
              onPress={handleClose}
              style={styles.closeBtn}
              disabled={submitting}
              accessibilityLabel={t('common.close')}
            >
              <Icon name="close" size={20} color={colors.textSecondary} />
            </TouchableOpacity>
          </View>

          <ScrollView
            style={styles.scroll}
            showsVerticalScrollIndicator={false}
            keyboardShouldPersistTaps="handled"
          >
            <View style={styles.dangerBox}>
              <Icon name="alert" size={18} color={colors.colorDanger} />
              <Text style={styles.dangerText}>{t('groups.ownership.deleteWarning')}</Text>
            </View>

            {isPaid ? (
              <View style={styles.warnBox}>
                <Icon name="info" size={16} color={colors.colorWarning} />
                <Text style={styles.warnText}>{t('groups.ownership.deletePaidWarning')}</Text>
              </View>
            ) : null}

            <Text style={styles.inputLabel}>
              {t('groups.ownership.deleteConfirmLabel', { title: groupTitle })}
            </Text>
            <TextInput
              style={styles.input}
              placeholder={t('groups.ownership.deleteConfirmPlaceholder')}
              placeholderTextColor={colors.textMuted}
              value={confirmInput}
              onChangeText={setConfirmInput}
              editable={!submitting}
              autoCapitalize="none"
              autoCorrect={false}
            />
          </ScrollView>

          <View style={styles.footer}>
            <TouchableOpacity
              style={styles.cancelBtn}
              onPress={handleClose}
              disabled={submitting}
              activeOpacity={0.8}
            >
              <Text style={styles.cancelBtnText}>{t('common.cancel')}</Text>
            </TouchableOpacity>
            <TouchableOpacity
              style={[styles.deleteBtn, !canConfirm && styles.deleteBtnDisabled]}
              onPress={handleDelete}
              disabled={!canConfirm}
              activeOpacity={0.8}
            >
              {submitting ? (
                <ActivityIndicator size="small" color={colors.textOnAccent} />
              ) : (
                <Text style={styles.deleteBtnText}>{t('groups.ownership.deleteConfirmBtn')}</Text>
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
    overlay: {
      flex: 1,
      backgroundColor: colors.bgOverlay,
      justifyContent: 'flex-end',
    },
    card: {
      backgroundColor: colors.bgElevated,
      borderTopLeftRadius: 24,
      borderTopRightRadius: 24,
      paddingTop: 10,
      paddingHorizontal: spacing.lg,
      maxHeight: '85%',
    },
    handle: {
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderStrong,
      alignSelf: 'center',
      marginBottom: 12,
    },
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      marginBottom: spacing.sm,
    },
    title: {
      fontSize: 18,
      fontWeight: '700',
      color: colors.colorDanger,
    },
    closeBtn: {
      width: 34,
      height: 34,
      borderRadius: 17,
      backgroundColor: colors.bgInput,
      alignItems: 'center',
      justifyContent: 'center',
    },
    scroll: {
      flexShrink: 1,
    },
    dangerBox: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: 10,
      backgroundColor: colors.tintError10,
      borderRadius: radius.md,
      padding: spacing.md,
      marginBottom: spacing.sm,
    },
    dangerText: {
      flex: 1,
      fontSize: 13,
      lineHeight: 19,
      color: colors.textPrimary,
    },
    warnBox: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: 8,
      backgroundColor: colors.tintWarning10,
      borderRadius: radius.md,
      padding: spacing.sm,
      marginBottom: spacing.md,
    },
    warnText: {
      flex: 1,
      fontSize: 12.5,
      lineHeight: 18,
      color: colors.textPrimary,
    },
    inputLabel: {
      fontSize: 13.5,
      fontWeight: '600',
      color: colors.textPrimary,
      marginBottom: 6,
    },
    input: {
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.bgInput,
      borderWidth: 1,
      borderColor: colors.borderSubtle,
      paddingHorizontal: 12,
      fontSize: 14.5,
      color: colors.textPrimary,
      marginBottom: spacing.sm,
    },
    footer: {
      flexDirection: 'row',
      gap: 10,
      marginTop: spacing.md,
    },
    cancelBtn: {
      flex: 1,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderSubtle,
      alignItems: 'center',
      justifyContent: 'center',
    },
    cancelBtnText: {
      fontSize: 14.5,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    deleteBtn: {
      flex: 1.5,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.dangerFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    deleteBtnDisabled: {
      opacity: 0.45,
    },
    deleteBtnText: {
      fontSize: 14.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
