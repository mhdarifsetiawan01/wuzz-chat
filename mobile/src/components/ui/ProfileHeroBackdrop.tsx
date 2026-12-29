/**
 * WuzzChat Design System — ProfileHeroBackdrop
 * Latar atmosfer halus bergaya Telegram modern di bagian atas layar profil/pengaturan.
 * Menggunakan react-native-svg (tanpa dependensi native tambahan) dan otomatis menyesuaikan tema terang/gelap.
 */

import React, { useId } from 'react';
import { StyleProp, StyleSheet, View, ViewStyle } from 'react-native';
import Svg, { Defs, LinearGradient, RadialGradient, Rect, Stop } from 'react-native-svg';
import { useTheme } from '../../theme';

export interface ProfileHeroBackdropProps {
  /** Tinggi area pendar latar belakang (default 260dp). */
  height?: number;
  /** Warna aksen kustom (default colors.accentPrimary). */
  tintColor?: string;
  /** 'subtle' (default, kompatibel layar lama) | 'azureMesh' (hero mesh WuzzChat V2). */
  variant?: 'subtle' | 'azureMesh';
  style?: StyleProp<ViewStyle>;
}

export const ProfileHeroBackdrop: React.FC<ProfileHeroBackdropProps> = ({
  height = 260,
  tintColor,
  variant = 'subtle',
  style,
}) => {
  const { colors, isDark } = useTheme();
  const baseId = useId();
  const gradientId = `${baseId}-subtle`;
  const meshId = `${baseId}-mesh`;
  const glowLeftId = `${baseId}-glow-l`;
  const glowRightId = `${baseId}-glow-r`;
  const fadeId = `${baseId}-fade`;

  if (variant === 'azureMesh') {
    return (
      <View
        pointerEvents="none"
        style={[styles.container, { height }, style]}
      >
        <Svg width="100%" height="100%" preserveAspectRatio="none">
          <Defs>
            <LinearGradient id={meshId} x1="0%" y1="0%" x2="100%" y2="100%">
              <Stop offset="0%" stopColor={colors.heroMeshStart} stopOpacity={1} />
              <Stop offset="52%" stopColor={colors.heroMeshMid} stopOpacity={1} />
              <Stop offset="100%" stopColor={colors.heroMeshEnd} stopOpacity={1} />
            </LinearGradient>
            <RadialGradient id={glowLeftId} cx="16%" cy="22%" rx="52%" ry="52%" fx="16%" fy="22%">
              <Stop offset="0%" stopColor={colors.accentHover} stopOpacity={isDark ? 0.24 : 0.26} />
              <Stop offset="100%" stopColor={colors.heroMeshStart} stopOpacity={0} />
            </RadialGradient>
            <RadialGradient id={glowRightId} cx="84%" cy="14%" rx="56%" ry="56%" fx="84%" fy="14%">
              <Stop offset="0%" stopColor={colors.textOnAccent} stopOpacity={isDark ? 0.14 : 0.28} />
              <Stop offset="100%" stopColor={colors.heroMeshMid} stopOpacity={0} />
            </RadialGradient>
            <LinearGradient id={fadeId} x1="0%" y1="0%" x2="0%" y2="100%">
              <Stop offset="0%" stopColor={colors.bgBase} stopOpacity={0} />
              <Stop offset="58%" stopColor={colors.bgBase} stopOpacity={0} />
              <Stop offset="84%" stopColor={colors.bgBase} stopOpacity={0.65} />
              <Stop offset="100%" stopColor={colors.bgBase} stopOpacity={1} />
            </LinearGradient>
          </Defs>
          <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${meshId})`} />
          <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${glowLeftId})`} />
          <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${glowRightId})`} />
          <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${fadeId})`} />
        </Svg>
      </View>
    );
  }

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
