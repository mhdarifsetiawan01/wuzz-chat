import React, { useCallback, useEffect, useState, useSyncExternalStore } from 'react';
import { ActivityIndicator, AppState, Modal, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { useI18n } from '../i18n';
import { useAuth } from '../context/AuthContext';
import { useCall } from '../context/CallContext';
import { useLive } from '../context/LiveContext';
import { appConfigStore } from '../services/appConfigStore';
import { maintenanceStore } from '../services/maintenanceStore';
import { ColorTokens, radius, shadows, spacing, useTheme, useThemedStyles } from '../theme';
import { Button } from './Button';
import { Icon } from './Icon';

export function MaintenanceModal() {
  const { t } = useI18n();
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const status = useSyncExternalStore(maintenanceStore.subscribe, maintenanceStore.getSnapshot);
  const { user, logout } = useAuth();
  const { activeCall, endCall } = useCall();
  const { activeRoom, leaveRoomLocal } = useLive();
  const mode = status?.mode;
  const retryAt = status?.retryAt;
  const [now, setNow] = useState(Date.now);
  const [checking, setChecking] = useState(false);
  const [switching, setSwitching] = useState(false);

  useEffect(() => {
    if (mode && activeCall && activeCall.status !== 'ended') endCall();
  }, [mode, activeCall, endCall]);

  useEffect(() => {
    if (mode && activeRoom) leaveRoomLocal();
  }, [mode, activeRoom, leaveRoomLocal]);

  async function switchAccount() {
    setSwitching(true);
    try {
      if (user) await logout();
      maintenanceStore.leaveFeatureNotice();
    } finally {
      setSwitching(false);
    }
  }

  const check = useCallback(async () => {
    setChecking(true);
    try {
      await appConfigStore.refresh(true);
    } finally {
      setChecking(false);
    }
  }, []);

  useEffect(() => {
    if (retryAt === undefined) return;
    setNow(Date.now());
    const ticking = setInterval(() => setNow(Date.now()), 1000);
    const timer = setTimeout(() => {
      if (AppState.currentState === 'active') void check();
    }, Math.min(Math.max(0, retryAt - Date.now()), 2_147_483_647));
    return () => {
      clearInterval(ticking);
      clearTimeout(timer);
    };
  }, [retryAt, check]);

  if (!status) return null;
  const seconds = Math.max(0, Math.ceil((status.retryAt - Math.max(now, Date.now())) / 1000));
  const minutes = Math.floor(seconds / 60);
  const countdown = `${String(minutes).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;

  return (
    <Modal transparent animationType="fade" statusBarTranslucent onRequestClose={() => {}}>
      <SafeAreaView style={styles.backdrop}>
        <ScrollView contentContainerStyle={styles.center}>
          <View style={styles.card} accessibilityViewIsModal>
            <View style={styles.halo} importantForAccessibility="no-hide-descendants">
              <View style={styles.icon}>
                <Icon name="hourglass" size={30} color={colors.colorInfoText} />
              </View>
            </View>
            <View style={styles.copy}>
              <Text accessibilityRole="header" style={styles.title}>{t('global.maintenance.title')}</Text>
              <Text style={styles.message}>{t('global.maintenance.body')}</Text>
            </View>
            {checking || seconds > 0 ? (
              <View style={styles.status} accessible
                accessibilityLabel={checking ? t('global.maintenance.checking') : t('global.maintenance.retryIn', { seconds })}>
                {checking
                  ? <ActivityIndicator size="small" color={colors.colorInfoText} />
                  : <Icon name="clock" size={18} color={colors.colorInfoText} />}
                <Text style={styles.statusLabel}>
                  {t(checking ? 'global.maintenance.checking' : 'global.maintenance.nextCheck')}
                </Text>
                {!checking && <Text style={styles.countdown}>{countdown}</Text>}
              </View>
            ) : (
              <Button accessibilityRole="button" title={t('common.retry')} onPress={check} />
            )}
            {mode === 'feature' && (
              <Button variant="secondary" title={t('global.maintenance.testerLogin')}
                onPress={switchAccount} disabled={switching} />
            )}
            <View style={styles.reassurance}>
              <Icon name="shield" size={16} color={colors.textSecondary} />
              <Text style={styles.reassuranceText}>{t('global.maintenance.reassurance')}</Text>
            </View>
          </View>
        </ScrollView>
      </SafeAreaView>
    </Modal>
  );
}

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  backdrop: { flex: 1, backgroundColor: colors.bgOverlay },
  center: { flexGrow: 1, alignItems: 'center', justifyContent: 'center', padding: spacing.xl },
  card: {
    ...shadows.modal,
    width: '100%',
    maxWidth: 360,
    padding: spacing.xxl,
    gap: spacing.xl,
    borderRadius: radius.xl,
    backgroundColor: colors.bgCardSolid,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.borderDefault,
  },
  halo: {
    alignSelf: 'center',
    padding: spacing.sm,
    borderRadius: radius.full,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.tintAccent30,
    backgroundColor: colors.tintAccent10,
  },
  icon: { width: 60, height: 60, borderRadius: radius.full, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.tintAccent20 },
  copy: { gap: spacing.sm },
  title: { fontWeight: '700', fontSize: 23, color: colors.textPrimary, textAlign: 'center' },
  message: { fontSize: 14, lineHeight: 21, color: colors.textSecondary, textAlign: 'center' },
  status: {
    flexDirection: 'row',
    minHeight: 48,
    alignItems: 'center',
    gap: spacing.sm,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
    borderRadius: radius.md,
    backgroundColor: colors.bgInput,
  },
  statusLabel: { flex: 1, fontSize: 13, fontWeight: '600', color: colors.textPrimary },
  countdown: { fontVariant: ['tabular-nums'], fontSize: 14, fontWeight: '700', color: colors.colorInfoText },
  reassurance: { alignSelf: 'center', flexDirection: 'row', alignItems: 'center', paddingHorizontal: spacing.xs, gap: spacing.sm },
  reassuranceText: { flexShrink: 1, fontSize: 12, color: colors.textSecondary },
});
