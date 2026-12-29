import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Animated,
  Dimensions,
  Modal,
  Pressable,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useI18n } from '../../i18n';
import { useReduceMotion } from '../../hooks/useReduceMotion';
import { useTheme } from '../../theme';
import { getVisibleFanMenuActions } from '../../utils/voiceSession';
import { Icon } from '../Icon';
import type { IconName } from '../icons/registry';

export interface GroupHeaderFanMenuProps {
  canStartLive: boolean;
  liveEnabled: boolean;
  canStartVoice: boolean;
  voiceEnabled: boolean;
  hasActiveSession: boolean;
  onSelectLive: () => void;
  onSelectMeeting: () => void;
  onSelectPodcast: () => void;
}

interface FanItemDef {
  key: 'live' | 'meeting' | 'podcast';
  label: string;
  icon: IconName;
  color: string;
  onPress: () => void;
}

export const GroupHeaderFanMenu: React.FC<GroupHeaderFanMenuProps> = ({
  canStartLive,
  liveEnabled,
  canStartVoice,
  voiceEnabled,
  hasActiveSession,
  onSelectLive,
  onSelectMeeting,
  onSelectPodcast,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const reduceMotion = useReduceMotion();
  const [open, setOpen] = useState(false);
  const [anchor, setAnchor] = useState({ top: insets.top + 12, right: 56 });
  const triggerRef = useRef<View>(null);
  const anim = useRef(new Animated.Value(0)).current;

  const visibleKeys = getVisibleFanMenuActions({
    canStartLive,
    liveEnabled,
    canStartVoice,
    voiceEnabled,
    hasActiveSession,
  });

  useEffect(() => {
    if (!open) {
      anim.stopAnimation(() => {
        anim.setValue(0);
      });
      return;
    }
    if (reduceMotion) {
      anim.setValue(1);
      return;
    }
    anim.setValue(0);
    const spring = Animated.spring(anim, {
      toValue: 1,
      friction: 7,
      tension: 85,
      useNativeDriver: true,
    });
    spring.start();
    return () => {
      spring.stop();
    };
  }, [open, reduceMotion, anim]);

  const itemCount = visibleKeys.length;
  const itemTransforms = useMemo(() => {
    const startDeg = 154;
    const endDeg = 88;
    const radiusPx = itemCount === 3 ? 122 : 100;
    return Array.from({ length: itemCount }, (_, idx) => {
      const deg = itemCount <= 1 ? 120 : startDeg - ((startDeg - endDeg) * idx) / (itemCount - 1);
      const rad = (deg * Math.PI) / 180;
      const dx = Math.cos(rad) * radiusPx;
      const dy = Math.sin(rad) * radiusPx;
      return {
        translateX: anim.interpolate({ inputRange: [0, 1], outputRange: [0, dx] }),
        translateY: anim.interpolate({ inputRange: [0, 1], outputRange: [0, dy] }),
      };
    });
  }, [anim, itemCount]);

  if (visibleKeys.length === 0) return null;

  const allItems: Record<'live' | 'meeting' | 'podcast', FanItemDef> = {
    live: {
      key: 'live',
      label: t('voice.fan.live'),
      icon: 'video',
      color: '#EF4444',
      onPress: onSelectLive,
    },
    meeting: {
      key: 'meeting',
      label: t('voice.fan.meeting'),
      icon: 'headphones',
      color: '#30AFFF',
      onPress: onSelectMeeting,
    },
    podcast: {
      key: 'podcast',
      label: t('voice.fan.podcast'),
      icon: 'mic',
      color: '#7C3AED',
      onPress: onSelectPodcast,
    },
  };

  const items = visibleKeys.map((k) => allItems[k]);

  const handleOpen = () => {
    if (triggerRef.current && typeof triggerRef.current.measureInWindow === 'function') {
      triggerRef.current.measureInWindow((x, y, width, height) => {
        const winW = Dimensions.get('window').width;
        setAnchor({
          top: Math.max(insets.top + 8, y + height / 2 - 20),
          right: Math.max(12, winW - (x + width)),
        });
        setOpen(true);
      });
    } else {
      setOpen(true);
    }
  };

  return (
    <>
      <View ref={triggerRef} collapsable={false}>
        <TouchableOpacity
          onPress={handleOpen}
          style={[
            styles.triggerBtn,
            {
              backgroundColor: colors.tintAccent10,
              borderWidth: 1,
              borderColor: colors.glassBorder,
            },
          ]}
          activeOpacity={0.8}
          accessibilityRole="button"
          accessibilityLabel={t('voice.fan.openA11y')}
        >
          <Icon name="broadcast" size={18} color={colors.accentPrimary} />
        </TouchableOpacity>
      </View>

      {open ? (
        <Modal visible transparent statusBarTranslucent animationType="none" onRequestClose={() => setOpen(false)}>
          <View style={styles.overlay}>
            <Pressable style={[StyleSheet.absoluteFill, styles.scrim]} onPress={() => setOpen(false)} />
            <View style={[styles.anchorWrap, { top: anchor.top, right: anchor.right }]}>
              {items.map((item, idx) => {
                const transform = itemTransforms[idx];
                return (
                  <Animated.View
                    key={item.key}
                    style={[
                      styles.fanItemWrap,
                      {
                        opacity: anim,
                        transform: [
                          { translateX: transform.translateX },
                          { translateY: transform.translateY },
                          { scale: anim },
                        ],
                      },
                    ]}
                  >
                    <TouchableOpacity
                      style={[styles.fanCircle, { backgroundColor: item.color }]}
                      activeOpacity={0.85}
                      onPress={() => {
                        setOpen(false);
                        item.onPress();
                      }}
                    >
                      <Icon name={item.icon} size={20} color="#FFFFFF" />
                    </TouchableOpacity>
                    <View
                      style={[
                        styles.fanLabelPill,
                        {
                          backgroundColor: colors.glassSurfaceStrong,
                          borderColor: colors.glassBorder,
                        },
                      ]}
                    >
                      <Text style={[styles.fanLabelText, { color: colors.textPrimary }]} numberOfLines={1}>
                        {item.label}
                      </Text>
                    </View>
                  </Animated.View>
                );
              })}

              <TouchableOpacity
                style={[styles.closeCircle, { backgroundColor: colors.accentFill }]}
                activeOpacity={0.85}
                onPress={() => setOpen(false)}
              >
                <Icon name="close" size={20} color="#FFFFFF" />
              </TouchableOpacity>
            </View>
          </View>
        </Modal>
      ) : null}
    </>
  );
};

const styles = StyleSheet.create({
  triggerBtn: {
    width: 34,
    height: 34,
    borderRadius: 17,
    alignItems: 'center',
    justifyContent: 'center',
  },
  overlay: {
    flex: 1,
  },
  scrim: {
    backgroundColor: 'rgba(2, 6, 23, 0.45)',
  },
  anchorWrap: {
    position: 'absolute',
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeCircle: {
    width: 40,
    height: 40,
    borderRadius: 20,
    alignItems: 'center',
    justifyContent: 'center',
    elevation: 6,
  },
  fanItemWrap: {
    position: 'absolute',
    width: 88,
    alignItems: 'center',
  },
  fanCircle: {
    width: 48,
    height: 48,
    borderRadius: 24,
    alignItems: 'center',
    justifyContent: 'center',
    elevation: 6,
  },
  fanLabelPill: {
    marginTop: 5,
    paddingHorizontal: 10,
    paddingVertical: 3,
    borderRadius: 10,
    borderWidth: 1,
  },
  fanLabelText: {
    fontSize: 11,
    fontWeight: '700',
    textAlign: 'center',
  },
});
