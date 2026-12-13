/**
 * WuzzChat Design System — ProfileHeroBackdrop
 * Latar atmosfer halus bergaya Telegram modern di bagian atas layar profil/pengaturan.
 * Menggunakan react-native-svg (tanpa dependensi native tambahan) dan otomatis menyesuaikan tema terang/gelap.
 */

import React, { useId } from 'react';
import { StyleProp, StyleSheet, View, ViewStyle } from 'react-native';
import Svg, { Defs, RadialGradient, Rect, Stop } from 'react-native-svg';
import { useTheme } from '../../theme';

export interface ProfileHeroBackdropProps {
  /** Tinggi area pendar latar belakang (default 260dp). */
  height?: number;
  /** Warna aksen kustom (default colors.accentPrimary). */
  tintColor?: string;
  style?: StyleProp<ViewStyle>;
}

export const ProfileHeroBackdrop: React.FC<ProfileHeroBackdropProps> = ({
  height = 260,
  tintColor,
  style,
}) => {
  const { colors, isDark } = useTheme();
  const gradientId = useId();
  const accent = tintColor ?? colors.accentPrimary;
  const peakOpacity = isDark ? 0.22 : 0.16;
  const midOpacity = isDark ? 0.06 : 0.04;

  return (
    <View
      pointerEvents="none"
      style={[styles.container, { height }, style]}
    >
      <Svg width="100%" height="100%" preserveAspectRatio="none">
        <Defs>
          <RadialGradient
            id={gradientId}
            cx="50%"
            cy="0%"
            rx="75%"
            ry="95%"
            fx="50%"
            fy="0%"
          >
            <Stop offset="0%" stopColor={accent} stopOpacity={peakOpacity} />
            <Stop offset="55%" stopColor={accent} stopOpacity={midOpacity} />
            <Stop offset="100%" stopColor={colors.bgBase} stopOpacity={0} />
          </RadialGradient>
        </Defs>
        <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${gradientId})`} />
      </Svg>
    </View>
  );
};

const styles = StyleSheet.create({
  container: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    overflow: 'hidden',
  },
});
