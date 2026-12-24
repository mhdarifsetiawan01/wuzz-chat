/**
 * Active Call Overlay Component (Aurora Dark Mode)
 * Fullscreen calling screen with caller/callee profile, connection status,
 * live call duration timer, and in-call controls (Mute, Speaker, Hangup).
 * Reference: docs/plans/active/DECISION_LOG.md DEC-M28, DEC-M29, DEC-M30
 */

import React from 'react';
import {
  Modal,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useCall } from '../context';
import { useI18n } from '../i18n';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { IconText } from './IconText';
import { Avatar } from './Avatar';

function formatCallDuration(seconds: number): string {
  const mins = Math.floor(seconds / 60);
  const secs = seconds % 60;
  const mm = mins < 10 ? `0${mins}` : `${mins}`;
  const ss = secs < 10 ? `0${secs}` : `${secs}`;
  return `${mm}:${ss}`;
}

export const ActiveCallOverlay: React.FC = () => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const {
    activeCall,
    callDuration,
    isMuted,
    isSpeaker,
    endCall,
    toggleMute,
    toggleSpeaker,
  } = useCall();

  const isVisible =
    !!activeCall &&
    activeCall.status !== 'idle' &&
    activeCall.status !== 'incoming_ringing';

  if (!isVisible || !activeCall) return null;

  const getStatusText = () => {
    switch (activeCall.status) {
      case 'outgoing_calling':
        return t('calls.active.calling');
      case 'connecting':
        return t('calls.active.connecting');
      case 'connected':
        // Status sinyal "connected" hanya berarti panggilan dijawab; timer baru jalan bila media WebRTC tersambung.
        if (activeCall.mediaState === 'connected') return formatCallDuration(callDuration);
        if (activeCall.mediaState === 'failed') return t('calls.active.audioFailed');
        if (activeCall.mediaState === 'disconnected') return t('calls.active.reconnecting');
        return t('calls.active.connectingAudio');
      case 'ended':
        return activeCall.endReason || t('calls.active.ended');
      default:
        return '';
    }
  };

  const getStatusColor = () => {
    switch (activeCall.status) {
      case 'connected':
        if (activeCall.mediaState === 'failed') return colors.colorError;
        return activeCall.mediaState === 'connected' ? colors.accentPrimary : colors.textSecondary;
      case 'ended':
        return colors.colorError;
      default:
        return colors.textSecondary;
    }
  };

  return (
    <Modal
      visible={isVisible}
      transparent={false}
      animationType="slide"
      statusBarTranslucent
      // Jangan memutus panggilan secara tidak sengaja saat pengguna menekan tombol Back Android.
      onRequestClose={() => {}}
    >
      <View
        style={[
          styles.container,
          {
            paddingTop: Math.max(insets.top, spacing.md),
            paddingBottom: Math.max(insets.bottom, spacing.lg),
          },
        ]}
      >
        {/* Top Header info */}
        <View style={styles.headerSection}>
          <View style={styles.securityBadge}>
            <IconText style={styles.securityBadgeIcon}>🔒</IconText>
            <Text style={styles.securityBadgeText}>P2P Voice Call • WebRTC</Text>
          </View>
        </View>

        {/* Center Profile & Status Area */}
        <View style={styles.profileSection}>
          <View style={styles.avatarWrapper}>
            <Avatar
              name={activeCall.peerNickname || t('chat.input.defaultUser')}
              avatarUrl={activeCall.peerAvatar}
              size={120}
            />
          </View>
          <Text style={styles.peerName} numberOfLines={1}>
            {activeCall.peerNickname || t('calls.incoming.userFallback')}
          </Text>
          <View style={styles.statusBadge}>
            {activeCall.status === 'connected' && activeCall.mediaState === 'connected' && (
              <View style={[styles.liveDot, { backgroundColor: getStatusColor() }]} />
            )}
            <Text style={[styles.statusText, { color: getStatusColor() }]}>
              {getStatusText()}
            </Text>
          </View>
        </View>

        {/* Bottom Call Controls */}
        <View style={styles.controlsSection}>
          <View style={styles.controlsRow}>
            {/* Mute Mic Button */}
            <View style={styles.controlWrapper}>
              <TouchableOpacity
                style={[
                  styles.controlButton,
                  isMuted && styles.controlButtonActive,
                ]}
                onPress={toggleMute}
                disabled={activeCall.status === 'ended'}
                activeOpacity={0.75}
              >
                <IconText style={styles.controlIcon}>{isMuted ? '🔇' : '🎙️'}</IconText>
              </TouchableOpacity>
              <Text style={styles.controlLabel}>{isMuted ? 'Muted' : 'Mute'}</Text>
            </View>

            {/* Hangup / End Call Button */}
            <View style={styles.controlWrapper}>
              <TouchableOpacity
                style={[styles.controlButton, styles.hangupButton]}
                onPress={endCall}
                activeOpacity={0.8}
              >
                <IconText style={styles.hangupIcon}>📵</IconText>
              </TouchableOpacity>
              <Text style={styles.controlLabel}>Tutup</Text>
            </View>

            {/* Speakerphone Toggle Button */}
            <View style={styles.controlWrapper}>
              <TouchableOpacity
                style={[
                  styles.controlButton,
                  isSpeaker && styles.controlButtonActive,
                ]}
                onPress={toggleSpeaker}
                disabled={activeCall.status === 'ended'}
                activeOpacity={0.75}
              >
                <IconText style={styles.controlIcon}>{isSpeaker ? '🔊' : '🔈'}</IconText>
              </TouchableOpacity>
              <Text style={styles.controlLabel}>
                {isSpeaker ? 'Speaker' : 'Earpiece'}
              </Text>
            </View>
          </View>
        </View>
      </View>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.bgBase,
    justifyContent: 'space-between',
    paddingVertical: spacing.xl,
    paddingHorizontal: spacing.lg,
  },
  headerSection: {
    alignItems: 'center',
    paddingTop: spacing.lg,
  },
  securityBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgElevated,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: radius.full,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    gap: spacing.xs,
  },
  securityBadgeIcon: {
    fontSize: 12,
  },
  securityBadgeText: {
    ...typography.caption,
    color: colors.textSecondary,
    fontWeight: '600',
  },
  profileSection: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarWrapper: {
    marginBottom: spacing.lg,
    shadowColor: colors.accentPrimary,
    shadowOffset: { width: 0, height: 8 },
    shadowOpacity: 0.25,
    shadowRadius: 18,
    elevation: 10,
  },
  peerName: {
    ...typography.h1,
    color: colors.textPrimary,
    textAlign: 'center',
    marginBottom: spacing.xs,
  },
  statusBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginTop: spacing.xs,
  },
  liveDot: {
    width: 8,
    height: 8,
    borderRadius: 4,
  },
  statusText: {
    ...typography.body,
    fontWeight: '600',
    fontSize: 16,
  },
  controlsSection: {
    paddingBottom: spacing.xxl,
  },
  controlsRow: {
    flexDirection: 'row',
    justifyContent: 'space-around',
    alignItems: 'center',
  },
  controlWrapper: {
    alignItems: 'center',
    gap: spacing.xs,
  },
  controlButton: {
    width: 64,
    height: 64,
    borderRadius: 32,
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    justifyContent: 'center',
    alignItems: 'center',
  },
  controlButtonActive: {
    backgroundColor: colors.tintAccent10,
    borderColor: colors.accentPrimary,
  },
  hangupButton: {
    width: 72,
    height: 72,
    borderRadius: 36,
    backgroundColor: colors.dangerFill,
    borderColor: colors.colorError,
    shadowColor: colors.colorError,
    shadowOffset: { width: 0, height: 6 },
    shadowOpacity: 0.4,
    shadowRadius: 12,
    elevation: 12,
  },
  controlIcon: {
    fontSize: 24,
  },
  hangupIcon: {
    fontSize: 30,
  },
  controlLabel: {
    ...typography.caption,
    color: colors.textSecondary,
    fontWeight: '500',
  },
});
};
