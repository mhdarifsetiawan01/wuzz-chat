/**
 * WuzzChat Design System — ProfileHeroBackdrop
 * Hero banner modern dengan potongan horizontal tegas (tanpa fade kabut) dan kurva Azure Mesh.
 * Siap masa depan untuk fitur custom hero banner profil & grup melalui prop `bannerSource`.
 */

import React, { useId } from 'react';
import { Image, StyleProp, StyleSheet, View, ViewStyle } from 'react-native';
import Svg, { Defs, LinearGradient, Path, RadialGradient, Rect, Stop } from 'react-native-svg';
import { useTheme } from '../../theme';

export type HeroBannerPreset = 'wuzzAzure';

/**
 * Kontrak siap masa depan untuk custom hero banner profil & grup.
 * Default saat ini: `{ type: 'mesh', preset: 'wuzzAzure' }`.
 */
export type HeroBannerSource =
  | { type: 'mesh'; preset?: HeroBannerPreset }
  | { type: 'image'; uri: string };

export interface ProfileHeroBackdropProps {
  /** Tinggi area hero banner (default 260dp untuk subtle, ~138+insets.top untuk azureMesh). */
  height?: number;
  /** Warna aksen kustom (default colors.accentPrimary). */
  tintColor?: string;
  /** 'subtle' (default, kompatibel layar lama) | 'azureMesh' (hero mesh WuzzChat V2 cut-off tegas). */
  variant?: 'subtle' | 'azureMesh';
  /** Sumber banner kustom opsional (siap masa depan: preset mesh atau URI gambar). */
  bannerSource?: HeroBannerSource | null;
  style?: StyleProp<ViewStyle>;
}

function isSafeBannerImageUri(uri: unknown): uri is string {
  if (typeof uri !== 'string') return false;
  const trimmed = uri.trim();
  if (!trimmed || /[\u0000-\u001f\u007f\s]/.test(trimmed)) return false;
  return /^https?:\/\/[^/\s]+/i.test(trimmed);
}

export const ProfileHeroBackdrop: React.FC<ProfileHeroBackdropProps> = ({
  height = 260,
  tintColor,
  variant = 'subtle',
  bannerSource,
  style,
}) => {
  const { colors, isDark } = useTheme();
  const baseId = useId();
  const gradientId = `${baseId}-subtle`;
  const meshId = `${baseId}-mesh`;
  const glowLeftId = `${baseId}-glow-l`;
  const glowRightId = `${baseId}-glow-r`;
  const waveId = `${baseId}-wave`;

  // Siap masa depan: render gambar custom banner dengan validasi skema aman & scrim halus
  if (bannerSource?.type === 'image' && isSafeBannerImageUri(bannerSource.uri)) {
    return (
      <View pointerEvents="none" style={[styles.container, { height }, style]}>
        <Image
          source={{ uri: bannerSource.uri.trim() }}
          style={StyleSheet.absoluteFill}
          resizeMode="cover"
        />
        <View style={styles.imageScrim} />
      </View>
    );
  }

  if (variant === 'azureMesh') {
    return (
      <View
        pointerEvents="none"
        style={[styles.container, { height }, style]}
      >
        <Svg width="100%" height="100%" viewBox="0 0 360 180" preserveAspectRatio="none">
          <Defs>
            <LinearGradient id={meshId} x1="0%" y1="0%" x2="100%" y2="100%">
              <Stop offset="0%" stopColor={colors.heroMeshStart} stopOpacity={1} />
              <Stop offset="48%" stopColor={colors.heroMeshMid} stopOpacity={1} />
              <Stop offset="100%" stopColor={colors.heroMeshEnd} stopOpacity={1} />
            </LinearGradient>
            <RadialGradient id={glowLeftId} cx="18%" cy="28%" rx="56%" ry="60%" fx="18%" fy="28%">
              <Stop offset="0%" stopColor="#7dd3fc" stopOpacity={isDark ? 0.22 : 0.42} />
              <Stop offset="100%" stopColor={colors.heroMeshStart} stopOpacity={0} />
            </RadialGradient>
            <RadialGradient id={glowRightId} cx="86%" cy="20%" rx="50%" ry="55%" fx="86%" fy="20%">
              <Stop offset="0%" stopColor="#1d4ed8" stopOpacity={isDark ? 0.42 : 0.36} />
              <Stop offset="100%" stopColor={colors.heroMeshEnd} stopOpacity={0} />
            </RadialGradient>
            <LinearGradient id={waveId} x1="0%" y1="0%" x2="100%" y2="100%">
              <Stop offset="0%" stopColor="#ffffff" stopOpacity={isDark ? 0.10 : 0.24} />
              <Stop offset="100%" stopColor="#ffffff" stopOpacity={0.02} />
            </LinearGradient>
          </Defs>
          <Rect x="0" y="0" width="360" height="180" fill={`url(#${meshId})`} />
          <Rect x="0" y="0" width="360" height="180" fill={`url(#${glowLeftId})`} />
          <Rect x="0" y="0" width="360" height="180" fill={`url(#${glowRightId})`} />
          {/* Kurva ribbon mesh halus untuk dimensi modern tanpa mengaburkan garis potong bawah */}
          <Path
            d="M0 112 C 90 62, 188 148, 360 74 L 360 180 L 0 180 Z"
            fill={`url(#${waveId})`}
          />
          <Path
            d="M0 44 C 110 92, 232 18, 360 66 L 360 0 L 0 0 Z"
            fill="#ffffff"
            fillOpacity={isDark ? 0.05 : 0.12}
          />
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
  imageScrim: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    backgroundColor: 'rgba(15, 23, 42, 0.28)',
  },
});
