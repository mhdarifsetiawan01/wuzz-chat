/**
 * WuzzChat Mobile UI - RecentChatsScreen
 * WhatsApp-Grade Recent Conversations Screen with Pull-to-Refresh & Live WebSocket updates.
 */

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  FlatList,
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useFocusEffect } from '@react-navigation/native';
import { Conversation } from '../api/types';
import { Avatar } from '../components/Avatar';
import { ChatListItem } from '../components/ChatListItem';
import { NotificationSettingsModal } from '../components/NotificationSettingsModal';
import { DeviceTransferModal } from '../components/DeviceTransferModal';
import { BottomSheetModal, ActionMenuItem } from '../components/BottomSheetModal';
import { useAuth, useConversations, useMessageActions, useVoiceRoom } from '../context';
import { useFavoriteChats } from '../hooks/useFavoriteChats';
import { ConnectionState, websocketClient } from '../services/websocket';
import { spacing, useTheme, useThemedStyles, ColorTokens, ResolvedScheme, makeTypography } from '../theme';
import { makeFabStyle, getFabBottom } from '../theme/fab';
import { IconText } from '../components/IconText';
import { Icon } from '../components/Icon';
import { ForumBubble } from '../components/forum/ForumBubble';
import { ProfileHeroBackdrop } from '../components/ui/ProfileHeroBackdrop';
import { buildHomeTrayItems, type HomeTrayItem } from '../utils/homeTray';
import { showAlert } from '../services/dialog';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import { useI18n } from '../i18n';

export interface RecentChatsScreenProps {
  onSelectChat?: (conversation: Conversation) => void;
  onStartNewChat?: () => void;
  onStartNewGroup?: () => void;
  /** Bubble Forum: buat grup baru lalu lanjut membuat forum di dalamnya. */
  onCreateGroupForForum?: () => void;
  /** Bubble Forum: masuk ke topik yang baru dibuat. */
  onEnterForum?: (subConversation: Conversation, parentGroup: Conversation) => void;
}

export const RecentChatsScreen: React.FC<RecentChatsScreenProps> = ({
  onSelectChat,
  onStartNewChat,
  onStartNewGroup,
  onCreateGroupForForum,
  onEnterForum,
}) => {
  const { colors, isDark } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { user, logout } = useAuth();
  const {
    conversations,
    isLoading,
    isRefreshing,
    isDecrypting,
    refreshConversations,
    updateConversationPin,
    updateConversationNotifyMute,
    clearConversation,
    markConversationAsRead,
  } = useConversations();
  const { activeByGroup: activeVoiceByGroup } = useVoiceRoom();
  const { clearRoomCache } = useMessageActions();
  const { favoriteIds, toggleFavorite, maxFavorites } = useFavoriteChats(user?.id);
  const [isNotificationModalOpen, setIsNotificationModalOpen] = useState<boolean>(false);
  const [isDeviceTransferModalOpen, setIsDeviceTransferModalOpen] = useState<boolean>(false);
  // Spinner baru tampil bila memuat tanpa data lebih dari 350 ms; baca cache SQLite (±100 ms) cukup layar kosong
  const isBlankLoading = isLoading && !isRefreshing && conversations.length === 0;
  const [showLoadingSpinner, setShowLoadingSpinner] = useState<boolean>(false);
  useEffect(() => {
    if (!isBlankLoading) {
      setShowLoadingSpinner(false);
      return;
    }
    const timer = setTimeout(() => setShowLoadingSpinner(true), 350);
    return () => clearTimeout(timer);
  }, [isBlankLoading]);
  const [chatMenuTarget, setChatMenuTarget] = useState<Conversation | null>(null);
  const [isActionMenuOpen, setIsActionMenuOpen] = useState<boolean>(false);
  const [wsState, setWsState] = useState<ConnectionState>(websocketClient.getState());

  // Search & filter tab state (DESIGN.md Section 3: Layar 1)
  const [searchQuery, setSearchQuery] = useState<string>('');
  const [debouncedQuery, setDebouncedQuery] = useState<string>('');
  const [activeFilter, setActiveFilter] = useState<'all' | 'unread' | 'groups'>('all');

  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedQuery(searchQuery.trim().toLowerCase());
    }, 250);
    return () => clearTimeout(timer);
  }, [searchQuery]);

  const handleChatLongPress = useCallback((chat: Conversation) => {
    if (!(chat.id || chat.room_id)) return;
    setChatMenuTarget(chat);
  }, []);

  const handleToggleFavoriteFromMenu = useCallback(() => {
    const roomId = chatMenuTarget?.id || chatMenuTarget?.room_id;
    setChatMenuTarget(null);
    if (roomId) toggleFavorite(roomId);
  }, [chatMenuTarget, toggleFavorite]);

  const handleTogglePinFromMenu = useCallback(async () => {
    const chat = chatMenuTarget;
    const roomId = chat?.id || chat?.room_id;
    setChatMenuTarget(null);
    if (!chat || !roomId) return;
    try {
      await updateConversationPin(roomId, !(chat.is_pinned || chat.pinned));
    } catch (err: any) {
      showAlert(t('chats.recent.pinFailedTitle'), err?.message || t('chats.recent.pinFailedBody'));
    }
  }, [chatMenuTarget, updateConversationPin, t]);

  const handleToggleNotifyMuteFromMenu = useCallback(async () => {
    const chat = chatMenuTarget;
    const roomId = chat?.id || chat?.room_id;
    setChatMenuTarget(null);
    if (!chat || !roomId) return;
    try {
      await updateConversationNotifyMute(roomId, !Boolean(chat.is_notify_muted));
    } catch (err: any) {
      showAlert(
        t('chats.recent.pinFailedTitle'),
        getUserErrorMessage(err, t('chats.recent.muteFailedBody'))
      );
    }
  }, [chatMenuTarget, updateConversationNotifyMute, t]);

  const handleDeleteChatFromMenu = useCallback(() => {
    const chat = chatMenuTarget;
    const roomId = chat?.id || chat?.room_id;
    setChatMenuTarget(null);
    if (!chat || !roomId) return;
    const name = chat.title || chat.peer_nickname || chat.name || t('chats.recent.thisChat');
    showAlert(
      t('chats.recent.deleteTitle'),
      t('chats.recent.deleteBody', { name }),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('common.delete'),
          style: 'destructive',
          onPress: async () => {
            try {
              await clearConversation(roomId);
              clearRoomCache(roomId);
              if (favoriteIds.includes(roomId)) toggleFavorite(roomId);
            } catch (err: any) {
              showAlert(t('chats.recent.pinFailedTitle'), err?.message || t('chats.recent.deleteFailed'));
            }
          },
        },
      ]
    );
  }, [chatMenuTarget, clearConversation, clearRoomCache, favoriteIds, toggleFavorite, t]);

  useEffect(() => {
    // Stale-While-Revalidate: revalidate silently if conversations already present in context
    if (conversations.length > 0) {
      refreshConversations(true);
    } else {
      refreshConversations(false);
    }

    // Subscribe to WebSocket connection state banner & refresh otomatis saat reconnect berhasil
    let prevWsState: ConnectionState | null = null;
    const unsubscribeWs = websocketClient.onStateChange((state) => {
      setWsState(state);
      if (prevWsState !== null && prevWsState !== 'connected' && state === 'connected') {
        refreshConversations(true);
      }
      prevWsState = state;
    });

    return () => {
      unsubscribeWs();
    };
  }, []);

  // Revalidate conversations silently whenever RecentChatsScreen regains focus (e.g. returning from ChatScreen)
  useFocusEffect(
    useCallback(() => {
      refreshConversations(true);
    }, [refreshConversations])
  );

  const handleChatPress = useCallback(
    (chat: Conversation) => {
      const roomId = chat.id || chat.room_id;
      if (roomId) {
        markConversationAsRead(roomId);
      }
      if (onSelectChat) {
        onSelectChat(chat);
      }
    },
    [markConversationAsRead, onSelectChat]
  );

  const renderChatItem = useCallback(
    ({ item }: { item: Conversation }) => {
      const gid = item.id || item.room_id || '';
      return (
        <ChatListItem
          conversation={item}
          onPress={handleChatPress}
          onLongPress={handleChatLongPress}
          decrypting={isDecrypting}
          activeVoice={gid ? activeVoiceByGroup[gid] ?? null : null}
        />
      );
    },
    [handleChatPress, handleChatLongPress, isDecrypting, activeVoiceByGroup]
  );

  const getStatusText = () => {
    switch (wsState) {
      case 'connected':
        return 'Terhubung';
      case 'reconnecting':
        return 'Menghubungkan ulang...';
      case 'connecting':
        return 'Menghubungkan...';
      case 'terminated':
        return 'Sesi tidak aktif';
      default:
        return 'Offline';
    }
  };

  // Tab counts for badges
  const unreadCount = useMemo(() => {
    return conversations.filter((c) => Number(c.unread_count || 0) > 0).length;
  }, [conversations]);

  const groupsCount = useMemo(() => {
    return conversations.filter(
      (c) =>
        c.is_group === true ||
        c.type === 'group' ||
        c.type === 'subgroup' ||
        (typeof c.id === 'string' && (c.id.startsWith('grp_') || c.id.startsWith('sub_')))
    ).length;
  }, [conversations]);

  // Real-time filtered conversations (Filter Tabs + Debounced Search)
  const filteredConversations = useMemo(() => {
    return conversations.filter((c) => {
      // 1. Tab category filter
      if (activeFilter === 'unread') {
        const unread = Number(c.unread_count || 0);
        if (unread <= 0) return false;
      } else if (activeFilter === 'groups') {
        const isGroup =
          c.is_group === true ||
          c.type === 'group' ||
          c.type === 'subgroup' ||
          (typeof c.id === 'string' && (c.id.startsWith('grp_') || c.id.startsWith('sub_')));
        if (!isGroup) return false;
      }

      // 2. Debounced search query
      if (debouncedQuery) {
        const title = (c.title || c.peer_nickname || c.name || '').toLowerCase();
        const snippet = (
          typeof c.last_message === 'string'
            ? c.last_message
            : c.last_message?.content || ''
        ).toLowerCase();
        const participantMatch = c.participants?.some(
          (p) =>
            p.username?.toLowerCase().includes(debouncedQuery) ||
            p.display_name?.toLowerCase().includes(debouncedQuery)
        );

        if (!title.includes(debouncedQuery) && !snippet.includes(debouncedQuery) && !participantMatch) {
          return false;
        }
      }

      return true;
    });
  }, [conversations, activeFilter, debouncedQuery]);

  const favoriteContacts = useMemo(() => {
    const byId = new Map<string, Conversation>();
    conversations.forEach((c) => {
      const id = c.id || c.room_id;
      if (id) byId.set(id, c);
    });
    // Urutan mengikuti waktu ditambahkan; id yang percakapannya sudah tak ada dilewati.
    return favoriteIds.flatMap((id) => {
      const c = byId.get(id);
      if (!c) return [];
      const title = c.title || c.peer_nickname || c.name || 'Chat';
      return [
        {
          id,
          name: title.trim().split(/\s+/)[0],
          fullName: title,
          avatarUrl: c.avatar_url || c.peer_avatar_url,
          unreadCount: c.unread_count ?? 0,
          conversation: c,
        },
      ];
    });
  }, [conversations, favoriteIds]);

  const trayItems = useMemo(
    () =>
      buildHomeTrayItems({
        conversations,
        favoriteContacts,
        activeVoiceByGroup,
      }),
    [conversations, favoriteContacts, activeVoiceByGroup]
  );

  const handleTrayItemPress = useCallback(
    (item: HomeTrayItem) => {
      if (item.conversation) {
        handleChatPress(item.conversation);
      }
    },
    [handleChatPress]
  );

  const handleTrayItemLongPress = useCallback((item: HomeTrayItem) => {
    if (item.conversation) {
      setChatMenuTarget(item.conversation);
    }
  }, []);

  const handleConfirmLogout = () => {
    setIsActionMenuOpen(false);
    showAlert(
      t('chats.recent.logoutTitle'),
      t('chats.recent.logoutBody'),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('chats.recent.logoutConfirm'),
          style: 'destructive',
          onPress: logout,
        },
      ]
    );
  };

  const renderEmptyState = () => {
    if (debouncedQuery) {
      return (
        <View style={styles.emptyContainer}>
          <IconText style={styles.emptyIcon}>🔍</IconText>
          <Text style={styles.emptyTitle}>{t('chats.recent.emptySearchTitle')}</Text>
          <Text style={styles.emptySubtitle}>
            {t('chats.recent.emptySearchSubtitle', { query: searchQuery })}
          </Text>
          <TouchableOpacity
            style={styles.clearFilterBtn}
            onPress={() => setSearchQuery('')}
            activeOpacity={0.8}
          >
            <Text style={styles.clearFilterBtnText}>{t('chats.recent.clearFilter')}</Text>
          </TouchableOpacity>
        </View>
      );
    }

    if (activeFilter === 'unread') {
      return (
        <View style={styles.emptyContainer}>
          <IconText style={styles.emptyIcon}>✅</IconText>
          <Text style={styles.emptyTitle}>{t('chats.recent.emptyUnreadTitle')}</Text>
          <Text style={styles.emptySubtitle}>
            {t('chats.recent.emptyUnreadSubtitle')}
          </Text>
          <TouchableOpacity
            style={styles.clearFilterBtn}
            onPress={() => setActiveFilter('all')}
            activeOpacity={0.8}
          >
            <Text style={styles.clearFilterBtnText}>{t('chats.recent.showAllChats')}</Text>
          </TouchableOpacity>
        </View>
      );
    }

    if (activeFilter === 'groups') {
      return (
        <View style={styles.emptyContainer}>
          <IconText style={styles.emptyIcon}>👥</IconText>
          <Text style={styles.emptyTitle}>{t('chats.recent.emptyGroupsTitle')}</Text>
          <Text style={styles.emptySubtitle}>
            {t('chats.recent.emptyGroupsSubtitle')}
          </Text>
          {onStartNewGroup && (
            <TouchableOpacity
              style={styles.startChatBtn}
              onPress={onStartNewGroup}
              activeOpacity={0.85}
            >
              <Text style={styles.startChatBtnText}>{t('chats.recent.newGroupBtn')}</Text>
            </TouchableOpacity>
          )}
        </View>
      );
    }

    return (
      <View style={styles.emptyContainer}>
        <IconText style={styles.emptyIcon}>💬</IconText>
        <Text style={styles.emptyTitle}>{t('chats.recent.emptyAllTitle')}</Text>
        <Text style={styles.emptySubtitle}>
          {t('chats.recent.emptyAllSubtitle')}
        </Text>
        {onStartNewChat && (
          <TouchableOpacity
            style={styles.startChatBtn}
            onPress={onStartNewChat}
            activeOpacity={0.85}
          >
            <Text style={styles.startChatBtnText}>{t('chats.recent.startChatBtn')}</Text>
          </TouchableOpacity>
        )}
      </View>
    );
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top }]}>
      {/* Pendar halus biru di bagian atas layar */}
      <ProfileHeroBackdrop variant="subtle" height={150 + insets.top} />

      {/* Clean Top Header — Wordmark + Forum Header Action + Menu */}
      <View style={styles.header}>
        <View style={styles.headerTitleRow}>
          <Text style={styles.headerTitle}>
            <Text style={{ color: isDark ? '#38bdf8' : '#126ee3' }}>Wuzz</Text>
            <Text style={{ color: isDark ? '#fbbf24' : '#f59e0b' }}>Chat</Text>
          </Text>
          <View style={styles.statusDotIndicator}>
            <View
              style={[
                styles.statusDot,
                wsState === 'connected' ? styles.statusDotOnline : styles.statusDotOffline,
              ]}
            />
          </View>
        </View>

        <View style={styles.headerRightActions}>
          {onCreateGroupForForum && onEnterForum && (
            <ForumBubble
              placement="header"
              conversations={conversations}
              onCreateGroupForForum={onCreateGroupForForum}
              onEnterForum={onEnterForum}
            />
          )}
          <TouchableOpacity
            onPress={() => setIsActionMenuOpen(true)}
            activeOpacity={0.7}
            style={styles.headerActionButton}
            hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
            accessibilityLabel="Menu"
          >
            <IconText style={styles.headerActionIcon}>⋮</IconText>
          </TouchableOpacity>
        </View>
      </View>

      {/* Pill Search Input */}
      <View style={styles.searchBarContainer}>
        <View style={styles.searchInputWrapper}>
          <Icon name="search" size={18} color={colors.textMuted} style={{ marginRight: 8 }} />
          <TextInput
            style={styles.searchInput}
            placeholder={t('chats.recent.searchPlaceholder')}
            placeholderTextColor={colors.textMuted}
            value={searchQuery}
            onChangeText={setSearchQuery}
            returnKeyType="search"
            autoCapitalize="none"
            autoCorrect={false}
          />
          {searchQuery.length > 0 && (
            <TouchableOpacity
              onPress={() => setSearchQuery('')}
              style={styles.clearSearchButton}
              hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
              accessibilityLabel={t('chats.recent.clearSearch')}
            >
              <Icon name="close" size={16} color={colors.textMuted} />
            </TouchableOpacity>
          )}
        </View>
      </View>

      {/* Tray Horizontal Aktif & Favorit — auto-hide total saat kosong (0 ruang mati) */}
      {trayItems.length > 0 && (
        <View style={styles.traySection}>
          <ScrollView
            horizontal
            showsHorizontalScrollIndicator={false}
            contentContainerStyle={styles.trayScrollContent}
          >
            {trayItems.map((item) => {
              const isVoice = item.kind === 'voice';
              const isPodcast = item.voiceMode === 'podcast';
              const ringColor = isVoice
                ? (isPodcast ? (isDark ? '#A78BFA' : '#7C3AED') : (isDark ? '#10B981' : '#059669'))
                : colors.cardBorderSoft;
              const badgeBg = isPodcast ? '#7C3AED' : '#059669';

              const accessibilityLabel = isVoice
                ? `${item.fullName || item.label}, ${isPodcast ? t('chats.item.activePodcast') : t('chats.item.activeMeeting')}`
                : item.fullName || item.label;

              return (
                <TouchableOpacity
                  key={item.id}
                  style={styles.trayItem}
                  onPress={() => handleTrayItemPress(item)}
                  onLongPress={() => handleTrayItemLongPress(item)}
                  activeOpacity={0.78}
                  accessibilityRole="button"
                  accessibilityLabel={accessibilityLabel}
                >
                  <View style={[styles.trayAvatarRing, { borderColor: ringColor }]}>
                    <Avatar
                      name={item.fullName || item.label}
                      avatarUrl={item.avatarUrl}
                      size={50}
                      isGroup={isVoice ? false : item.isGroup}
                      isOnline={item.isOnline}
                      shape="circle"
                      unreadCount={0}
                    />
                    {isVoice && (
                      <View style={[styles.trayVoiceBadge, { backgroundColor: badgeBg }]}>
                        <Icon
                          name={isPodcast ? 'headphones' : 'mic'}
                          size={11}
                          color="#ffffff"
                        />
                      </View>
                    )}
                  </View>
                  <Text style={styles.trayItemLabel} numberOfLines={1}>
                    {item.label}
                  </Text>
                </TouchableOpacity>
              );
            })}
          </ScrollView>
        </View>
      )}

      {/* Filter Tabs (All, Unread, Groups) */}
      <View style={styles.filterTabsContainer}>
        <TouchableOpacity
          style={[styles.filterChip, activeFilter === 'all' && styles.filterChipActive]}
          onPress={() => setActiveFilter('all')}
          activeOpacity={0.75}
        >
          <Text
            style={[
              styles.filterChipText,
              activeFilter === 'all' && styles.filterChipTextActive,
            ]}
          >
            {t('chats.recent.filterAll')}
          </Text>
        </TouchableOpacity>

        <TouchableOpacity
          style={[styles.filterChip, activeFilter === 'unread' && styles.filterChipActive]}
          onPress={() => setActiveFilter('unread')}
          activeOpacity={0.75}
        >
          <Text
            style={[
              styles.filterChipText,
              activeFilter === 'unread' && styles.filterChipTextActive,
            ]}
          >
            {t('chats.recent.filterUnread')}
          </Text>
          {unreadCount > 0 && (
            <View style={[styles.filterBadge, activeFilter === 'unread' && styles.filterBadgeOnActive]}>
              <Text style={[styles.filterBadgeText, activeFilter === 'unread' && styles.filterBadgeTextOnActive]}>
                {unreadCount}
              </Text>
            </View>
          )}
        </TouchableOpacity>

        <TouchableOpacity
          style={[styles.filterChip, activeFilter === 'groups' && styles.filterChipActive]}
          onPress={() => setActiveFilter('groups')}
          activeOpacity={0.75}
        >
          <Text
            style={[
              styles.filterChipText,
              activeFilter === 'groups' && styles.filterChipTextActive,
            ]}
          >
            {t('chats.recent.filterGroups')}
          </Text>
          {groupsCount > 0 && (
            <View style={[styles.filterCountTag, activeFilter === 'groups' && styles.filterBadgeOnActive]}>
              <Text style={[styles.filterCountTagText, activeFilter === 'groups' && styles.filterBadgeTextOnActive]}>
                {groupsCount}
              </Text>
            </View>
          )}
        </TouchableOpacity>
      </View>

      {/* Main Conversation List (Pure White Rows with subtle dividers) */}
      {isBlankLoading ? (
        <View style={styles.centerContainer}>
          {showLoadingSpinner && (
            <>
              <ActivityIndicator size="large" color={colors.accentPrimary} />
              <Text style={styles.loadingText}>{t('chats.recent.loading')}</Text>
            </>
          )}
        </View>
      ) : (
        <View style={styles.listWrapper}>
          <FlatList
            data={filteredConversations}
            keyExtractor={(item, index) => item.id || item.room_id || String(index)}
            renderItem={renderChatItem}
            initialNumToRender={12}
            maxToRenderPerBatch={8}
            windowSize={9}
            removeClippedSubviews
            contentContainerStyle={[
              styles.listContent,
              { paddingBottom: Math.max(insets.bottom + 112, 124) },
            ]}
            refreshControl={
              <RefreshControl
                refreshing={isRefreshing}
                onRefresh={() => refreshConversations(false)}
                tintColor={colors.accentPrimary}
                colors={[colors.accentPrimary]}
              />
            }
            ListEmptyComponent={renderEmptyState}
          />
        </View>
      )}

      {/* Menu obrolan (tekan-tahan): favorit & sematan */}
      {(() => {
        const roomId = chatMenuTarget?.id || chatMenuTarget?.room_id || '';
        const isFavorite = favoriteIds.includes(roomId);
        const isPinned = Boolean(chatMenuTarget?.is_pinned || chatMenuTarget?.pinned);
        // Hanya obrolan pribadi: di grup, menghapus riwayat membuat grup hilang padahal pengguna masih anggota
        const isDirect = (chatMenuTarget?.type ?? 'direct') === 'direct' && !chatMenuTarget?.is_group;
        const isFull = !isFavorite && favoriteIds.length >= maxFavorites;
        return (
          <BottomSheetModal
            visible={chatMenuTarget !== null}
            onClose={() => setChatMenuTarget(null)}
            title={
              chatMenuTarget?.title ||
              chatMenuTarget?.peer_nickname ||
              chatMenuTarget?.name ||
              t('chats.item.defaultName')
            }
          >
            <View style={styles.actionMenuList}>
              <ActionMenuItem
                icon="⭐"
                label={isFavorite ? t('chats.recent.menuFavRemove') : t('chats.recent.menuFavAdd')}
                subtitle={
                  isFull
                    ? t('chats.recent.menuFavFull', { max: maxFavorites })
                    : isFavorite
                      ? t('chats.recent.menuFavRemoveSub')
                      : t('chats.recent.menuFavAddSub')
                }
                onPress={isFull ? () => {} : handleToggleFavoriteFromMenu}
              />
              <ActionMenuItem
                icon="📌"
                label={isPinned ? t('chats.recent.menuUnpin') : t('chats.recent.menuPin')}
                subtitle={
                  isPinned ? t('chats.recent.menuUnpinSub') : t('chats.recent.menuPinSub')
                }
                onPress={handleTogglePinFromMenu}
              />
              <ActionMenuItem
                icon={
                  <Icon
                    name={chatMenuTarget?.is_notify_muted ? 'bell' : 'bellOff'}
                    size={20}
                    color={colors.accentPrimary}
                  />
                }
                label={
                  chatMenuTarget?.is_notify_muted
                    ? t('chats.recent.menuUnmute')
                    : t('chats.recent.menuMute')
                }
                subtitle={
                  chatMenuTarget?.is_notify_muted
                    ? t('chats.recent.menuUnmuteSub')
                    : t('chats.recent.menuMuteSub')
                }
                onPress={handleToggleNotifyMuteFromMenu}
              />
              {isDirect && (
                <ActionMenuItem
                  icon="🗑️"
                  label={t('chats.recent.menuDelete')}
                  subtitle={t('chats.recent.menuDeleteSub')}
                  destructive
                  onPress={handleDeleteChatFromMenu}
                />
              )}
            </View>
          </BottomSheetModal>
        );
      })()}

      {/* Aurora Action Bottom Sheet Menu */}
      <BottomSheetModal
        visible={isActionMenuOpen}
        onClose={() => setIsActionMenuOpen(false)}
        title={t('chats.recent.accountMenuTitle')}
      >
        {user && (
          <View style={styles.actionProfileCard}>
            <Avatar name={user.display_name || user.username} size={48} />
            <View style={styles.actionProfileInfo}>
              <Text style={styles.actionProfileName} numberOfLines={1}>
                {user.display_name || user.username}
              </Text>
              <Text style={styles.actionProfileUsername}>@{user.username || 'user'}</Text>
              <View style={styles.actionE2eeBadge}>
                <IconText style={styles.actionE2eeText}>{t('chats.recent.e2eeActiveBadge')}</IconText>
              </View>
            </View>
          </View>
        )}

        <View style={styles.actionMenuList}>
          {onStartNewGroup && (
            <ActionMenuItem
              icon="👥"
              label={t('chats.recent.menuCreateGroup')}
              subtitle={t('chats.recent.menuCreateGroupSub')}
              onPress={() => {
                setIsActionMenuOpen(false);
                onStartNewGroup();
              }}
            />
          )}

          <ActionMenuItem
            icon="💻"
            label={t('chats.recent.menuTransferKey')}
            subtitle={t('chats.recent.menuTransferKeySub')}
            onPress={() => {
              setIsActionMenuOpen(false);
              setIsDeviceTransferModalOpen(true);
            }}
          />

          <ActionMenuItem
            icon="🔔"
            label={t('chats.recent.menuNotifications')}
            subtitle={t('chats.recent.menuNotificationsSub')}
            onPress={() => {
              setIsActionMenuOpen(false);
              setIsNotificationModalOpen(true);
            }}
          />

          <ActionMenuItem
            icon="🚪"
            label={t('chats.recent.menuLogout')}
            subtitle={t('chats.recent.menuLogoutSub')}
            destructive
            onPress={handleConfirmLogout}
          />
        </View>
      </BottomSheetModal>

      {/* Push Notification Preferences & Diagnostics Modal */}
      <NotificationSettingsModal
        visible={isNotificationModalOpen}
        onClose={() => setIsNotificationModalOpen(false)}
      />

      {/* Multi-Device QR Code E2EE Key Transfer Modal */}
      <DeviceTransferModal
        role="sender"
        visible={isDeviceTransferModalOpen}
        onClose={() => setIsDeviceTransferModalOpen(false)}
      />

      {/* Single Primary Compose FAB (floating bottom-right, above tab bar) */}
      {onStartNewChat && (
        <TouchableOpacity
          style={[
            styles.fab,
            { bottom: getFabBottom(insets.bottom) },
          ]}
          onPress={onStartNewChat}
          activeOpacity={0.82}
          accessibilityLabel={t('chats.recent.fabStartNewChat')}
          accessibilityRole="button"
        >
          <Icon name="edit" size={22} color="#ffffff" />
        </TouchableOpacity>
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  const typography = makeTypography(colors);
  const primaryBlue = isDark ? '#1479cc' : '#126ee3';
  return StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.bgBase,
  },
  header: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingHorizontal: 20,
    paddingTop: 12,
    paddingBottom: 8,
    backgroundColor: 'transparent',
  },
  headerTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  headerTitle: {
    fontSize: 30,
    fontWeight: '800',
    color: colors.textPrimary,
    letterSpacing: -0.5,
  },
  statusDotIndicator: {
    marginLeft: 8,
    padding: 2,
  },
  statusDot: {
    width: 8,
    height: 8,
    borderRadius: 4,
  },
  statusDotOnline: {
    backgroundColor: colors.colorOnline,
  },
  statusDotOffline: {
    backgroundColor: colors.textMuted,
  },
  headerRightActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  headerActionButton: {
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: colors.bgSurface,
    borderWidth: 1,
    borderColor: colors.cardBorderSoft,
    justifyContent: 'center',
    alignItems: 'center',
  },
  headerActionIcon: {
    fontSize: 18,
    color: colors.textPrimary,
  },
  fab: {
    ...makeFabStyle(colors),
    backgroundColor: primaryBlue,
  },
  searchBarContainer: {
    paddingHorizontal: 20,
    paddingTop: 4,
    paddingBottom: 10,
    backgroundColor: 'transparent',
  },
  searchInputWrapper: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: isDark ? 'rgba(30, 41, 59, 0.78)' : 'rgba(255, 255, 255, 0.92)',
    borderRadius: 999,
    borderWidth: 1,
    borderColor: colors.cardBorderSoft,
    paddingHorizontal: 16,
    height: 44,
  },
  searchInput: {
    flex: 1,
    color: colors.textPrimary,
    fontSize: 14,
    paddingVertical: 0,
    height: '100%',
  },
  clearSearchButton: {
    padding: 4,
    justifyContent: 'center',
    alignItems: 'center',
  },
  traySection: {
    paddingTop: 2,
    paddingBottom: 10,
    backgroundColor: 'transparent',
  },
  trayScrollContent: {
    paddingHorizontal: 20,
    gap: 12,
  },
  trayItem: {
    width: 66,
    alignItems: 'center',
  },
  trayAvatarRing: {
    borderWidth: 2,
    borderRadius: 30,
    padding: 2,
    position: 'relative',
  },
  trayVoiceBadge: {
    position: 'absolute',
    right: -1,
    bottom: -1,
    width: 20,
    height: 20,
    borderRadius: 10,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 1.5,
    borderColor: colors.bgBase,
  },
  trayItemLabel: {
    fontSize: 11,
    fontWeight: '600',
    color: colors.textPrimary,
    marginTop: 5,
    textAlign: 'center',
  },
  filterTabsContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 20,
    paddingBottom: 10,
    gap: 8,
    backgroundColor: 'transparent',
  },
  filterChip: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 14,
    paddingVertical: 5,
    borderRadius: 999,
    backgroundColor: colors.bgSurface,
    borderWidth: 1,
    borderColor: colors.cardBorderSoft,
    minHeight: 32,
  },
  filterChipActive: {
    backgroundColor: primaryBlue,
    borderColor: primaryBlue,
  },
  filterChipText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  filterChipTextActive: {
    color: '#ffffff',
    fontWeight: '700',
  },
  filterBadge: {
    marginLeft: 6,
    backgroundColor: colors.tintAccent10,
    borderRadius: 10,
    minWidth: 18,
    height: 18,
    paddingHorizontal: 5,
    justifyContent: 'center',
    alignItems: 'center',
  },
  filterBadgeOnActive: {
    backgroundColor: 'rgba(255, 255, 255, 0.24)',
  },
  filterBadgeText: {
    fontSize: 10,
    fontWeight: '800',
    color: isDark ? '#38bdf8' : '#126ee3',
  },
  filterBadgeTextOnActive: {
    color: '#ffffff',
  },
  filterCountTag: {
    marginLeft: 6,
    backgroundColor: colors.bgSurfaceHover,
    borderRadius: 10,
    minWidth: 18,
    height: 18,
    paddingHorizontal: 5,
    justifyContent: 'center',
    alignItems: 'center',
  },
  filterCountTagText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.textSecondary,
  },
  listWrapper: {
    flex: 1,
    backgroundColor: colors.bgSurface,
    borderTopLeftRadius: 24,
    borderTopRightRadius: 24,
    overflow: 'hidden',
  },
  listContent: {
    flexGrow: 1,
  },
  centerContainer: {
    flex: 1,
    justifyContent: 'center',
    alignItems: 'center',
    backgroundColor: colors.bgSurface,
  },
  loadingText: {
    fontSize: 13,
    color: colors.textSecondary,
    marginTop: 12,
  },
  emptyContainer: {
    flex: 1,
    paddingTop: 60,
    paddingHorizontal: 32,
    alignItems: 'center',
  },
  emptyIcon: {
    fontSize: 40,
    marginBottom: 12,
  },
  emptyTitle: {
    fontSize: 16,
    fontWeight: '700',
    color: colors.textPrimary,
    marginBottom: 6,
    textAlign: 'center',
  },
  emptySubtitle: {
    fontSize: 13,
    color: colors.textMuted,
    textAlign: 'center',
    lineHeight: 19,
    maxWidth: 280,
  },
  startChatBtn: {
    marginTop: 16,
    paddingHorizontal: 20,
    paddingVertical: 10,
    borderRadius: 20,
    backgroundColor: colors.accentFill,
  },
  startChatBtnText: {
    fontSize: 13,
    fontWeight: '700',
    color: '#ffffff',
  },
  clearFilterBtn: {
    marginTop: 16,
    paddingHorizontal: 18,
    paddingVertical: 8,
    borderRadius: 18,
    backgroundColor: colors.bgInputFocused,
  },
  clearFilterBtnText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  actionProfileCard: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgBase,
    borderRadius: 16,
    padding: spacing.md,
    marginBottom: spacing.md,
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  actionProfileInfo: {
    marginLeft: spacing.md,
    flex: 1,
  },
  actionProfileName: {
    ...typography.body,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  actionProfileUsername: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: 2,
  },
  actionE2eeBadge: {
    alignSelf: 'flex-start',
    backgroundColor: colors.tintAccent10,
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: 6,
    marginTop: 4,
  },
  actionE2eeText: {
    fontSize: 11,
    color: colors.accentPrimary,
    fontWeight: '600',
  },
  actionMenuList: {
    paddingBottom: spacing.sm,
  },
});
};


