import React, { useEffect, useRef } from 'react';
import { Animated, Easing } from 'react-native';
import type { Message } from '../api/types';
import { Icon } from './Icon';
import { STATUS_ICON_ANIMATION } from '../utils/chatBubbleAnimation';

export function getStatusIconName(
  status?: Message['status']
): 'alert' | 'clock' | 'checkDouble' | 'check' {
  if (status === 'failed') return 'alert';
  if (status === 'sending') return 'clock';
  if (status === 'read' || status === 'delivered') return 'checkDouble';
  return 'check';
}

export function getStatusIconColor(status?: Message['status']): string {
  if (status === 'failed') return '#fecaca';
  if (status === 'read') return '#6ee7b7';
  return 'rgba(255, 255, 255, 0.68)';
}

export interface MessageStatusIconProps {
  status?: Message['status'];
  reduceMotion?: boolean;
}

const MessageStatusIconComponent: React.FC<MessageStatusIconProps> = ({
  status,
  reduceMotion = false,
}) => {
  const prevStatusRef = useRef<Message['status']>(status);
  const scaleAnim = useRef(new Animated.Value(1)).current;
  const opacityAnim = useRef(new Animated.Value(1)).current;

  useEffect(() => {
    if (prevStatusRef.current === status) return;
    prevStatusRef.current = status;

    if (reduceMotion) {
      scaleAnim.setValue(1);
      opacityAnim.setValue(1);
      return;
    }

    scaleAnim.setValue(STATUS_ICON_ANIMATION.initialScale);
    opacityAnim.setValue(STATUS_ICON_ANIMATION.initialOpacity);

    const anim = Animated.parallel([
      Animated.timing(scaleAnim, {
        toValue: 1,
        duration: STATUS_ICON_ANIMATION.durationMs,
        easing: Easing.out(Easing.cubic),
        useNativeDriver: true,
      }),
      Animated.timing(opacityAnim, {
        toValue: 1,
        duration: STATUS_ICON_ANIMATION.durationMs,
        easing: Easing.out(Easing.cubic),
        useNativeDriver: true,
      }),
    ]);
    anim.start();

    return () => anim.stop();
  }, [status, reduceMotion, scaleAnim, opacityAnim]);

  return (
    <Animated.View
      style={{
        opacity: opacityAnim,
        transform: [{ scale: scaleAnim }],
      }}
    >
      <Icon
        name={getStatusIconName(status)}
        size={14}
        color={getStatusIconColor(status)}
        active={status === 'read'}
      />
    </Animated.View>
  );
};

export const MessageStatusIcon = React.memo(MessageStatusIconComponent);
