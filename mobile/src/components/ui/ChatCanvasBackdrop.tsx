/**
 * WuzzChat Design System — ChatCanvasBackdrop
 * Latar kanvas chat berpola geometris ultra-halus + pendar atmosfer biru di atas.
 * Di-memoize dan dirender tunggal di belakang FlatList (pointerEvents="none") untuk 60fps.
 */

import React, { useId } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Circle, Defs, Path, Pattern, RadialGradient, Rect, Stop } from 'react-native-svg';
import { useTheme } from '../../theme';

export const ChatCanvasBackdrop: React.FC = React.memo(() => {
  const { colors, isDark } = useTheme();
  const baseId = useId();
  const glowId = `${baseId}-canvas-glow`;
  const patternId = `${baseId}-canvas-pattern`;

  const glowOpacity = isDark ? 0.14 : 0.10;
  const motifOpacity = isDark ? 0.055 : 0.045;

  return (
    <View pointerEvents="none" style={[StyleSheet.absoluteFill, styles.container]}>
      <Svg width="100%" height="100%">
        <Defs>
          <RadialGradient id={glowId} cx="50%" cy="6%" rx="78%" ry="46%" fx="50%" fy="6%">
            <Stop offset="0%" stopColor={colors.accentPrimary} stopOpacity={glowOpacity} />
            <Stop offset="65%" stopColor={colors.accentPrimary} stopOpacity={glowOpacity * 0.25} />
            <Stop offset="100%" stopColor={colors.bgBase} stopOpacity={0} />
          </RadialGradient>
          <Pattern id={patternId} width={68} height={68} patternUnits="userSpaceOnUse">
            <Path
              d="M14 16h16a4 4 0 0 1 4 4v9a4 4 0 0 1-4 4h-7.5l-4.5 3.5V33H14a4 4 0 0 1-4-4v-9a4 4 0 0 1 4-4Z"
              stroke={colors.accentPrimary}
              strokeWidth={1.3}
              strokeOpacity={motifOpacity}
              fill="none"
            />
            <Circle
              cx={50}
              cy={22}
              r={3.5}
              stroke={colors.textMuted}
              strokeWidth={1.2}
              strokeOpacity={motifOpacity}
              fill="none"
            />
            <Path
              d="M42 46l3 2.5L51 43"
              stroke={colors.accentPrimary}
              strokeWidth={1.3}
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeOpacity={motifOpacity}
              fill="none"
            />
            <Circle
              cx={18}
              cy={52}
              r={1.8}
              fill={colors.textMuted}
              fillOpacity={motifOpacity}
            />
          </Pattern>
        </Defs>
        <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${glowId})`} />
        <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${patternId})`} />
      </Svg>
    </View>
  );
});

const styles = StyleSheet.create({
  container: {
    overflow: 'hidden',
  },
});
