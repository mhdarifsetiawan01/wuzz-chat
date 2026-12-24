/**
 * Kotak centang pernyataan usia (13+) dan persetujuan Syarat Layanan + Kebijakan Privasi pada pembuatan akun.
 * Aturan validasinya ada di utils/ageGate.ts; komponen ini hanya tampilan.
 */

import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { getLegalUrls } from '../api/config';
import { useI18n } from '../i18n';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { MIN_AGE_YEARS } from '../utils/ageGate';
import { safeOpenUrl } from '../utils/linkUtils';
import { Icon } from './Icon';

interface AgeConsentCheckboxProps {
  checked: boolean;
  onToggle: () => void;
  disabled?: boolean;
  hasError?: boolean;
}

const open = (url: string) => {
  void safeOpenUrl(url);
};

export const AgeConsentCheckbox: React.FC<AgeConsentCheckboxProps> = ({ checked, onToggle, disabled = false, hasError = false }) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const legalUrls = getLegalUrls(language);
  return (
    <View style={styles.row}>
      <TouchableOpacity
        onPress={onToggle}
        disabled={disabled}
        hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
        activeOpacity={0.7}
        accessibilityRole="checkbox"
        accessibilityState={{ checked, disabled }}
        accessibilityLabel={t('auth.ageConsent.a11y', { age: MIN_AGE_YEARS })}
        style={[styles.box, checked && styles.boxChecked, hasError && !checked && styles.boxError]}
      >
        {checked && <Icon name="check" size={16} color={colors.textOnAccent} />}
      </TouchableOpacity>
      <Text style={styles.text}>
        {t('auth.ageConsent.prefix', { age: MIN_AGE_YEARS })}
        <Text style={styles.link} onPress={() => open(legalUrls.terms)} accessibilityRole="link">
          {t('auth.ageConsent.terms')}
        </Text>
        {t('auth.ageConsent.and')}
        <Text style={styles.link} onPress={() => open(legalUrls.privacy)} accessibilityRole="link">
          {t('auth.ageConsent.privacy')}
        </Text>
        .
      </Text>
    </View>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'flex-start', gap: spacing.md, marginTop: spacing.sm, marginBottom: spacing.md },
  box: {
    width: 24,
    height: 24,
    marginTop: 1,
    borderRadius: radius.sm,
    borderWidth: 1.5,
    borderColor: colors.borderDefault,
    backgroundColor: colors.bgInput,
    alignItems: 'center',
    justifyContent: 'center',
  },
  boxChecked: { backgroundColor: colors.accentFill, borderColor: colors.accentPrimary },
  boxError: { borderColor: colors.colorError },
  text: { ...typography.caption, color: colors.textSecondary, flex: 1 },
  link: { color: colors.accentHover, fontWeight: '600' },
});
};
