import React, { useMemo, useState } from 'react';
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
import { GroupMember, TransferOwnershipResponse } from '../../api/types';
import { useI18n } from '../../i18n';
import { showAlert } from '../../services/dialog';
import { getUserErrorMessage } from '../../utils/errorNormalizer';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { extractOwnershipErrorCode } from '../../utils/groupOwnership';
import { Avatar } from '../Avatar';
import { Icon } from '../Icon';

export interface TransferOwnershipModalProps {
  visible: boolean;
  groupId: string;
  currentUserId: string;
  members: GroupMember[];
  isPaid?: boolean;
  onClose: () => void;
  onTransferred: (target: GroupMember, result: TransferOwnershipResponse) => void;
}

export const TransferOwnershipModal: React.FC<TransferOwnershipModalProps> = ({
  visible,
  groupId,
  currentUserId,
  members,
  isPaid = false,
  onClose,
  onTransferred,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();

  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState<GroupMember | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const candidates = useMemo(() => {
    const q = query.trim().toLowerCase();
    return members
      .filter((m) => m.user_id !== currentUserId && m.role !== 'creator')
      .filter((m) => {
        if (!q) return true;
        return (
          (m.display_name || '').toLowerCase().includes(q) ||
          (m.username || '').toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        if (a.role === 'admin' && b.role !== 'admin') return -1;
        if (a.role !== 'admin' && b.role === 'admin') return 1;
        return (a.display_name || a.username).localeCompare(b.display_name || b.username);
      });
  }, [members, currentUserId, query]);

  const handleClose = () => {
    if (submitting) return;
    setQuery('');
    setSelected(null);
    onClose();
  };

  const handleConfirmTransfer = () => {
    if (!selected || submitting) return;
    const target = selected;
    const targetName = target.display_name || `@${target.username}`;

    showAlert(
      t('groups.ownership.transferConfirmTitle'),
      t('groups.ownership.transferConfirmBody', { name: targetName }),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('groups.ownership.transferConfirmBtn'),
          style: 'destructive',
          onPress: async () => {
            setSubmitting(true);
            try {
              const res = await groupsApi.transferOwnership(groupId, target.user_id);
              setQuery('');
              setSelected(null);
              onTransferred(target, res);
            } catch (err: any) {
              const parsed = extractOwnershipErrorCode(err);
              if (parsed.code === 'active_live_session') {
                showAlert(t('common.error'), t('groups.ownership.errActiveLive'));
              } else {
                showAlert(t('common.error'), getUserErrorMessage(err, t('common.error')));
              }
            } finally {
              setSubmitting(false);
            }
          },
        },
      ]
    );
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
            <Text style={styles.title}>{t('groups.ownership.transferSheetTitle')}</Text>
            <TouchableOpacity
              onPress={handleClose}
              style={styles.closeBtn}
              disabled={submitting}
              accessibilityLabel={t('common.close')}
            >
              <Icon name="close" size={20} color={colors.textSecondary} />
            </TouchableOpacity>
          </View>

          {isPaid ? (
            <View style={styles.noticeBox}>
              <Icon name="info" size={16} color={colors.colorWarning} />
              <Text style={styles.noticeText}>{t('groups.ownership.transferPaidNotice')}</Text>
            </View>
          ) : null}

          <View style={styles.searchBox}>
            <Icon name="search" size={18} color={colors.textMuted} />
            <TextInput
              style={styles.searchInput}
              placeholder={t('groups.ownership.transferSearchPlaceholder')}
              placeholderTextColor={colors.textMuted}
              value={query}
              onChangeText={setQuery}
              editable={!submitting}
            />
          </View>

          <ScrollView
            style={styles.scroll}
            showsVerticalScrollIndicator={false}
            keyboardShouldPersistTaps="handled"
          >
            {candidates.length === 0 ? (
              <Text style={styles.emptyText}>{t('groups.ownership.transferEmpty')}</Text>
            ) : (
              candidates.map((m) => {
                const isSelected = selected?.user_id === m.user_id;
                return (
                  <TouchableOpacity
                    key={m.user_id}
                    style={[styles.memberRow, isSelected && styles.memberRowSelected]}
                    onPress={() => setSelected(m)}
                    disabled={submitting}
                    activeOpacity={0.75}
                  >
                    <Avatar
                      name={m.display_name || m.username}
                      avatarUrl={m.avatar_url}
                      size={40}
                    />
                    <View style={styles.memberBody}>
                      <Text style={styles.memberName} numberOfLines={1}>
                        {m.display_name || m.username}
                      </Text>
                      <Text style={styles.memberMeta} numberOfLines={1}>
                        @{m.username} · {m.role === 'admin' ? 'Admin' : 'Member'}
                      </Text>
                    </View>
                    <View style={[styles.radio, isSelected && styles.radioSelected]}>
                      {isSelected ? <Icon name="check" size={14} color={colors.textOnAccent} /> : null}
                    </View>
                  </TouchableOpacity>
                );
              })
            )}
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
              style={[styles.confirmBtn, (!selected || submitting) && styles.confirmBtnDisabled]}
              onPress={handleConfirmTransfer}
              disabled={!selected || submitting}
              activeOpacity={0.8}
            >
              {submitting ? (
                <ActivityIndicator size="small" color={colors.textOnAccent} />
              ) : (
                <Text style={styles.confirmBtnText}>{t('groups.ownership.transferConfirmBtn')}</Text>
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
      color: colors.textPrimary,
    },
    closeBtn: {
      width: 34,
      height: 34,
      borderRadius: 17,
      backgroundColor: colors.bgInput,
      alignItems: 'center',
      justifyContent: 'center',
    },
    noticeBox: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: 8,
      backgroundColor: colors.tintWarning10,
      borderRadius: radius.md,
      padding: spacing.sm,
      marginBottom: spacing.sm,
    },
    noticeText: {
      flex: 1,
      fontSize: 12.5,
      lineHeight: 18,
      color: colors.textPrimary,
    },
    searchBox: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 8,
      backgroundColor: colors.bgInput,
      borderRadius: radius.md,
      paddingHorizontal: 12,
      height: 42,
      marginBottom: spacing.sm,
    },
    searchInput: {
      flex: 1,
      fontSize: 14,
      color: colors.textPrimary,
      paddingVertical: 0,
    },
    scroll: {
      flexShrink: 1,
    },
    emptyText: {
      fontSize: 13.5,
      color: colors.textSecondary,
      textAlign: 'center',
      paddingVertical: spacing.lg,
    },
    memberRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingVertical: 10,
      paddingHorizontal: spacing.sm,
      borderRadius: radius.md,
      gap: 12,
      marginBottom: 4,
    },
    memberRowSelected: {
      backgroundColor: colors.bgSurface,
    },
    memberBody: {
      flex: 1,
      minWidth: 0,
    },
    memberName: {
      fontSize: 14.5,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    memberMeta: {
      fontSize: 12.5,
      color: colors.textSecondary,
      marginTop: 2,
    },
    radio: {
      width: 22,
      height: 22,
      borderRadius: 11,
      borderWidth: 2,
      borderColor: colors.borderStrong,
      alignItems: 'center',
      justifyContent: 'center',
    },
    radioSelected: {
      backgroundColor: colors.accentPrimary,
      borderColor: colors.accentPrimary,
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
    confirmBtn: {
      flex: 1.4,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    confirmBtnDisabled: {
      opacity: 0.45,
    },
    confirmBtnText: {
      fontSize: 14.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
