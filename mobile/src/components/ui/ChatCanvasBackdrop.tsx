/**
 * WuzzChat Design System — ChatCanvasBackdrop
 * Latar kanvas chat biru-es lembut dengan pola doodle halus bergaya Telegram/WuzzChat.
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
  const motifOpacity = isDark ? 0.07 : 0.075;
  const motifStroke = isDark ? '#7cc7ff' : '#1e3a8a';
  const motifAccent = isDark ? '#94a3b8' : '#334155';

  return (
    <View
      pointerEvents="none"
      style={[StyleSheet.absoluteFill, styles.container, { backgroundColor: colors.chatCanvasBg }]}
    >
      <Svg width="100%" height="100%">
        <Defs>
          <RadialGradient id={glowId} cx="50%" cy="6%" rx="78%" ry="44%" fx="50%" fy="6%">
            <Stop offset="0%" stopColor={colors.accentPrimary} stopOpacity={glowOpacity} />
            <Stop offset="65%" stopColor={colors.accentPrimary} stopOpacity={glowOpacity * 0.25} />
            <Stop offset="100%" stopColor={colors.chatCanvasBg} stopOpacity={0} />
          </RadialGradient>
          <Pattern id={patternId} width={84} height={84} patternUnits="userSpaceOnUse">
            {/* Gelembung chat mini */}
            <Path
              d="M12 16h16a4 4 0 0 1 4 4v8a4 4 0 0 1-4 4h-7.5l-4.5 3.5V32H12a4 4 0 0 1-4-4v-8a4 4 0 0 1 4-4Z"
              stroke={motifStroke}
              strokeWidth={1.35}
              strokeOpacity={motifOpacity}
              fill="none"
            />
            <Circle cx={16} cy={24} r={1.1} fill={motifStroke} fillOpacity={motifOpacity} />
            <Circle cx={20} cy={24} r={1.1} fill={motifStroke} fillOpacity={motifOpacity} />
            <Circle cx={24} cy={24} r={1.1} fill={motifStroke} fillOpacity={motifOpacity} />
            {/* Bintang kecil */}
            <Path
              d="M62 15l1.6 3.5 3.8.5-2.8 2.6.7 3.8-3.3-1.8-3.3 1.8.7-3.8-2.8-2.6 3.8-.5Z"
              stroke={motifAccent}
              strokeWidth={1.15}
              strokeLinejoin="round"
              strokeOpacity={motifOpacity}
              fill="none"
            />
            {/* Not musik / suara */}
            <Path
              d="M52 58v-9l8-2v8"
              stroke={motifStroke}
              strokeWidth={1.25}
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeOpacity={motifOpacity}
              fill="none"
            />
            <Circle cx={50} cy={59} r={2.2} stroke={motifStroke} strokeWidth={1.2} strokeOpacity={motifOpacity} fill="none" />
            <Circle cx={58} cy={56} r={2.2} stroke={motifStroke} strokeWidth={1.2} strokeOpacity={motifOpacity} fill="none" />
            {/* Senyum / sparkle */}
            <Circle cx={22} cy={62} r={6.5} stroke={motifAccent} strokeWidth={1.2} strokeOpacity={motifOpacity} fill="none" />
            <Path
              d="M19.5 63.5c.8 1.2 1.6 1.7 2.5 1.7s1.7-.5 2.5-1.7"
              stroke={motifAccent}
              strokeWidth={1.2}
              strokeLinecap="round"
              strokeOpacity={motifOpacity}
              fill="none"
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
