import { useFollowContactEnabled } from '../services/appConfigStore';
/**
 * WuzzChat Mobile UI - AppNavigator (Root Native Stack)
 * Native Stack Navigator using @react-navigation/native-stack.
 * Provides 60fps native animations (slide_from_right) & gesture swipe-to-back.
 *
 * Architecture (M-Mobile-8.19):
 *  Root Stack entry = MainTabs (Bottom Tab Navigator).
 *  Full-screen screens (Chat, NewChat, NewGroup, GroupInfo) sit in Root Stack,
 *  so they slide OVER the tab bar naturally — no tabBarStyle toggling needed.
 */

import React, { useMemo } from 'react';
import { createNativeStackNavigator, NativeStackNavigationOptions } from '@react-navigation/native-stack';
import { RootStackParamList } from './types';
import { ConversationItem } from '../api/types';
import {
  ChatScreen,
  GroupInfoScreen,
  GroupSettingsScreen,
  NewChatScreen,
  NewGroupScreen,
  UserProfileScreen,
  SettingsScreen,
  FriendsListScreen,
  PostReaderScreen,
  GameScreen,
  InviteScreen,
  StarsScreen,
  VerificationScreen,
  LiveRoomScreen,
  LiveManagementScreen,
} from '../screens';
import { MainTabNavigator } from './MainTabNavigator';

import { FollowListScreen } from '../screens/FollowListScreen';
import { useTheme } from '../theme';
import { setPendingForumGroup } from '../services/forumCreateIntent';

const Stack = createNativeStackNavigator<RootStackParamList>();

export const AppNavigator: React.FC = () => {
  const followEnabled = useFollowContactEnabled();
  const { colors } = useTheme();
  const defaultScreenOptions = useMemo<NativeStackNavigationOptions>(
    () => ({
      headerShown: false,
      animation: 'slide_from_right',
      gestureEnabled: true,
      contentStyle: {
        backgroundColor: colors.bgBase,
      },
    }),
    [colors],
  );

  return (
    <Stack.Navigator
      initialRouteName="MainTabs"
      screenOptions={defaultScreenOptions}
    >
      {/* 1. Main Tabs */}
      <Stack.Screen
        name="MainTabs"
        component={MainTabNavigator}
        options={{ animation: 'none' }}
      />

      <Stack.Screen name="AccountSettings" component={SettingsScreen} />

      {/* 2. Active Chat Room — slides over tab bar (tab bar hidden naturally) */}
      <Stack.Screen
        name="Chat"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <ChatScreen
            sourceMessageId={route.params.sourceMessageId}
            conversation={route.params.conversation}
            parentGroupConversation={route.params.parentGroupConversation}
            backToOrigin={route.params.fromForumBubble === true}
            onBack={() => navigation.goBack()}
            onOpenUserProfile={(peerUserId, peerUsername) => {
              navigation.navigate('UserProfile', { userId: peerUserId || undefined, username: peerUsername });
            }}
            onOpenPost={(postId) => {
              navigation.navigate('PostReader', { postId });
            }}
            onOpenGroupInfo={(grp) => {
              const targetGroupId = grp.id || (grp as any).room_id || '';
              if (targetGroupId) {
                navigation.navigate('GroupInfo', {
                  groupId: targetGroupId,
                  conversation: route.params.conversation,
                });
              }
            }}
            onNavigateToParent={(parentGroupId) => {
              if (
                route.params.parentGroupConversation &&
                route.params.parentGroupConversation.id === parentGroupId
              ) {
                navigation.navigate('Chat', {
                  conversation: route.params.parentGroupConversation,
                });
              } else {
                const parentConv: ConversationItem = {
                  id: parentGroupId,
                  room_id: parentGroupId,
                  type: 'group',
                  is_group: true,
                } as ConversationItem;
                navigation.navigate('Chat', { conversation: parentConv });
              }
            }}
            onEnterSubGroup={(subConv) => {
              navigation.push('Chat', {
                conversation: subConv as ConversationItem,
                parentGroupConversation: route.params.conversation,
              });
            }}
            onOpenLiveRoom={() => navigation.navigate('LiveRoom')}
            onOpenLiveManagement={() => navigation.navigate('LiveManagement')}
            onOpenStarsWallet={() => navigation.navigate('Stars')}
          />
        )}
      </Stack.Screen>

      {/* 3. New Chat / Contact Discovery */}
      <Stack.Screen
        name="NewChat"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ navigation }) => (
          <NewChatScreen
            onBack={() => navigation.goBack()}
            onSelectChat={(chat) =>
              navigation.replace('Chat', {
                conversation: chat as ConversationItem,
              })
            }
            onNavigateToNewGroup={() => navigation.replace('NewGroup')}
            onNavigateToFriends={() => navigation.navigate('FriendsList')}
            onOpenUserProfile={(userId) => navigation.navigate('UserProfile', { userId })}
          />
        )}
      </Stack.Screen>

      {/* 4. New Group Creation Wizard */}
      <Stack.Screen
        name="NewGroup"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <NewGroupScreen
            onBack={() => navigation.goBack()}
            onSelectChat={(chat) => {
              // Dari Bubble Forum: kembali ke beranda, form forum untuk grup ini terbuka otomatis
              if (route.params?.thenCreateForum) {
                setPendingForumGroup(chat);
                navigation.goBack();
                return;
              }
              navigation.replace('Chat', {
                conversation: chat as ConversationItem,
              });
            }}
          />
        )}
      </Stack.Screen>

      {/* 5. Group Info & Management */}
      <Stack.Screen
        name="GroupInfo"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <GroupInfoScreen
            groupId={route.params.groupId}
            openMemoryDraftId={route.params.openMemoryDraftId}
            memoryForumId={route.params.memoryForumId}
            onMemoryIntentConsumed={() => navigation.setParams({ openMemoryDraftId: undefined, memoryForumId: undefined })}
            onBack={() => navigation.goBack()}
            onLeaveSuccess={() => navigation.navigate('MainTabs')}
            onOpenUserProfile={(memberUserId) => {
              navigation.navigate('UserProfile', { userId: memberUserId });
            }}
            onOpenGroupSettings={(gid) => {
              navigation.navigate('GroupSettings', { groupId: gid });
            }}
            // Sama dengan alur dari header chat: topik membuka Chat baru dan Back kembali ke grup induk
            onEnterSubGroup={(subConv) => {
              navigation.replace('Chat', {
                conversation: subConv as ConversationItem,
                parentGroupConversation: route.params.conversation,
              });
            }}
          />
        )}
      </Stack.Screen>

      {/* 5b. Pengaturan & Izin Grup */}
      <Stack.Screen
        name="GroupSettings"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <GroupSettingsScreen
            groupId={route.params.groupId}
            onBack={() => navigation.goBack()}
            onOpenUserProfile={(memberUserId) => {
              navigation.navigate('UserProfile', { userId: memberUserId });
            }}
            onOpenLiveManagement={() => navigation.navigate('LiveManagement')}
          />
        )}
      </Stack.Screen>

      {/* 6. User Profile Screen (Public / Identity) */}
      <Stack.Screen
        name="UserProfile"
        getId={({ params }) => params.userId ?? params.username}
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <UserProfileScreen
            key={route.params.userId ?? route.params.username ?? route.key}
            userId={route.params.userId}
            username={route.params.username}
            initialUser={route.params.initialUser}
            onOpenFollowList={(initialList) => navigation.navigate('FriendsList', { initialList })}
            onBack={() => navigation.goBack()}
            onOpenPost={(postId) => navigation.push('PostReader', { postId })}
            onStartChat={(conv) => {
              navigation.navigate('Chat', { conversation: conv });
            }}
            onOpenVerification={() => navigation.navigate('Verification')}
            onOpenStarsWallet={() => navigation.navigate('Stars')}
          />
        )}
      </Stack.Screen>

      {/* 7. Friends List Screen (Milestone M-Mobile-10) */}
      <Stack.Screen
        name="FriendsList"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          followEnabled ? <FollowListScreen
            initialList={route.params?.initialList || (route.params?.initialTab === 'requests' ? 'incoming' : 'followers')}
            onBack={() => navigation.goBack()}
            onOpenUserProfile={(userId) => navigation.navigate('UserProfile', { userId })}
          /> : <FriendsListScreen
            initialTab={route.params?.initialTab}
            onBack={() => navigation.goBack()}
            onOpenUserProfile={(peerUserId) => {
              navigation.navigate('UserProfile', { userId: peerUserId });
            }}
            onStartChat={(conv) => {
              navigation.navigate('Chat', { conversation: conv });
            }}
            onNavigateToNewChat={() => {
              navigation.navigate('NewChat');
            }}
          />
        )}
      </Stack.Screen>

      {/* 8. Post Reader (Mode Baca Feed) */}
      <Stack.Screen
        name="PostReader"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <PostReaderScreen
            postId={route.params.postId}
            onOpenProfile={userId => navigation.navigate('UserProfile', { userId })}
            onBack={() => navigation.goBack()}
          />
        )}
      </Stack.Screen>

      {/* 9. Game harian Wuzz Grid */}
      <Stack.Screen
        name="Game"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ navigation }) => <GameScreen onBack={() => navigation.goBack()} />}
      </Stack.Screen>

      {/* 10. Undangan grup privat (tautan /join/<token>) */}
      <Stack.Screen
        name="Invite"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ route, navigation }) => (
          <InviteScreen
            token={route.params.token}
            onBack={() => (navigation.canGoBack() ? navigation.goBack() : navigation.navigate('MainTabs'))}
            onOpenGroup={(g) => {
              const conversation: ConversationItem = {
                id: g.id,
                room_id: g.id,
                title: g.title,
                avatar_url: g.avatarUrl,
                is_group: true,
                type: 'group',
              } as ConversationItem;
              navigation.replace('Chat', { conversation });
            }}
            onOpenStars={() => navigation.navigate('Stars')}
          />
        )}
      </Stack.Screen>

      {/* 11. Saldo & Riwayat Star (V2 Tahap 2a) */}
      <Stack.Screen
        name="Stars"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ navigation }) => <StarsScreen onBack={() => navigation.goBack()} />}
      </Stack.Screen>

      {/* 11b. Verifikasi Akun (Centang Biru) */}
      <Stack.Screen
        name="Verification"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ navigation }) => (
          <VerificationScreen
            onBack={() => navigation.goBack()}
            onOpenStars={() => navigation.navigate('Stars')}
          />
        )}
      </Stack.Screen>

      {/* 12. Ruang Exclusive Group Live Streaming */}
      <Stack.Screen
        name="LiveRoom"
        options={{
          animation: 'slide_from_bottom',
          gestureEnabled: false,
        }}
      >
        {({ navigation }) => (
          <LiveRoomScreen
            onClose={() => navigation.goBack()}
            onOpenStarsWallet={() => navigation.navigate('Stars')}
          />
        )}
      </Stack.Screen>

      {/* 13. Dashboard Manajemen Live Streaming (Telegram Modern) */}
      <Stack.Screen
        name="LiveManagement"
        options={{
          animation: 'slide_from_right',
          gestureEnabled: true,
        }}
      >
        {({ navigation }) => (
          <LiveManagementScreen
            onBack={() => navigation.goBack()}
            onOpenLiveRoom={() => navigation.navigate('LiveRoom')}
            onOpenStarsWallet={() => navigation.navigate('Stars')}
          />
        )}
      </Stack.Screen>

      {/* Future modular screens can simply be appended here */}
    </Stack.Navigator>
  );
};
