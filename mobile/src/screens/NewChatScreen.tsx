import { useFollowContactEnabled } from '../services/appConfigStore';
import { followsApi } from '../api/follows';
import { contactError } from '../components/follow/FollowFeedback';
import { getUserErrorMessage } from '../utils/errorNormalizer';
/**
 * WuzzChat Mobile UI - NewChatScreen
 * Contact Search & Direct Conversation Initiation Screen
 * With Public Group Discovery & Preview Confirmation (DEC-012).
 * WhatsApp Single-Screen Flow, Debounced Querying, & Anti-Double-Action Guard.
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  BackHandler,
  Keyboard,
  SectionList,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { searchUsers, startDirectChat } from '../api/users';
import { groupsApi } from '../api/groups';
import { formatStars } from '../api/stars';
import { Conversation, GroupDetails, User } from '../api/types';
import { Avatar } from '../components/Avatar';
import { GroupPreviewModal } from '../components/GroupPreviewModal';
import { useAuth } from '../context/AuthContext';
import { useConnection } from '../context/ConnectionContext';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { IconText } from '../components/IconText';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { Icon } from '../components/Icon';
import { showAlert } from '../services/dialog';
import { useI18n } from '../i18n';

export interface NewChatScreenProps {
  onBack: () => void;
  onSelectChat: (conversation: Conversation) => void;
  onNavigateToNewGroup?: () => void;
  onNavigateToFriends?: () => void;
  onOpenUserProfile?: (userId: string) => void;
}

interface UserSection {
  title: string;
  type: 'users';
  data: User[];
}

interface GroupSection {
  title: string;
  type: 'groups';
  data: GroupDetails[];
}

type SearchSection = UserSection | GroupSection;

export const NewChatScreen: React.FC<NewChatScreenProps> = ({
  onBack,
  onSelectChat,
  onNavigateToNewGroup,
  onNavigateToFriends,
  onOpenUserProfile,
}) => {
  const followEnabled = useFollowContactEnabled();
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const { user: currentUser, token } = useAuth();
  const sessionRef = useRef(token);
  sessionRef.current = token;
  const { friends, sendFriendRequest } = useConnection();

  const [searchQuery, setSearchQuery] = useState<string>('');
  const [userResults, setUserResults] = useState<User[]>([]);
  const [publicGroupResults, setPublicGroupResults] = useState<GroupDetails[]>([]);
  const [selectedPublicGroup, setSelectedPublicGroup] = useState<GroupDetails | null>(null);
  const [isSearching, setIsSearching] = useState<boolean>(false);
  const [startingUserId, setStartingUserId] = useState<string | null>(null);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const searchGeneration = useRef(0);
  useEffect(() => {
    searchGeneration.current++;
    setUserResults([]); setPublicGroupResults([]); setStartingUserId(null); setErrorMessage(null);
    return () => { searchGeneration.current++; if (debounceTimerRef.current) clearTimeout(debounceTimerRef.current); };
  }, [token]);
  const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Handle hardware Android Back button
  useEffect(() => {
    const backAction = () => {
      if (selectedPublicGroup) {
        setSelectedPublicGroup(null);
        return true;
      }
      onBack();
      return true;
    };

    const backHandler = BackHandler.addEventListener('hardwareBackPress', backAction);
    return () => backHandler.remove();
  }, [onBack, selectedPublicGroup]);

  // Debounced search for both users and public groups
  const performSearch = useCallback((query: string) => {
    const generation = ++searchGeneration.current;
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
    }

    const trimmed = query.trim();
    if (!trimmed) {
      setUserResults([]);
      setPublicGroupResults([]);
      setIsSearching(false);
      setErrorMessage(null);
      return;
    }

    setIsSearching(true);
    setErrorMessage(null);

    debounceTimerRef.current = setTimeout(async () => {
      try {
        const [usersRes, groupsRes] = await Promise.allSettled([
          searchUsers(trimmed),
          groupsApi.searchPublicGroups(trimmed),
        ]);

        if (generation !== searchGeneration.current) return;
        if (usersRes.status === 'rejected' && groupsRes.status === 'rejected') {
          setErrorMessage(getUserErrorMessage(usersRes.reason, t('chats.new.searchError')));
          setUserResults([]);
          setPublicGroupResults([]);
          return;
        }
        const users = usersRes.status === 'fulfilled' ? usersRes.value || [] : [];
        const groups = groupsRes.status === 'fulfilled' ? groupsRes.value || [] : [];

        setUserResults(users);
        setPublicGroupResults(groups);
      } catch (err: any) {
        if (generation !== searchGeneration.current) return;
        console.warn('[NewChatScreen] Search failed:', err);
        setErrorMessage(getUserErrorMessage(err, t('chats.new.searchError')));
        setUserResults([]);
        setPublicGroupResults([]);
      } finally {
        if (generation === searchGeneration.current) setIsSearching(false);
      }
    }, 300);
  }, [t]);

  const handleQueryChange = (text: string) => {
    setSearchQuery(text);
    performSearch(text);
  };

  const handleClearQuery = () => {
    searchGeneration.current++;
    setSearchQuery('');
    setUserResults([]);
    setPublicGroupResults([]);
    setIsSearching(false);
    setErrorMessage(null);
  };

  // Start direct conversation with selected user
  const handleSelectUser = async (targetUser: User) => {
    if (startingUserId) return; // Anti-double-action guard

    Keyboard.dismiss();
    console.log('[NewChatScreen] handleSelectUser clicked:', targetUser.username, targetUser.id);

    // Private account check
    const isFriend = friends.some((f) => f.id === targetUser.id);
    if (!followEnabled && targetUser.is_private_account && !isFriend) {
      showAlert(
        t('chats.new.privateTitle'),
        t('chats.new.privateBody', { name: targetUser.display_name || targetUser.username }),
        [
          { text: t('common.cancel'), style: 'cancel' },
          {
            text: t('chats.new.addFriend'),
            onPress: async () => {
              try {
                await sendFriendRequest(targetUser.id);
                showAlert(t('chats.new.requestSentTitle'), t('chats.new.requestSentBody'));
              } catch (err: any) {
                showAlert(t('chats.recent.pinFailedTitle'), getUserErrorMessage(err, t('chats.new.requestFailed')));
              }
            },
          },
        ]
      );
      return;
    }

    const session = token;
    const options = { skipAuth: true, headers: { Authorization: `Bearer ${session}` } };
    setStartingUserId(targetUser.id);
    setErrorMessage(null);

    try {
      if (followEnabled && currentUser?.id !== targetUser.id) {
        const status = await followsApi.status(targetUser.id, options);
        if (sessionRef.current !== session) return;
        if (!status.can_start_dm && !status.can_send_dm) {
          if (onOpenUserProfile) { onOpenUserProfile(targetUser.id); return; }
          throw { code: 'CONTACT_RESTRICTED' };
        }
      }
      const response = await startDirectChat(targetUser.id, options);
      if (sessionRef.current !== session) return;
      if (response?.room_id) {
        onSelectChat({
          id: response.room_id,
          room_id: response.room_id,
          title: targetUser.display_name || targetUser.username,
          peer_nickname: targetUser.display_name || targetUser.username,
          avatar_url: targetUser.avatar_url,
          peer_id: targetUser.id,
          is_group: false,
          type: 'direct',
        });
      } else {
        setErrorMessage(t('chats.new.openFailed'));
      }
    } catch (err: any) {
      if (sessionRef.current !== session) return;
      if (followEnabled) { setErrorMessage(contactError(err, t)); return; }
      console.warn('[NewChatScreen] Failed to start conversation:', err);
      const isPrivateError =
        err?.message?.toLowerCase().includes('private') || err?.status === 403;
      if (isPrivateError) {
        showAlert(
          t('chats.new.privateTitle'),
          t('chats.new.privateBodyMustFriend', { name: targetUser.display_name || targetUser.username }),
          [
            { text: t('common.cancel'), style: 'cancel' },
            {
              text: t('chats.new.addFriend'),
              onPress: async () => {
                try {
                  await sendFriendRequest(targetUser.id);
                  showAlert(t('chats.new.requestSentTitle'), t('chats.new.requestSentBody'));
                } catch (reqErr: any) {
                  showAlert(t('chats.recent.pinFailedTitle'), getUserErrorMessage(reqErr, t('chats.new.requestFailed')));
                }
              },
            },
          ]
        );
      } else {
        setErrorMessage(getUserErrorMessage(err, t('chats.new.startFailed')));
      }
    } finally {
      if (sessionRef.current === session) setStartingUserId(null);
    }
  };

  // Select public group -> Trigger DEC-012 Preview Confirmation (Anti-Accidental Auto-Join)
  const handleSelectPublicGroup = (group: GroupDetails) => {
    Keyboard.dismiss();
    console.log('[NewChatScreen] Opening public group preview:', group.title, group.id);
    setSelectedPublicGroup(group);
  };

  // Callback when user confirms join / opens group from modal
  const handleGroupJoined = (joinedGroup: GroupDetails) => {
    setSelectedPublicGroup(null);
    onSelectChat({
      id: joinedGroup.id,
      room_id: joinedGroup.id,
      title: joinedGroup.title || (joinedGroup as any).name || t('chats.new.publicGroupDefault'),
      peer_nickname: joinedGroup.title || (joinedGroup as any).name || t('chats.new.publicGroupDefault'),
      avatar_url: joinedGroup.avatar_url,
      is_group: true,
      type: 'group',
    });
  };

  const renderUserItem = (item: User) => {
    const isMe = currentUser?.id === item.id;
    const isPending = startingUserId === item.id;

    return (
      <TouchableOpacity
        key={item.id}
        style={[styles.itemContainer, isPending && styles.itemDisabled]}
        onPress={() => handleSelectUser(item)}
        onLongPress={followEnabled && !isMe ? () => onOpenUserProfile?.(item.id) : undefined}
        disabled={isPending || isMe}
        activeOpacity={0.7}
      >
        <Avatar
          name={item.display_name || item.username}
          avatarUrl={item.avatar_url}
          size={48}
        />
        <View style={styles.itemInfo}>
          <View style={styles.nameRow}>
            <Text style={styles.displayName} numberOfLines={1}>
              {item.display_name || item.username}
            </Text>
            {item.is_verified && <VerifiedBadge size={14} style={{ marginLeft: spacing.xs }} />}
            {item.is_private_account && (
              <IconText style={{ fontSize: 13, marginLeft: 2 }}>
                🔒
              </IconText>
            )}
            {isMe && (
              <Text style={styles.meBadge}>{t('chats.new.meBadge')}</Text>
            )}
          </View>
          <Text style={styles.subText} numberOfLines={1}>
            @{item.username}
          </Text>
          {item.status_message ? (
            <Text style={styles.statusMessage} numberOfLines={1}>
              {item.status_message}
            </Text>
          ) : null}
        </View>

        {isPending ? (
          <ActivityIndicator size="small" color={colors.accentPrimary} />
        ) : (
          <Text style={styles.chevron}>›</Text>
        )}
      </TouchableOpacity>
    );
  };

  const renderGroupItem = (item: GroupDetails) => {
    const title = item.title || (item as any).name || t('chats.new.publicGroupDefault');
    const memberCount = item.member_count ?? 1;

    return (
      <TouchableOpacity
        key={item.id}
        style={styles.itemContainer}
        onPress={() => handleSelectPublicGroup(item)}
        activeOpacity={0.7}
      >
        <Avatar
          name={title}
          avatarUrl={item.avatar_url}
          size={48}
        />
        <View style={styles.itemInfo}>
          <View style={styles.nameRow}>
            <Text style={styles.displayName} numberOfLines={1}>
              {title}
            </Text>
            <View style={styles.publicBadgeSmall}>
              <IconText style={styles.publicBadgeSmallText}>{t('chats.new.publicBadge')}</IconText>
            </View>
            {item.is_paid && (item.price_stars ?? 0) > 0 ? (
              <View style={styles.publicBadgeSmall}>
                <IconText style={styles.publicBadgeSmallText}>⭐ {formatStars(item.price_stars!)}</IconText>
              </View>
            ) : null}
          </View>

          <View style={styles.groupMetaRow}>
            {item.group_username ? (
              <Text style={styles.subText} numberOfLines={1}>
                @{item.group_username} •{' '}
              </Text>
            ) : null}
            <Text style={styles.membersCountText}>
              {t('chats.new.membersCount', { count: memberCount })}
            </Text>
          </View>

          {item.description ? (
            <Text style={styles.statusMessage} numberOfLines={1}>
              {item.description}
            </Text>
          ) : null}
        </View>

        <Text style={styles.chevron}>›</Text>
      </TouchableOpacity>
    );
  };

  // Build section list data
  const sections: SearchSection[] = [];
  if (publicGroupResults.length > 0) {
    sections.push({
      title: t('chats.new.sectionPublicGroups'),
      type: 'groups',
      data: publicGroupResults,
    });
  }
  if (userResults.length > 0) {
    sections.push({
      title: t('chats.new.sectionContacts'),
      type: 'users',
      data: userResults,
    });
  }

  const hasResults = sections.length > 0;
  const isSearchActive = searchQuery.trim().length > 0;

  return (
    <SafeAreaView style={styles.safeArea}>
      {/* Header */}
      <View style={styles.header}>
        <TouchableOpacity
          style={styles.backButton}
          onPress={onBack}
          hitSlop={{ top: 12, bottom: 12, left: 12, right: 12 }}
          activeOpacity={0.7}
        >
          <Icon name="back" size={24} color={colors.textPrimary} />
        </TouchableOpacity>

        <View style={styles.headerTitleContainer}>
          <Text style={styles.headerTitle}>{t('chats.new.title')}</Text>
          <Text style={styles.headerSubtitle}>{t('chats.new.subtitle')}</Text>
        </View>
      </View>

      {/* Search Input Bar */}
      <View style={styles.searchContainer}>
        <View style={styles.searchBar}>
          <IconText style={styles.searchIcon}>🔍</IconText>
          <TextInput
            style={styles.searchInput}
            placeholder={t('chats.new.searchPlaceholder')}
            placeholderTextColor={colors.textMuted}
            value={searchQuery}
            onChangeText={handleQueryChange}
            autoFocus
            autoCapitalize="none"
            autoCorrect={false}
          />
          {isSearching && (
            <ActivityIndicator size="small" color={colors.accentPrimary} style={styles.searchSpinner} />
          )}
          {isSearchActive && !isSearching && (
            <TouchableOpacity onPress={handleClearQuery} hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}>
              <Icon name="close" size={16} color={colors.textMuted} />
            </TouchableOpacity>
          )}
        </View>
      </View>

      {/* Error Message */}
      {errorMessage ? (
        <View style={styles.errorBox}>
          <Text style={styles.errorText}>{errorMessage}</Text>
        </View>
      ) : null}

      {/* Categorized Results or Default Actions */}
      <SectionList<User | GroupDetails, SearchSection>
        sections={sections}
        keyExtractor={(item) => item.id}
        renderItem={({ item, section }) => {
          if (section.type === 'groups') {
            return renderGroupItem(item as GroupDetails);
          }
          return renderUserItem(item as User);
        }}
        renderSectionHeader={({ section }) => (
          <View style={styles.sectionHeader}>
            <IconText style={styles.sectionHeaderTitle}>
              {section.type === 'groups' ? '🌐 ' : '👤 '}
              {section.title}
            </IconText>
            <View style={styles.sectionHeaderBadge}>
              <Text style={styles.sectionHeaderCount}>{section.data.length}</Text>
            </View>
          </View>
        )}
        contentContainerStyle={styles.listContent}
        keyboardShouldPersistTaps="always"
        ListHeaderComponent={
          !isSearchActive ? (
            <View>
              {onNavigateToNewGroup && (
                <TouchableOpacity
                  style={styles.newGroupItem}
                  onPress={onNavigateToNewGroup}
                  activeOpacity={0.7}
                >
                  <View style={styles.newGroupIconWrapper}>
                    <IconText style={styles.newGroupIcon}>👥</IconText>
                  </View>
                  <View style={styles.newGroupInfo}>
                    <Text style={styles.newGroupTitle}>{t('chats.new.newGroupTitle')}</Text>
                    <Text style={styles.newGroupSubtitle}>{t('chats.new.newGroupSubtitle')}</Text>
                  </View>
                  <Text style={styles.chevron}>›</Text>
                </TouchableOpacity>
              )}

              {onNavigateToFriends && (
                <TouchableOpacity
                  style={styles.newGroupItem}
                  onPress={onNavigateToFriends}
                  activeOpacity={0.7}
                >
                  <View
                    style={[
                      styles.newGroupIconWrapper,
                      { backgroundColor: colors.tintAccent10 },
                    ]}
                  >
                    <Icon name="users" size={24} color={colors.accentPrimary} />
                  </View>
                  <View style={styles.newGroupInfo}>
                    <Text style={styles.newGroupTitle}>{followEnabled ? t('follow.followers') : t('chats.new.friendsListTitle')}</Text>
                    <Text style={styles.newGroupSubtitle}>
                      {followEnabled ? t('follow.requests') : friends.length > 0
                        ? t('chats.new.friendsConnected', { count: friends.length })
                        : t('chats.new.manageConnections')}
                    </Text>
                  </View>
                  <Text style={styles.chevron}>›</Text>
                </TouchableOpacity>
              )}
            </View>
          ) : null
        }
        ListEmptyComponent={
          !isSearching && !errorMessage ? (
            <View style={styles.emptyContainer}>
              <IconText style={styles.emptyIcon}>
                {isSearchActive ? '🔍❓' : '💬'}
              </IconText>
              <Text style={styles.emptyTitle}>
                {isSearchActive
                  ? t('chats.new.emptySearchTitle')
                  : t('chats.new.emptyDefaultTitle')}
              </Text>
              <Text style={styles.emptySubtitle}>
                {isSearchActive
                  ? t('chats.new.emptySearchSubtitle', { query: searchQuery })
                  : t('chats.new.emptyDefaultSubtitle')}
              </Text>
            </View>
          ) : null
        }
      />

      {/* DEC-012: Public Group Discovery & Preview Confirmation Modal */}
      <GroupPreviewModal
        visible={Boolean(selectedPublicGroup)}
        group={selectedPublicGroup}
        onClose={() => setSelectedPublicGroup(null)}
        onJoined={handleGroupJoined}
      />
    </SafeAreaView>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  safeArea: {
    flex: 1,
    backgroundColor: colors.bgBase,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
    backgroundColor: colors.bgCardSolid,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  backButton: {
    paddingRight: spacing.md,
    paddingVertical: spacing.xs,
  },
  headerTitleContainer: {
    flex: 1,
  },
  headerTitle: {
    ...typography.h3,
    color: colors.textPrimary,
  },
  headerSubtitle: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: 1,
  },
  searchContainer: {
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    backgroundColor: colors.bgBase,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  searchBar: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgCardSolid,
    borderRadius: radius.full,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs + 2,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  searchIcon: {
    fontSize: 14,
    marginRight: spacing.sm,
  },
  searchInput: {
    ...typography.input,
    flex: 1,
    paddingVertical: 2,
  },
  searchSpinner: {
    marginLeft: spacing.xs,
  },
  errorBox: {
    marginHorizontal: spacing.md,
    marginTop: spacing.sm,
    padding: spacing.sm,
    backgroundColor: colors.tintError10,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.colorError,
  },
  errorText: {
    ...typography.caption,
    color: colors.colorError,
    textAlign: 'center',
  },
  listContent: {
    flexGrow: 1,
  },
  sectionHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    backgroundColor: colors.bgBase,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs + 4,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  sectionHeaderTitle: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.textSecondary,
    textTransform: 'uppercase',
    letterSpacing: 0.5,
  },
  sectionHeaderBadge: {
    backgroundColor: colors.bgElevated,
    paddingHorizontal: spacing.xs + 4,
    paddingVertical: 1,
    borderRadius: radius.full,
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  sectionHeaderCount: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.textMuted,
  },
  itemContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  itemDisabled: {
    opacity: 0.6,
  },
  itemInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  nameRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  displayName: {
    ...typography.body,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  publicBadgeSmall: {
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: colors.accentPrimary,
    paddingHorizontal: 6,
    paddingVertical: 1,
    borderRadius: radius.full,
    marginLeft: spacing.xs,
  },
  publicBadgeSmallText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.accentPrimary,
  },
  meBadge: {
    ...typography.caption,
    color: colors.textMuted,
    fontStyle: 'italic',
  },
  subText: {
    ...typography.caption,
    color: colors.accentPrimary,
    marginTop: 2,
  },
  groupMetaRow: {
    flexDirection: 'row',
    alignItems: 'center',
    marginTop: 2,
  },
  membersCountText: {
    ...typography.caption,
    color: colors.textSecondary,
  },
  statusMessage: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: 2,
  },
  chevron: {
    fontSize: 22,
    color: colors.textMuted,
    marginLeft: spacing.sm,
  },
  emptyContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xl,
    paddingVertical: spacing.xxxl,
    marginTop: 40,
  },
  emptyIcon: {
    fontSize: 48,
    marginBottom: spacing.md,
  },
  emptyTitle: {
    ...typography.h3,
    color: colors.textPrimary,
    marginBottom: spacing.xs,
    textAlign: 'center',
  },
  emptySubtitle: {
    ...typography.bodySecondary,
    color: colors.textMuted,
    textAlign: 'center',
    lineHeight: 20,
  },
  newGroupItem: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.lg,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
    backgroundColor: colors.bgBase,
    marginBottom: spacing.xs,
  },
  newGroupIconWrapper: {
    width: 48,
    height: 48,
    borderRadius: radius.full,
    backgroundColor: colors.accentFill,
    justifyContent: 'center',
    alignItems: 'center',
  },
  newGroupIcon: {
    fontSize: 22,
  },
  newGroupInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  newGroupTitle: {
    ...typography.body,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  newGroupSubtitle: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: 2,
  },
});
};
