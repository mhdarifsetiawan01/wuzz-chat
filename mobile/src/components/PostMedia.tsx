/**
 * WuzzChat Mobile - PostMedia
 * Grid/gambar tunggal untuk lampiran postingan. Ketuk membuka MediaViewerModal (zoom).
 * Hanya URL http/https yang dirender (defense-in-depth selain validasi server).
 */

import React from 'react';
import { getBaseApiUrl } from '../api/config';
import { useAuth } from '../context/AuthContext';
import { feedImageSource, isFeedImagePath } from '../utils/feedImage';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Image } from 'expo-image';
import { useThemedStyles, ColorTokens } from '../theme';

export interface PostMediaProps {
  urls?: string[];
  official?: boolean;
  onPressImage: (url: string, index: number, allUrls: string[]) => void;
  /** Mode baca: gambar penuh selebar layar, bukan grid kecil */
  large?: boolean;
}

const isHttpUrl = (u: string) => /^https?:\/\//i.test(u);

export const PostMedia: React.FC<PostMediaProps> = React.memo(({ urls, onPressImage, large, official = false }) => {
  const styles = useThemedStyles(makeStyles);
  const { token } = useAuth();
  const safe = (Array.isArray(urls) ? urls : []).filter(official ? isHttpUrl : isFeedImagePath).slice(0, 4);
  const source = (url: string) => official ? { uri: url } : feedImageSource(url, getBaseApiUrl(), token);
  if (safe.length === 0) return null;

  if (large || safe.length === 1) {
    return (
      <View style={styles.stack}>
        {safe.map((url, idx) => (
          <TouchableOpacity
            key={url}
            activeOpacity={0.9}
            onPress={() => onPressImage(url, idx, safe)}
            style={large ? styles.largeWrapper : styles.singleWrapper}
            accessibilityRole="imagebutton"
            accessibilityLabel="Perbesar gambar"
          >
            <Image source={source(url)} cachePolicy={official ? undefined : "none"} recyclingKey={url} style={styles.fill} contentFit={large ? 'contain' : 'cover'} />
          </TouchableOpacity>
        ))}
      </View>
    );
  }

  return (
    <View style={styles.grid}>
      {safe.map((url, idx) => (
        <TouchableOpacity
          key={url}
          activeOpacity={0.9}
          onPress={() => onPressImage(url, idx, safe)}
          style={styles.gridWrapper}
          accessibilityRole="imagebutton"
          accessibilityLabel="Perbesar gambar"
        >
          <Image source={source(url)} cachePolicy={official ? undefined : "none"} recyclingKey={url} style={styles.fill} contentFit="cover" />
          {idx === 3 && (urls?.length ?? 0) > 4 && (
            <View style={styles.moreOverlay}>
              <Text style={styles.moreText}>+{(urls?.length ?? 0) - 4}</Text>
            </View>
          )}
        </TouchableOpacity>
      ))}
    </View>
  );
});

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  stack: { gap: 8, marginBottom: 12 },
  singleWrapper: {
    width: '100%',
    height: 200,
    borderRadius: 14,
    overflow: 'hidden',
    backgroundColor: colors.bgInput,
  },
  largeWrapper: {
    width: '100%',
    aspectRatio: 4 / 3,
    borderRadius: 14,
    overflow: 'hidden',
    backgroundColor: colors.bgInput,
  },
  fill: { width: '100%', height: '100%' },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginBottom: 12 },
  gridWrapper: {
    width: '48.5%',
    height: 120,
    borderRadius: 12,
    overflow: 'hidden',
    backgroundColor: colors.bgInput,
  },
  moreOverlay: {
    ...StyleSheet.absoluteFill,
    backgroundColor: 'rgba(15, 23, 42, 0.6)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  moreText: { color: '#ffffff', fontSize: 18, fontWeight: '800' },
});
