/**
 * Bottom Sheet Kontrol Panggung (Stage Guests) & Moderasi Cepat untuk LiveRoomScreen.
 */

import React, { useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { LiveModerationAction, LiveStageAction, LiveStageParticipant } from '../../api/live';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { BottomSheetModal } from '../BottomSheetModal';
import { Icon } from '../Icon';
import { showLivePermissionFailure } from '../../services/liveMediaPermissions';

export interface StageControlSheetProps {
  visible: boolean;
  isHostOrCreator: boolean;
  currentUserId: string;
  stageEnabled: boolean;
  maxStageGuests: number;
  participants: LiveStageParticipant[];
  onClose: () => void;
  onRequestStage: () => Promise<void>;
  onManageStage: (userId: string, action: LiveStageAction) => Promise<void>;
  onModerateViewer: (userId: string, action: LiveModerationAction) => Promise<void>;
}

export const StageControlSheet: React.FC<StageControlSheetProps> = ({
  visible,
  isHostOrCreator,
  currentUserId,
  stageEnabled,
  maxStageGuests,
  participants,
  onClose,
  onRequestStage,
  onManageStage,
  onModerateViewer,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState('');

  const onStage = participants.filter((p) => p.state === 'on_stage');
  const requested = participants.filter((p) => p.state === 'requested');
  const myEntry = participants.find((p) => p.user_id === currentUserId);

  const runAction = async (key: string, fn: () => Promise<void>) => {
    if (busyKey) return;
    setBusyKey(key);
    setError('');
    try {
      await fn();
    } catch (err: any) {
      if (!showLivePermissionFailure(err)) setError(err?.message || 'Gagal memproses aksi panggung.');
    } finally {
      setBusyKey(null);
    }
  };

  return (
    <BottomSheetModal
      visible={visible}
      onClose={onClose}
      title={isHostOrCreator ? `Panggung (${onStage.length}/${maxStageGuests})` : 'Naik Panggung'}
    >
      <View style={styles.wrap}>
        {error ? <Text style={styles.errorText}>{error}</Text> : null}

        {!isHostOrCreator ? (
          <View style={styles.viewerBox}>
            <Text style={styles.desc}>
              {!stageEnabled
                ? 'Fitur tamu naik panggung sedang dinonaktifkan.'
                : myEntry?.state === 'on_stage'
                  ? 'Anda sedang berada di panggung bersama Host.'
                  : myEntry?.state === 'invited'
                    ? 'Host mengundang Anda untuk naik ke panggung!'
                    : myEntry?.state === 'requested'
                      ? 'Permintaan naik panggung Anda sedang menunggu persetujuan Host.'
                      : `Ajukan permintaan naik panggung untuk bergabung berbicara bersama Host (maks ${maxStageGuests} tamu).`}
            </Text>
            {stageEnabled && myEntry?.state === 'invited' && (
              <TouchableOpacity
                style={styles.primaryBtn}
                disabled={Boolean(busyKey)}
                onPress={() => runAction('accept', () => onManageStage(currentUserId, 'accept'))}
              >
                {busyKey === 'accept' ? (
                  <ActivityIndicator size="small" color={colors.textOnAccent} />
                ) : (
                  <Text style={styles.primaryBtnText}>Terima & Naik Panggung</Text>
                )}
              </TouchableOpacity>
            )}
            {stageEnabled && (!myEntry || myEntry.state === 'removed') && (
              <TouchableOpacity
                style={styles.primaryBtn}
                disabled={Boolean(busyKey)}
                onPress={() => runAction('req', onRequestStage)}
              >
                {busyKey === 'req' ? (
                  <ActivityIndicator size="small" color={colors.textOnAccent} />
                ) : (
                  <Text style={styles.primaryBtnText}>Ajukan Naik Panggung</Text>
                )}
              </TouchableOpacity>
            )}
          </View>
        ) : (
          <ScrollView style={styles.listScroll} showsVerticalScrollIndicator={false}>
            <Text style={styles.sectionTitle}>DI PANGGUNG ({onStage.length}/{maxStageGuests})</Text>
            {onStage.length === 0 ? (
              <Text style={styles.emptyText}>Belum ada tamu di panggung.</Text>
            ) : (
              onStage.map((p) => (
                <View key={p.user_id} style={styles.row}>
                  <View style={styles.rowInfo}>
                    <Text style={styles.rowName}>{p.display_name || p.user_id}</Text>
                    <Text style={styles.rowMeta}>
                      {p.is_muted_by_host ? 'Dibisukan Host' : 'Aktif berbicara'}
                    </Text>
                  </View>
                  <View style={styles.rowActions}>
                    <TouchableOpacity
                      style={styles.smallBtn}
                      onPress={() =>
                        runAction(`mute:${p.user_id}`, () =>
                          onManageStage(p.user_id, p.is_muted_by_host ? 'unmute' : 'mute')
                        )
                      }
                    >
                      <Icon
                        name={p.is_muted_by_host ? 'mic' : 'mute'}
                        size={15}
                        color={colors.textPrimary}
                      />
                    </TouchableOpacity>
                    <TouchableOpacity
                      style={styles.smallBtn}
                      onPress={() =>
                        runAction(`rm:${p.user_id}`, () => onManageStage(p.user_id, 'remove'))
                      }
                    >
                      <Text style={styles.smallBtnText}>Turunkan</Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      style={styles.dangerSmallBtn}
                      onPress={() =>
                        runAction(`kick:${p.user_id}`, () => onModerateViewer(p.user_id, 'kick'))
                      }
                    >
                      <Text style={styles.dangerSmallBtnText}>Kick</Text>
                    </TouchableOpacity>
                  </View>
                </View>
              ))
            )}

            <Text style={[styles.sectionTitle, { marginTop: spacing.md }]}>
              PERMINTAAN NAIK PANGGUNG ({requested.length})
            </Text>
            {requested.length === 0 ? (
              <Text style={styles.emptyText}>Belum ada permintaan masuk.</Text>
            ) : (
              requested.map((p) => (
                <View key={p.user_id} style={styles.row}>
                  <View style={styles.rowInfo}>
                    <Text style={styles.rowName}>{p.display_name || p.user_id}</Text>
                    <Text style={styles.rowMeta}>Meminta naik panggung</Text>
                  </View>
                  <View style={styles.rowActions}>
                    <TouchableOpacity
                      style={styles.approveBtn}
                      onPress={() =>
                        runAction(`app:${p.user_id}`, () => onManageStage(p.user_id, 'approve'))
                      }
                    >
                      <Text style={styles.approveBtnText}>Setujui</Text>
                    </TouchableOpacity>
                    <TouchableOpacity
                      style={styles.smallBtn}
                      onPress={() =>
                        runAction(`rej:${p.user_id}`, () => onManageStage(p.user_id, 'reject'))
                      }
                    >
                      <Text style={styles.smallBtnText}>Tolak</Text>
                    </TouchableOpacity>
                  </View>
                </View>
              ))
            )}
          </ScrollView>
        )}
      </View>
    </BottomSheetModal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    wrap: {
      gap: spacing.sm,
    },
    errorText: {
      fontSize: 12.5,
      color: colors.colorErrorText,
    },
    viewerBox: {
      gap: spacing.md,
    },
    desc: {
      fontSize: 14,
      color: colors.textSecondary,
      lineHeight: 20,
    },
    primaryBtn: {
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    primaryBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    listScroll: {
      maxHeight: 320,
      flexShrink: 1,
    },
    sectionTitle: {
      fontSize: 11.5,
      fontWeight: '700',
      color: colors.textSecondary,
      letterSpacing: 0.5,
      marginBottom: spacing.xs,
    },
    emptyText: {
      fontSize: 13,
      color: colors.textMuted,
      paddingVertical: spacing.xs,
    },
    row: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingVertical: spacing.sm,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderDefault,
      gap: spacing.sm,
    },
    rowInfo: {
      flex: 1,
      minWidth: 0,
    },
    rowName: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    rowMeta: {
      fontSize: 12,
      color: colors.textSecondary,
    },
    rowActions: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
    },
    smallBtn: {
      paddingHorizontal: spacing.sm,
      paddingVertical: 6,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
    },
    smallBtnText: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    approveBtn: {
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: 6,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
    },
    approveBtnText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    dangerSmallBtn: {
      paddingHorizontal: spacing.sm,
      paddingVertical: 6,
      borderRadius: radius.md,
      backgroundColor: colors.dangerFill,
    },
    dangerSmallBtnText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
