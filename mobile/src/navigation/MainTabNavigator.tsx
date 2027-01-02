/**
 * WuzzChat Mobile UI — MainTabNavigator
 * Aurora Floating Pill Bottom Tab Navigation
 *
 * Architecture:
 *  - 4 tabs: Chats | Feed | Calls | Profile
 *  - Floating pill bar with sliding capsule indicator, safe-area insets, unread badge
 *  - Chats tab integrates with ConversationContext for live unread badge count
 */

import React, { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import {
  View,
  Text,
  Pressable,
  Animated,
  StyleSheet,
  Platform,
} from 'react-native';
import {
  createBottomTabNavigator,
  BottomTabBarProps,
} from '@react-navigation/bottom-tabs';
import { useNavigation, CompositeNavigationProp } from '@react-navigation/native';
import { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { BottomTabNavigationProp } from '@react-navigation/bottom-tabs';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';
import { TabParamList, RootStackParamList } from './types';
import { RecentChatsScreen } from '../screens/RecentChatsScreen';
import { CallsHistoryScreen } from '../screens/CallsHistoryScreen';
import { UserProfileScreen } from '../screens/UserProfileScreen';
import { Avatar } from '../components/Avatar';
import { useAuth } from '../context/AuthContext';
import { FeedScreen } from '../screens/FeedScreen';
import { spacing, radius, useTheme, useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { useI18n, type TranslationKey } from '../i18n';
import { Icon } from '../components/Icon';
import type { IconName } from '../components/icons/registry';
import { useConversations } from '../context/ConversationContext';
import { ConversationItem } from '../api/types';

const Tab = createBottomTabNavigator<TabParamList>();

// ─────────────────────────────────────────────────────────────────────────────
// Composite navigation type: Tab screen that can also push Root Stack screens
// ─────────────────────────────────────────────────────────────────────────────
type ChatsTabNavigationProp = CompositeNavigationProp<
  BottomTabNavigationProp<TabParamList, 'Chats'>,
  NativeStackNavigationProp<RootStackParamList>
>;

// ─────────────────────────────────────────────────────────────────────────────
// Tab Item Configuration
// ─────────────────────────────────────────────────────────────────────────────
interface TabConfig {
  key: keyof TabParamList;
  labelKey: TranslationKey;
  icon: IconName;
}

const TAB_CONFIGS: TabConfig[] = [
  { key: 'Chats',    labelKey: 'tabs.chats',    icon: 'chat' },
  { key: 'Feed',     labelKey: 'tabs.feed',     icon: 'feed' },
  { key: 'Calls',    labelKey: 'tabs.calls',    icon: 'call' },
  { key: 'Profile',  labelKey: 'tabs.profile',  icon: 'user' },
];

// ─────────────────────────────────────────────────────────────────────────────
// Tab Item — animated icon pop, tanpa kotak/ripple saat ditekan
// ─────────────────────────────────────────────────────────────────────────────
interface TabItemProps {
  cfg: TabConfig;
  label: string;
  isFocused: boolean;
  badge: number;
  accessibilityLabel: string;
  onPress: () => void;
}

const TabItem: React.FC<TabItemProps> = ({
  cfg,
  label,
  isFocused,
  badge,
  accessibilityLabel,
  onPress,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const { user } = useAuth();
  const focus = useRef(new Animated.Value(isFocused ? 1 : 0)).current;
  const press = useRef(new Animated.Value(1)).current;

  useEffect(() => {
    Animated.spring(focus, {
      toValue: isFocused ? 1 : 0,
      useNativeDriver: true,
      friction: 7,
      tension: 120,
    }).start();
  }, [isFocused, focus]);

  const animatePress = (to: number) =>
    Animated.spring(press, {
      toValue: to,
      useNativeDriver: true,
      friction: 6,
      tension: 200,
    }).start();

  const iconScale = useRef(
    Animated.multiply(
      press,
      focus.interpolate({ inputRange: [0, 1], outputRange: [1, 1.18] })
    )
  ).current;
  const iconLift = useRef(
    focus.interpolate({ inputRange: [0, 1], outputRange: [0, -2] })
  ).current;
  const iconOpacity = useRef(
    focus.interpolate({ inputRange: [0, 1], outputRange: [0.5, 1] })
  ).current;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={isFocused ? { selected: true } : {}}
      accessibilityLabel={accessibilityLabel}
      onPress={onPress}
      onPressIn={() => animatePress(0.88)}
      onPressOut={() => animatePress(1)}
      android_ripple={null}
      style={styles.tabItem}
    >
      <View style={styles.iconWrapper}>
        <Animated.View
          style={{ opacity: iconOpacity, transform: [{ translateY: iconLift }, { scale: iconScale }] }}
        >
          {cfg.key === 'Profile' && user ? (
            <Avatar name={user.display_name || user.username} avatarUrl={user.avatar_url} size={26} shape="circle" />
          ) : <Icon
            name={cfg.icon}
            size={ICON_SIZE}
            active={isFocused}
            color={isFocused ? colors.accentHover : colors.textMuted}
          />}
        </Animated.View>
        {badge > 0 && (
          <View style={styles.badge}>
            <Text style={styles.badgeText}>{badge > 99 ? '99+' : String(badge)}</Text>
          </View>
        )}
      </View>
      <Text
        style={[styles.tabLabel, isFocused ? styles.tabLabelActive : styles.tabLabelInactive]}
        numberOfLines={1}
      >
        {label}
      </Text>
    </Pressable>
  );
};

// ─────────────────────────────────────────────────────────────────────────────
// Custom Aurora Floating Pill Tab Bar
//  - Kapsul melayang dengan sudut membulat penuh
//  - Indikator kapsul meluncur halus (spring) mengikuti tab aktif
// ─────────────────────────────────────────────────────────────────────────────
function AuroraTabBar({ state, descriptors, navigation }: BottomTabBarProps) {
  const { colors, scheme, isDark } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const scrimId = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const scrimGradId = `wuzz-tab-scrim-${scheme}-${scrimId}`;
  const { conversations } = useConversations();
  const [barWidth, setBarWidth] = useState(0);
  const slide = useRef(new Animated.Value(state.index)).current;

  const totalUnread = conversations.reduce((sum, c) => sum + (c.unread_count ?? 0), 0);

  const innerWidth = Math.max(barWidth - BAR_PADDING * 2, 0);
  const itemWidth = state.routes.length > 0 ? innerWidth / state.routes.length : 0;

  useEffect(() => {
    Animated.spring(slide, {
      toValue: state.index,
      useNativeDriver: true,
      friction: 9,
      tension: 90,
    }).start();
  }, [state.index, slide]);

  const routeCount = state.routes.length;
  const translateX = useMemo(() => {
    const count = Math.max(routeCount, 2);
    return slide.interpolate({
      inputRange: Array.from({ length: count }, (_, i) => i),
      outputRange: Array.from({ length: count }, (_, i) => i * itemWidth),
    });
  }, [slide, routeCount, itemWidth]);

  return (
    <View
      pointerEvents="box-none"
      style={[
        styles.tabBarOuter,
        // Terangkat +12dp di atas safe-area/nav bar dengan latar scrim halus agar daftar chat
        // menghilang rapi di belakang kapsul frosted dan bar navigasi sistem.
        { paddingBottom: Math.max(insets.bottom, spacing.md) + 12 },
      ]}
    >
      <View pointerEvents="none" style={styles.scrimWrap}>
        <Svg pointerEvents="none" width="100%" height="100%" preserveAspectRatio="none">
          <Defs>
            <LinearGradient id={scrimGradId} x1="0%" y1="0%" x2="0%" y2="100%">
              <Stop offset="0%" stopColor={colors.bgBase} stopOpacity={0} />
              <Stop offset="42%" stopColor={colors.bgBase} stopOpacity={isDark ? 0.55 : 0.45} />
              <Stop offset="100%" stopColor={colors.bgBase} stopOpacity={0.96} />
            </LinearGradient>
          </Defs>
          <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${scrimGradId})`} />
        </Svg>
      </View>
      <View
        style={styles.tabBar}
        onLayout={(e) => setBarWidth(e.nativeEvent.layout.width)}
      >
        {itemWidth > 0 && (
          <Animated.View
            pointerEvents="none"
            style={[
              styles.indicator,
              { width: itemWidth, transform: [{ translateX }] },
            ]}
          />
        )}
        {state.routes.map((route, index) => {
          const tabCfg = TAB_CONFIGS.find((t) => t.key === route.name);
          if (!tabCfg) return null;

          const isFocused = state.index === index;
          const { options } = descriptors[route.key];

          const onPress = () => {
            const event = navigation.emit({
              type: 'tabPress',
              target: route.key,
              canPreventDefault: true,
            });
            if (!isFocused && !event.defaultPrevented) {
              navigation.navigate(route.name as keyof TabParamList);
            }
          };

          const tabLabel = t(tabCfg.labelKey);

          return (
            <TabItem
              key={route.key}
              cfg={tabCfg}
              label={tabLabel}
              isFocused={isFocused}
              badge={route.name === 'Chats' ? totalUnread : 0}
              accessibilityLabel={options.tabBarAccessibilityLabel ?? tabLabel}
              onPress={onPress}
            />
          );
        })}
      </View>
    </View>
  );
}

// ─────────────────────────────────────────────────────────────────────────────
// Chats Screen Wrapper — passes Root Stack navigation callbacks down
// ─────────────────────────────────────────────────────────────────────────────
function ChatsTabScreen() {
  const navigation = useNavigation<ChatsTabNavigationProp>();

  return (
    <RecentChatsScreen
      onSelectChat={(chat) =>
        navigation.navigate('Chat', { conversation: chat as ConversationItem })
      }
      onStartNewChat={() => navigation.navigate('NewChat')}
      onStartNewGroup={() => navigation.navigate('NewGroup')}
      onCreateGroupForForum={() => navigation.navigate('NewGroup', { thenCreateForum: true })}
      onEnterForum={(sub, parent) =>
        navigation.navigate('Chat', {
          conversation: sub as ConversationItem,
          parentGroupConversation: parent as ConversationItem,
          fromForumBubble: true,
        })
      }
    />
  );
}

function ProfileTabScreen() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { user } = useAuth();
  if (!user) return null;
  return <UserProfileScreen
    key={user.id}
    userId={user.id}
    initialUser={user}
    onOpenSettings={() => navigation.navigate('AccountSettings')}
    onOpenPost={postId => navigation.navigate('PostReader', { postId })}
    onOpenFollowList={initialList => navigation.navigate('FriendsList', { initialList })}
    onStartChat={conversation => navigation.navigate('Chat', { conversation })}
    onOpenVerification={() => navigation.navigate('Verification')}
    onOpenStarsWallet={() => navigation.navigate('Stars')}
  />;
}

// ─────────────────────────────────────────────────────────────────────────────
// Main Tab Navigator
// ─────────────────────────────────────────────────────────────────────────────
export const MainTabNavigator: React.FC = () => {
  const renderTabBar = useCallback(
    (props: BottomTabBarProps) => <AuroraTabBar {...props} />,
    []
  );

  return (
    <Tab.Navigator
      initialRouteName="Chats"
      tabBar={renderTabBar}
      screenOptions={{
        headerShown: false,
      }}
    >
      <Tab.Screen name="Chats"    component={ChatsTabScreen} />
      <Tab.Screen name="Feed"     component={FeedScreen} />
      <Tab.Screen name="Calls"    component={CallsHistoryScreen} />
      <Tab.Screen name="Profile" component={ProfileTabScreen} />
    </Tab.Navigator>
  );
};

// ─────────────────────────────────────────────────────────────────────────────
// Styles
// ─────────────────────────────────────────────────────────────────────────────
const BAR_PADDING = spacing.xs;
const ICON_SIZE = 24;

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
  tabBarOuter: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    backgroundColor: 'transparent',
    paddingTop: spacing.md,
    paddingHorizontal: spacing.lg,
  },
  scrimWrap: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
  },
  tabBar: {
    flexDirection: 'row',
    backgroundColor: isDark ? 'rgba(20, 30, 48, 0.96)' : 'rgba(255, 255, 255, 0.96)',
    borderRadius: radius.full,
    borderWidth: 1,
    borderColor: isDark ? 'rgba(148, 163, 184, 0.22)' : colors.cardBorderSoft,
    padding: BAR_PADDING,
    ...Platform.select({
      android: { elevation: 6 },
      ios: {
        shadowColor: colors.accentPrimary,
        shadowOffset: { width: 0, height: 6 },
        shadowOpacity: 0.16,
        shadowRadius: 14,
      },
    }),
  },
  indicator: {
    position: 'absolute',
    top: BAR_PADDING,
    bottom: BAR_PADDING,
    left: BAR_PADDING,
    borderRadius: radius.full,
    backgroundColor: colors.tintAccent20,
  },
  tabItem: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    minHeight: 52,
    paddingVertical: spacing.xs,
  },
  iconWrapper: {
    position: 'relative',
  },
  tabLabel: {
    fontSize: 10,
    fontWeight: '500',
    marginTop: 1,
    textAlign: 'center',
    // Lebar penuh item: Android kadang mengukur teks bobot 500 sedikit lebih sempit
    // dari yang dirender (label "Feed" jadi "Fe…" di layar 411dp).
    alignSelf: 'stretch',
  },
  tabLabelActive: {
    color: colors.accentHover,
    fontWeight: '700',
  },
  tabLabelInactive: {
    color: colors.textMuted,
  },
  badge: {
    position: 'absolute',
    top: -4,
    right: -12,
    minWidth: 18,
    height: 18,
    borderRadius: 9,
    backgroundColor: colors.unreadBadgeBg,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
    borderWidth: 1.5,
    borderColor: colors.bgElevated,
  },
  badgeText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.unreadBadgeText,
    lineHeight: 14,
  },
  });
};
