import React, { useEffect, useState } from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Image } from 'expo-image';
import { useVideoPlayer, VideoView } from 'expo-video';
import { WebView } from 'react-native-webview';
import { ColorTokens, radius, spacing, useThemedStyles } from '../../theme';
import { PostMedia } from '../PostMedia';
import {
  buildYouTubeEmbedUrl,
  buildYouTubeThumbnailUrl,
  isAllowedYouTubeWebViewUrl,
  OFFICIAL_WEBVIEW_ORIGIN,
  type OfficialMediaKind,
} from '../../utils/officialAnnouncement';
import { safeOpenUrl } from '../../utils/linkUtils';
import { useI18n } from '../../i18n';

interface Props {
  postId: string;
  mediaKind: OfficialMediaKind;
  mediaUrls?: string[];
  videoUrl?: string;
  videoThumbUrl?: string;
  youtubeId?: string;
  isActivePlayer: boolean;
  onActivatePlayer: (postId: string) => void;
  onPressImage: (url: string, index: number, allUrls: string[]) => void;
}

const InlineVideoPlayer: React.FC<{ uri: string }> = ({ uri }) => {
  const styles = useThemedStyles(makeStyles);
  const player = useVideoPlayer(uri, (p) => {
    p.loop = false;
    p.play();
  });

  useEffect(() => {
    return () => {
      try {
        player.pause();
      } catch {
        // player may already be released on unmount
      }
    };
  }, [player]);

  return (
    <View style={styles.playerBox}>
      <VideoView player={player} style={styles.fill} nativeControls contentFit="contain" />
    </View>
  );
};

export const OfficialMediaPlayer: React.FC<Props> = React.memo(
  ({
    postId,
    mediaKind,
    mediaUrls,
    videoUrl,
    videoThumbUrl,
    youtubeId,
    isActivePlayer,
    onActivatePlayer,
    onPressImage,
  }) => {
    const { t } = useI18n();
    const styles = useThemedStyles(makeStyles);
    const [webViewKey, setWebViewKey] = useState(0);
    const [webViewFailed, setWebViewFailed] = useState(false);

    useEffect(() => {
      setWebViewFailed(false);
    }, [postId, youtubeId, isActivePlayer]);

    if (mediaKind === 'images') {
      return <PostMedia official urls={mediaUrls} onPressImage={onPressImage} />;
    }

    if (mediaKind === 'video' && videoUrl) {
      if (!isActivePlayer) {
        return (
          <TouchableOpacity
            style={styles.facadeBox}
            activeOpacity={0.9}
            onPress={() => onActivatePlayer(postId)}
            accessibilityRole="button"
            accessibilityLabel={t('feed.official.tapToPlay')}
          >
            {videoThumbUrl ? (
              <Image source={{ uri: videoThumbUrl }} style={styles.fill} contentFit="cover" />
            ) : (
              <View style={styles.darkBackdrop} />
            )}
            <View style={styles.facadeOverlay}>
              <View style={styles.playCircle}>
                <Text style={styles.playTriangle}>▶</Text>
              </View>
              <Text style={styles.facadeCaption}>{t('feed.official.tapToPlay')}</Text>
            </View>
            <View style={styles.platformBadge}>
              <Text style={styles.platformBadgeText}>Video MP4</Text>
            </View>
          </TouchableOpacity>
        );
      }
      return <InlineVideoPlayer uri={videoUrl} />;
    }

    if (mediaKind === 'youtube' && youtubeId) {
      const thumbUrl = buildYouTubeThumbnailUrl(youtubeId);
      const embedUrl = buildYouTubeEmbedUrl(youtubeId);
      if (!thumbUrl || !embedUrl) return null;

      if (!isActivePlayer) {
        return (
          <TouchableOpacity
            style={styles.facadeBox}
            activeOpacity={0.9}
            onPress={() => onActivatePlayer(postId)}
            accessibilityRole="button"
            accessibilityLabel={t('feed.official.tapToPlay')}
          >
            <Image source={{ uri: thumbUrl }} style={styles.fill} contentFit="cover" />
            <View style={styles.facadeOverlay}>
              <View style={[styles.playCircle, styles.youtubePlayCircle]}>
                <Text style={styles.playTriangle}>▶</Text>
              </View>
              <Text style={styles.facadeCaption}>{t('feed.official.tapToPlay')}</Text>
            </View>
            <View style={styles.platformBadge}>
              <Text style={styles.platformBadgeText}>▶ YouTube</Text>
            </View>
          </TouchableOpacity>
        );
      }

      const renderWebViewError = () => (
        <View style={styles.webViewErrorBox}>
          <Text style={styles.webViewErrorText}>{t('common.error.mediaPlayback')}</Text>
          <TouchableOpacity
            style={styles.webViewRetryBtn}
            activeOpacity={0.8}
            onPress={() => {
              setWebViewFailed(false);
              setWebViewKey((k) => k + 1);
            }}
          >
            <Text style={styles.webViewRetryText}>{t('common.retry')}</Text>
          </TouchableOpacity>
        </View>
      );

      return (
        <View style={styles.youtubeActiveWrap}>
          <View style={styles.playerBox}>
            {webViewFailed ? (
              renderWebViewError()
            ) : (
              /* Hardened YouTube-only sandbox: tanpa bridge onMessage, incognito, originWhitelist & Referer resmi */
              <WebView
                key={webViewKey}
                source={{
                  uri: embedUrl,
                  headers: { Referer: `${OFFICIAL_WEBVIEW_ORIGIN}/` },
                }}
                originWhitelist={['https://www.youtube-nocookie.com', 'https://youtube-nocookie.com']}
                style={styles.fill}
                incognito
                sharedCookiesEnabled={false}
                thirdPartyCookiesEnabled={false}
                allowsInlineMediaPlayback
                allowsFullscreenVideo
                allowsBackForwardNavigationGestures={false}
                mediaPlaybackRequiresUserAction={false}
                javaScriptEnabled
                domStorageEnabled={false}
                geolocationEnabled={false}
                allowFileAccess={false}
                allowFileAccessFromFileURLs={false}
                allowUniversalAccessFromFileURLs={false}
                javaScriptCanOpenWindowsAutomatically={false}
                mixedContentMode="never"
                setSupportMultipleWindows={false}
                onError={() => setWebViewFailed(true)}
                onHttpError={() => setWebViewFailed(true)}
                onRenderProcessGone={() => setWebViewFailed(true)}
                renderError={renderWebViewError}
                onShouldStartLoadWithRequest={(req) => isAllowedYouTubeWebViewUrl(req.url, youtubeId)}
              />
            )}
          </View>
          <TouchableOpacity
            style={styles.youtubeFallbackLink}
            activeOpacity={0.75}
            onPress={() => {
              void safeOpenUrl(`https://youtu.be/${youtubeId}`);
            }}
          >
            <Text style={styles.youtubeFallbackText}>▶ YouTube ↗</Text>
          </TouchableOpacity>
        </View>
      );
    }

    return null;
  },
);

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    facadeBox: {
      width: '100%',
      aspectRatio: 16 / 9,
      borderRadius: radius.lg,
      overflow: 'hidden',
      backgroundColor: '#09111e',
      borderWidth: 1,
      borderColor: colors.borderSubtle,
      marginTop: spacing.xs,
    },
    playerBox: {
      width: '100%',
      aspectRatio: 16 / 9,
      borderRadius: radius.lg,
      overflow: 'hidden',
      backgroundColor: '#000000',
      borderWidth: 1,
      borderColor: colors.borderSubtle,
      marginTop: spacing.xs,
    },
    youtubeActiveWrap: {
      width: '100%',
    },
    youtubeFallbackLink: {
      alignSelf: 'flex-end',
      marginTop: 4,
      paddingHorizontal: 6,
      paddingVertical: 2,
    },
    youtubeFallbackText: {
      fontSize: 11.5,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    fill: {
      width: '100%',
      height: '100%',
    },
    darkBackdrop: {
      ...StyleSheet.absoluteFill,
      backgroundColor: '#0f1b2e',
    },
    facadeOverlay: {
      ...StyleSheet.absoluteFill,
      backgroundColor: 'rgba(6, 12, 24, 0.42)',
      alignItems: 'center',
      justifyContent: 'center',
      gap: spacing.sm,
    },
    playCircle: {
      width: 56,
      height: 56,
      borderRadius: 28,
      backgroundColor: 'rgba(14, 165, 233, 0.92)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    youtubePlayCircle: {
      backgroundColor: '#dc2626',
    },
    playTriangle: {
      color: '#ffffff',
      fontSize: 20,
      marginLeft: 3,
    },
    facadeCaption: {
      color: '#ffffff',
      fontSize: 12.5,
      fontWeight: '600',
      backgroundColor: 'rgba(0, 0, 0, 0.55)',
      paddingHorizontal: spacing.sm,
      paddingVertical: 3,
      borderRadius: radius.full,
      overflow: 'hidden',
    },
    platformBadge: {
      position: 'absolute',
      right: spacing.sm,
      bottom: spacing.sm,
      backgroundColor: 'rgba(10, 15, 28, 0.85)',
      borderRadius: radius.sm,
      paddingHorizontal: spacing.xs + 2,
      paddingVertical: 3,
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.16)',
    },
    platformBadgeText: {
      color: '#ffffff',
      fontSize: 11,
      fontWeight: '700',
    },
    webViewErrorBox: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.lg,
      gap: spacing.sm,
      backgroundColor: '#09111e',
    },
    webViewErrorText: {
      color: '#e2e8f0',
      fontSize: 13,
      textAlign: 'center',
      lineHeight: 18,
    },
    webViewRetryBtn: {
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.xs + 2,
      borderRadius: radius.full,
      backgroundColor: colors.accentPrimary,
    },
    webViewRetryText: {
      color: colors.textOnAccent,
      fontSize: 12.5,
      fontWeight: '600',
    },
  });
