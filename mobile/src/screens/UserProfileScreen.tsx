/**
 * WuzzChat Mobile UI - UserProfileScreen
 * Modular, developer-extensible public user profile screen.
 * Displays Avatar, Verified Badge, Role, Bio, extensible Metadata (location, website, social links),
 * and permission-driven action buttons (Chat, Voice Call, or Edit Profile).
 */

import React, { useCallback, useEffect, useState } from 'react';
import {
  ActivityIndicator,
  Linking,
  RefreshControl,
  ScrollView,
  Share,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView, useSafeAreaInsets } from 'react-native-safe-area-context';
import { User, ConversationItem, ConnectionStatusResponse, ConnectionStatus } from '../api/types';
import { getUserProfile, getUserPublicKey, startDirectChat } from '../api/users';
import { APP_LINK_CONFIG } from '../api/config';
import { Avatar } from '../components/Avatar';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { EditProfileModal, EditProfileSection } from '../components/EditProfileModal';
import { PrivateAccountNoticeModal } from '../components/PrivateAccountNoticeModal';
import { ActionConfirmModal } from '../components/ActionConfirmModal';
import { SafetyNumberModal } from '../components/SafetyNumberModal';
import { ReportModal } from '../components/ReportModal';
import { connectionsApi } from '../api/connections';
import { generateSafetyNumber, isContactSafetyVerified } from '../services/e2eeService';
import { useAuth } from '../context/AuthContext';
import { useCall } from '../context/CallContext';
import { useConnection } from '../context/ConnectionContext';
import { radius, shadows, spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { Icon } from '../components/Icon';
import { GroupedRow, GroupedSection, QuickActionBar, QuickActionTile } from '../components/ui/GroupedList';
import { ProfileHeroBackdrop } from '../components/ui/ProfileHeroBackdrop';
import * as Clipboard from 'expo-clipboard';

export interface UserProfileScreenProps {
  userId?: string;
  username?: string;
  initialUser?: User;
  onBack: () => void;
  onStartChat: (conversation: ConversationItem) => void;
}

export const UserProfileScreen: React.FC<UserProfileScreenProps> = ({
  userId,
  username,
  initialUser,
  onBack,
  onStartChat,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { user: currentUser, updateCurrentUser, e2eeKeyPair } = useAuth();
  const { startCall } = useCall();
  const {
    checkConnectionStatus,
    sendFriendRequest,
    respondFriendRequest,
    unfriend,
  } = useConnection();

  const [user, setUser] = useState<User | null>(initialUser || null);
  const [connStatus, setConnStatus] = useState<ConnectionStatusResponse | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(!initialUser);
  const [isRefreshing, setIsRefreshing] = useState<boolean>(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [isStartingChat, setIsStartingChat] = useState<boolean>(false);
  const [isConnActionLoading, setIsConnActionLoading] = useState<boolean>(false);
  const [showEditModal, setShowEditModal] = useState<boolean>(false);
  const [editModalSection, setEditModalSection] = useState<EditProfileSection>('main');
  const [showUnfriendConfirm, setShowUnfriendConfirm] = useState<boolean>(false);
  const [showBlockConfirm, setShowBlockConfirm] = useState<boolean>(false);
  const [showReport, setShowReport] = useState<boolean>(false);
  const [peerPublicKey, setPeerPublicKey] = useState<string | null>(null);
  const [safetyNumber, setSafetyNumber] = useState<string>('');
  const [isSafetyVerified, setIsSafetyVerified] = useState<boolean>(false);
  const [showSafetyModal, setShowSafetyModal] = useState<boolean>(false);
  const [copiedUsername, setCopiedUsername] = useState<boolean>(false);
  const [noticeModal, setNoticeModal] = useState<{
    visible: boolean;
    mode: 'chat' | 'call' | 'general';
    title?: string;
    description?: string;
    connectionStatus?: ConnectionStatus;
  }>({
    visible: false,
    mode: 'chat',
  });

  const targetIdentifier = userId || username || initialUser?.id || initialUser?.username || '';
  const isSelf = Boolean(currentUser && user && currentUser.id === user.id);
  const isPrivate = Boolean(user?.is_private_account || connStatus?.is_private_account);

  const fetchProfile = useCallback(async (isRefresh = false) => {
    if (!targetIdentifier) return;
    if (isRefresh) {
      setIsRefreshing(true);
    } else if (!user) {
      setIsLoading(true);
    }
    setErrorMessage(null);

    try {
      const data = await getUserProfile(targetIdentifier);
      setUser(data);
      if (isSelf && updateCurrentUser) {
        updateCurrentUser(data);
      } else if (!isSelf && data?.id) {
        try {
          const status = await checkConnectionStatus(data.id);
          setConnStatus(status);
        } catch (err) {
          console.warn('[UserProfileScreen] Failed to fetch connection status:', err);
        }
      }
    } catch (err: any) {
      console.warn('[UserProfileScreen] Failed to fetch profile:', err);
      if (!user) {
        setErrorMessage(err?.message || 'Gagal memuat profil pengguna.');
      }
    } finally {
      setIsLoading(false);
      setIsRefreshing(false);
    }
  }, [targetIdentifier, user, isSelf, updateCurrentUser, checkConnectionStatus]);

  useEffect(() => {
    fetchProfile();
  }, [targetIdentifier]);

  // Nomor Keamanan E2EE: hanya untuk profil orang lain, setelah kunci publik kedua pihak tersedia.
  const myPublicKeyJWK = e2eeKeyPair?.publicKeyJWK;
  useEffect(() => {
    if (isSelf || !user?.id || !myPublicKeyJWK) return;
    let mounted = true;
    (async () => {
      try {
        const key = user.public_key || (await getUserPublicKey(user.id));
        if (!key) return;
        const num = await generateSafetyNumber(myPublicKeyJWK, key);
        const verified = await isContactSafetyVerified(user.id, num);
        if (mounted) {
          setPeerPublicKey(key);
          setSafetyNumber(num);
          setIsSafetyVerified(verified);
        }
      } catch (err) {
        console.warn('[UserProfileScreen] Failed to calculate safety number:', err);
      }
    })();
    return () => {
      mounted = false;
    };
  }, [isSelf, user?.id, user?.public_key, myPublicKeyJWK]);

  const handleOpenLink = useCallback(async (url?: string) => {
    if (!url) return;
    const cleanUrl = url.startsWith('http://') || url.startsWith('https://')
      ? url
      : `https://${url}`;
    try {
      const supported = await Linking.canOpenURL(cleanUrl);
      if (supported) {
        await Linking.openURL(cleanUrl);
      } else {
        setNoticeModal({
          visible: true,
          mode: 'general',
          title: 'Tautan Tidak Didukung',
          description: `Tidak dapat membuka: ${cleanUrl}`,
          connectionStatus: 'none',
        });
      }
    } catch {
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Gagal Membuka Tautan',
        description: 'Periksa kembali tautan yang dituju.',
        connectionStatus: 'none',
      });
    }
  }, []);

  const handleSendFriendRequest = useCallback(async () => {
    if (!user) return;
    setIsConnActionLoading(true);
    try {
      const res = await sendFriendRequest(user.id);
      if (res.status === 'accepted') {
        setConnStatus({
          status: 'accepted',
          direction: '',
          connection_id: res.id,
          is_private_account: isPrivate,
          can_message: true,
          can_call: true,
        });
        setNoticeModal({
          visible: true,
          mode: 'general',
          title: 'Terhubung!',
          description: `Kamu dan ${user.display_name} sekarang telah berteman. Kamu dapat mulai mengirim pesan dan melakukan panggilan.`,
          connectionStatus: 'accepted',
        });
      } else {
        setConnStatus({
          status: 'pending',
          direction: 'outgoing',
          connection_id: res.id,
          is_private_account: isPrivate,
          can_message: false,
          can_call: false,
        });
        setNoticeModal({
          visible: true,
          mode: 'general',
          title: 'Permintaan Terkirim',
          description: `Permintaan pertemanan telah dikirim ke ${user.display_name}. Kamu dapat mengobrol setelah permintaan diterima.`,
          connectionStatus: 'pending',
        });
      }
    } catch (err: any) {
      const msg = err?.detail || err?.title || err?.message || 'Terjadi kesalahan sistem saat mengirim permintaan.';
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Gagal Mengirim Permintaan',
        description: msg,
        connectionStatus: connStatus?.status || 'none',
      });
    } finally {
      setIsConnActionLoading(false);
    }
  }, [user, isPrivate, connStatus, sendFriendRequest]);

  const handleAcceptRequest = useCallback(async () => {
    if (!connStatus?.connection_id) return;
    setIsConnActionLoading(true);
    try {
      await respondFriendRequest(connStatus.connection_id, 'accept');
      setConnStatus({
        status: 'accepted',
        direction: '',
        connection_id: connStatus.connection_id,
        is_private_account: isPrivate,
        can_message: true,
        can_call: true,
      });
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Permintaan Diterima',
        description: `Kamu dan ${user?.display_name || 'pengguna'} sekarang telah berteman.`,
        connectionStatus: 'accepted',
      });
    } catch (err: any) {
      const msg = err?.detail || err?.title || err?.message || 'Gagal menerima permintaan.';
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Gagal Menerima Permintaan',
        description: msg,
        connectionStatus: connStatus?.status || 'none',
      });
    } finally {
      setIsConnActionLoading(false);
    }
  }, [connStatus, user, isPrivate, respondFriendRequest]);

  const handleDeclineRequest = useCallback(async () => {
    if (!connStatus?.connection_id) return;
    setIsConnActionLoading(true);
    try {
      await respondFriendRequest(connStatus.connection_id, 'decline');
      setConnStatus({
        status: 'none',
        direction: '',
        is_private_account: isPrivate,
        can_message: !isPrivate,
        can_call: !isPrivate,
      });
    } catch (err: any) {
      const msg = err?.detail || err?.title || err?.message || 'Gagal menolak permintaan.';
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Gagal Menolak',
        description: msg,
        connectionStatus: connStatus?.status || 'none',
      });
    } finally {
      setIsConnActionLoading(false);
    }
  }, [connStatus, isPrivate, respondFriendRequest]);

  const isBlockedByMe = Boolean(connStatus?.blocked_by_me);

  const confirmBlockToggle = useCallback(async () => {
    if (!user) return;
    setIsConnActionLoading(true);
    try {
      if (isBlockedByMe) {
        await connectionsApi.unblockUser(user.id);
        setConnStatus({ status: 'none', direction: '', is_private_account: isPrivate, can_message: !isPrivate, can_call: !isPrivate });
      } else {
        await connectionsApi.blockUser(user.id);
        setConnStatus({
          status: 'blocked',
          direction: '',
          is_private_account: isPrivate,
          can_message: false,
          can_call: false,
          blocked_by_me: true,
        });
      }
      setShowBlockConfirm(false);
    } catch (err: any) {
      setShowBlockConfirm(false);
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: isBlockedByMe ? 'Gagal Membuka Blokir' : 'Gagal Memblokir',
        description: err?.detail || err?.title || err?.message || 'Coba lagi beberapa saat.',
        connectionStatus: connStatus?.status || 'none',
      });
    } finally {
      setIsConnActionLoading(false);
    }
  }, [user, isBlockedByMe, isPrivate, connStatus?.status]);

  const handleUnfriendUser = useCallback(() => {
    if (!user) return;
    setShowUnfriendConfirm(true);
  }, [user]);

  const confirmUnfriend = useCallback(async () => {
    if (!user) return;
    setIsConnActionLoading(true);
    try {
      await unfriend(user.id);
      setShowUnfriendConfirm(false);
      setConnStatus({
        status: 'none',
        direction: '',
        is_private_account: isPrivate,
        can_message: !isPrivate,
        can_call: !isPrivate,
      });
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Pertemanan Dihapus',
        description: `${user.display_name} telah dihapus dari daftar teman kamu.`,
        connectionStatus: 'none',
      });
    } catch (err: any) {
      const msg = err?.detail || err?.title || err?.message || 'Gagal menghapus pertemanan.';
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: 'Gagal Menghapus Pertemanan',
        description: msg,
        connectionStatus: connStatus?.status || 'accepted',
      });
    } finally {
      setIsConnActionLoading(false);
    }
  }, [user, isPrivate, connStatus, unfriend]);

  const handleShareProfile = useCallback(async () => {
    if (!user?.username) return;
    try {
      const shareUrl = APP_LINK_CONFIG.getProfileShareUrl(user.username);
      const isMine = Boolean(isSelf);
      await Share.share({
        message: `Kontak WuzzChat: ${user.display_name} (@${user.username})\n${shareUrl}`,
        title: isMine ? 'Bagikan Profil Saya' : `Bagikan Kontak ${user.display_name}`,
      });
    } catch (err) {
      console.warn('[UserProfileScreen] Failed to share profile:', err);
    }
  }, [user, isSelf]);

  const handleSendMessage = useCallback(async () => {
    if (!user) return;
    if (isSelf) {
      setShowEditModal(true);
      return;
    }

    if (connStatus?.status === 'blocked') {
      setNoticeModal({
        visible: true,
        mode: 'general',
        title: connStatus.blocked_by_me ? 'Pengguna Diblokir' : 'Tidak Dapat Mengirim Pesan',
        description: connStatus.blocked_by_me
          ? `Buka blokir ${user.display_name} terlebih dahulu untuk mengirim pesan.`
          : `Kamu tidak dapat mengirim pesan ke ${user.display_name}.`,
        connectionStatus: 'blocked',
      });
      return;
    }

    // Check private account requirement
    if (isPrivate && connStatus?.status !== 'accepted') {
      setNoticeModal({
        visible: true,
        mode: 'chat',
        title: 'Akun Bersifat Privat',
        description: `${user.display_name} mengaktifkan mode akun privat. Pesan langsung hanya dapat dikirim setelah kalian saling terhubung sebagai teman.`,
        connectionStatus: connStatus?.status || 'none',
      });
      return;
    }

    // Check privacy settings
    const dmPolicy = user.metadata?.privacy?.allow_direct_messages;
    if (dmPolicy === 'friends' && connStatus?.status !== 'accepted') {
      setNoticeModal({
        visible: true,
        mode: 'chat',
        title: 'Pesan Dibatasi',
        description: `${user.display_name} hanya menerima pesan langsung dari pengguna yang terhubung sebagai teman.`,
        connectionStatus: connStatus?.status || 'none',
      });
      return;
    }

    setIsStartingChat(true);
    try {
      const res = await startDirectChat(user.id);
      const conv: ConversationItem = {
        id: res.room_id,
        room_id: res.room_id,
        type: 'direct',
        title: user.display_name,
        peer_id: user.id,
        peer_nickname: user.display_name,
        peer_avatar_url: user.avatar_url,
        peer_is_verified: user.is_verified,
        peer_public_key: user.public_key,
      } as ConversationItem;

      onStartChat(conv);
    } catch (err: any) {
      console.warn('[UserProfileScreen] Failed to start direct chat:', err);
      const isForbidden = err?.status === 403;
      const errorMsg = err?.detail || err?.title || err?.message || 'Tidak dapat memulai percakapan saat ini.';

      if (isForbidden || errorMsg.toLowerCase().includes('privat') || errorMsg.toLowerCase().includes('berteman')) {
        setNoticeModal({
          visible: true,
          mode: 'chat',
          title: 'Akun Bersifat Privat',
          description: errorMsg,
          connectionStatus: connStatus?.status || 'none',
        });
      } else {
        setNoticeModal({
          visible: true,
          mode: 'general',
          title: 'Gagal Memulai Obrolan',
          description: errorMsg,
          connectionStatus: connStatus?.status || 'none',
        });
      }
    } finally {
      setIsStartingChat(false);
    }
  }, [user, isSelf, isPrivate, connStatus, onStartChat]);

  const handleStartCall = useCallback(async () => {
    if (!user) return;
    if (isSelf) return;

    // Check private account requirement
    if (isPrivate && connStatus?.status !== 'accepted') {
      setNoticeModal({
        visible: true,
        mode: 'call',
        title: 'Panggilan Dibatasi',
        description: `${user.display_name} menggunakan akun privat. Hanya teman terhubung yang dapat melakukan panggilan suara atau video.`,
        connectionStatus: connStatus?.status || 'none',
      });
      return;
    }

    // Check call policy
    const callPolicy = user.metadata?.privacy?.allow_calls;
    if (callPolicy === 'friends' && connStatus?.status !== 'accepted') {
      setNoticeModal({
        visible: true,
        mode: 'call',
        title: 'Panggilan Dibatasi',
        description: `${user.display_name} hanya menerima panggilan dari teman terhubung.`,
        connectionStatus: connStatus?.status || 'none',
      });
      return;
    }

    try {
      const res = await startDirectChat(user.id);
      startCall(res.room_id, user.id, user.display_name, user.avatar_url);
    } catch (err: any) {
      console.warn('[UserProfileScreen] Failed to initiate call:', err);
      const isForbidden = err?.status === 403;
      const errorMsg = err?.detail || err?.title || err?.message || 'Tidak dapat menghubungi pengguna saat ini.';

      if (isForbidden || errorMsg.toLowerCase().includes('privat') || errorMsg.toLowerCase().includes('berteman')) {
        setNoticeModal({
          visible: true,
          mode: 'call',
          title: 'Panggilan Dibatasi',
          description: errorMsg,
          connectionStatus: connStatus?.status || 'none',
        });
      } else {
        setNoticeModal({
          visible: true,
          mode: 'general',
          title: 'Panggilan Gagal',
          description: errorMsg,
          connectionStatus: connStatus?.status || 'none',
        });
      }
    }
  }, [user, isSelf, isPrivate, connStatus, startCall]);

  const metadata = user?.metadata || {};
  const socialLinks = metadata.social_links || {};
  const bio = user?.bio || metadata.bio || user?.status_message || '';
  const role = user?.role || metadata.role || '';
  const location = metadata.location || '';
  const website = metadata.website || '';

  const hasSocialLinks = Boolean(
    socialLinks.instagram ||
    socialLinks.youtube ||
    socialLinks.linkedin ||
    socialLinks.tiktok
  );

  const handleCopyUsername = useCallback(async () => {
    if (!user?.username) return;
    try {
      await Clipboard.setStringAsync(`@${user.username}`);
      setCopiedUsername(true);
      setTimeout(() => setCopiedUsername(false), 1800);
    } catch {
      // Abaikan bila clipboard gagal
    }
  }, [user?.username]);

  const canVerifySafety = Boolean(!isSelf && user && peerPublicKey && safetyNumber);
  const showFullActions = !isPrivate || connStatus?.status === 'accepted';
  const friendTileMeta = (() => {
    if (connStatus?.status === 'accepted') {
      return { icon: 'checkCircle' as const, label: 'Teman', onPress: handleUnfriendUser };
    }
    if (connStatus?.status === 'pending' && connStatus?.direction === 'outgoing') {
      return { icon: 'clock' as const, label: 'Menunggu', onPress: undefined };
    }
    if (connStatus?.status === 'pending' && connStatus?.direction === 'incoming') {
      return { icon: 'check' as const, label: 'Terima', onPress: handleAcceptRequest };
    }
    return { icon: 'userPlus' as const, label: 'Teman', onPress: handleSendFriendRequest };
  })();

  const hasExtraInfo = Boolean(location || website);
  const infoItemsCount =
    (user?.username ? 1 : 0) + (bio ? 1 : 0) + (location ? 1 : 0) + (website ? 1 : 0);

  return (
    <SafeAreaView style={styles.safeArea} edges={['top', 'left', 'right']}>
      {/* Latar atmosfer halus ala Telegram modern */}
      <ProfileHeroBackdrop height={300} />

      {/* Top Bar transparan ala Telegram modern */}
      <View style={styles.topBar}>
        <TouchableOpacity
          onPress={onBack}
          style={styles.topIconBtn}
          activeOpacity={0.7}
          hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
          accessibilityRole="button"
          accessibilityLabel="Kembali"
        >
          <Icon name="back" size={24} color={colors.textPrimary} />
        </TouchableOpacity>
        <View style={styles.topBarSpacer} />
        <View style={styles.topRightSlot}>
          {isSelf ? (
            <TouchableOpacity
              onPress={() => {
                setEditModalSection('main');
                setShowEditModal(true);
              }}
              style={styles.topTextBtn}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Edit Profil"
            >
              <Text style={styles.topEditText}>Edit</Text>
            </TouchableOpacity>
          ) : user ? (
            <TouchableOpacity
              onPress={handleShareProfile}
              style={styles.topIconBtn}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Bagikan Profil"
            >
              <Icon name="qr" size={20} color={colors.textPrimary} />
            </TouchableOpacity>
          ) : (
            <View style={styles.topIconBtn} />
          )}
        </View>
      </View>

      {/* Main Content */}
      {isLoading ? (
        <View style={styles.loadingContainer}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
          <Text style={styles.loadingText}>Memuat profil...</Text>
        </View>
      ) : errorMessage && !user ? (
        <View style={styles.errorContainer}>
          <Icon name="alert" size={38} color={colors.colorWarning} />
          <Text style={styles.errorText}>{errorMessage}</Text>
          <TouchableOpacity
            style={styles.retryButton}
            onPress={() => fetchProfile(false)}
            activeOpacity={0.8}
          >
            <Text style={styles.retryButtonText}>Coba Lagi</Text>
          </TouchableOpacity>
        </View>
      ) : user ? (
        <ScrollView
          style={styles.scrollView}
          contentContainerStyle={[
            styles.modernScrollContent,
            { paddingBottom: Math.max(insets.bottom + 28, 36) },
          ]}
          refreshControl={
            <RefreshControl
              refreshing={isRefreshing}
              onRefresh={() => fetchProfile(true)}
              tintColor={colors.accentPrimary}
            />
          }
          showsVerticalScrollIndicator={false}
        >
          {/* Hero Identity Header (tanpa kotak border berat) */}
          <View style={styles.modernHero}>
            <View style={styles.modernAvatarRing}>
              <Avatar
                name={user.display_name || user.username}
                avatarUrl={user.avatar_url}
                size={96}
                shape="circle"
                isOnline={isSelf}
              />
            </View>

            <View style={styles.nameRow}>
              <Text style={styles.modernDisplayName} numberOfLines={1}>
                {user.display_name || user.username}
              </Text>
              {user.is_verified ? (
                <View style={styles.badgeWrapper}>
                  <VerifiedBadge size={20} />
                </View>
              ) : null}
            </View>

            {role ? (
              <Text style={styles.modernSubtitle} numberOfLines={1}>
                {role}
              </Text>
            ) : !isPrivate || isSelf ? (
              <Text style={styles.modernSubtitleMuted}>@{user.username}</Text>
            ) : null}

            {isPrivate && !isSelf ? (
              <View style={styles.privateStatusPill}>
                <Icon name="lock" size={13} color={colors.accentPrimary} />
                <Text style={styles.privateStatusPillText}>Akun Privat</Text>
              </View>
            ) : null}
          </View>

          {/* Baris Quick-Action Tiles langsung di bawah nama */}
          {isSelf ? (
            <QuickActionBar style={styles.modernActionBar}>
              <QuickActionTile
                icon="edit"
                label="Edit Profil"
                variant="primary"
                onPress={() => {
                  setEditModalSection('main');
                  setShowEditModal(true);
                }}
              />
              <QuickActionTile
                icon="share"
                label="Bagikan"
                onPress={handleShareProfile}
              />
              <QuickActionTile
                icon="lock"
                label="Privasi"
                onPress={() => {
                  setEditModalSection('privacy');
                  setShowEditModal(true);
                }}
              />
            </QuickActionBar>
          ) : showFullActions ? (
            <QuickActionBar style={styles.modernActionBar}>
              <QuickActionTile
                icon="chat"
                label="Pesan"
                variant="primary"
                onPress={handleSendMessage}
                isLoading={isStartingChat}
              />
              <QuickActionTile icon="call" label="Telepon" onPress={handleStartCall} />
              <QuickActionTile
                icon={friendTileMeta.icon}
                label={friendTileMeta.label}
                onPress={friendTileMeta.onPress}
                disabled={!friendTileMeta.onPress}
                isLoading={isConnActionLoading}
              />
              <QuickActionTile icon="share" label="Bagikan" onPress={handleShareProfile} />
            </QuickActionBar>
          ) : (
            <View style={styles.privateHeroWrap}>
              <View style={styles.modernPrivateBanner}>
                <Icon name="lock" size={16} color={colors.accentPrimary} />
                <Text style={styles.modernPrivateBannerText}>
                  Akun ini privat. Pesan dan panggilan hanya terbuka untuk teman terhubung.
                </Text>
              </View>
              <QuickActionBar style={styles.modernActionBar}>
                {connStatus?.status === 'pending' && connStatus?.direction === 'incoming' ? (
                  <>
                    <QuickActionTile
                      icon="check"
                      label="Terima"
                      variant="primary"
                      onPress={handleAcceptRequest}
                      isLoading={isConnActionLoading}
                    />
                    <QuickActionTile
                      icon="close"
                      label="Tolak"
                      variant="danger"
                      onPress={handleDeclineRequest}
                      isLoading={isConnActionLoading}
                    />
                  </>
                ) : (
                  <QuickActionTile
                    icon={friendTileMeta.icon}
                    label={connStatus?.status === 'pending' ? 'Menunggu' : 'Tambah Teman'}
                    variant={connStatus?.status === 'pending' ? 'default' : 'primary'}
                    onPress={friendTileMeta.onPress}
                    disabled={!friendTileMeta.onPress}
                    isLoading={isConnActionLoading}
                  />
                )}
                <QuickActionTile icon="share" label="Bagikan" onPress={handleShareProfile} />
              </QuickActionBar>
            </View>
          )}

          {/* Kartu Info Akun (Inset Grouped ala Telegram, nilai di atas & label halus di bawah) */}
          {infoItemsCount > 0 ? (
            <GroupedSection>
              {user.username ? (
                <GroupedRow
                  title={`@${user.username}`}
                  subtitle="Username"
                  value={copiedUsername ? 'Disalin' : undefined}
                  valueColor={colors.accentPrimary}
                  rightElement={
                    !copiedUsername ? (
                      <Icon name="copy" size={17} color={colors.accentPrimary} />
                    ) : undefined
                  }
                  showChevron={false}
                  onPress={handleCopyUsername}
                  isLast={!bio && !hasExtraInfo}
                />
              ) : null}

              {bio ? (
                <GroupedRow title={bio} subtitle="Bio" showChevron={false} isLast={!hasExtraInfo} />
              ) : null}

              {location ? (
                <GroupedRow
                  title={location}
                  subtitle="Lokasi"
                  showChevron={false}
                  isLast={!website}
                />
              ) : null}

              {website ? (
                <GroupedRow
                  title={website}
                  subtitle="Website"
                  onPress={() => handleOpenLink(website)}
                  isLast
                />
              ) : null}
            </GroupedSection>
          ) : null}

          {/* Kartu Tautan Sosial — Chip Ringkas Interaktif */}
          {hasSocialLinks ? (
            <GroupedSection title="TAUTAN SOSIAL">
              <View style={styles.socialChipsWrap}>
                {[
                  socialLinks.instagram
                    ? {
                        key: 'ig',
                        icon: 'instagram' as const,
                        iconColor: colors.colorPurple,
                        iconBg: colors.tintPurple10,
                        label: socialLinks.instagram,
                        url: socialLinks.instagram.startsWith('http')
                          ? socialLinks.instagram
                          : `https://instagram.com/${socialLinks.instagram.replace(/^@/, '')}`,
                      }
                    : null,
                  socialLinks.youtube
                    ? {
                        key: 'yt',
                        icon: 'youtube' as const,
                        iconColor: colors.colorErrorText,
                        iconBg: colors.tintError10,
                        label: socialLinks.youtube,
                        url: socialLinks.youtube.startsWith('http')
                          ? socialLinks.youtube
                          : `https://youtube.com/@${socialLinks.youtube.replace(/^@/, '')}`,
                      }
                    : null,
                  socialLinks.linkedin
                    ? {
                        key: 'li',
                        icon: 'linkedin' as const,
                        iconColor: colors.accentPrimary,
                        iconBg: colors.tintAccent10,
                        label: socialLinks.linkedin,
                        url: socialLinks.linkedin.startsWith('http')
                          ? socialLinks.linkedin
                          : `https://linkedin.com/in/${socialLinks.linkedin}`,
                      }
                    : null,
                  socialLinks.tiktok
                    ? {
                        key: 'tt',
                        icon: 'tiktok' as const,
                        iconColor: colors.textPrimary,
                        iconBg: colors.bgSurface,
                        label: socialLinks.tiktok,
                        url: socialLinks.tiktok.startsWith('http')
                          ? socialLinks.tiktok
                          : `https://tiktok.com/@${socialLinks.tiktok.replace(/^@/, '')}`,
                      }
                    : null,
                ]
                  .filter((x): x is NonNullable<typeof x> => Boolean(x))
                  .map((s) => (
                    <TouchableOpacity
                      key={s.key}
                      style={styles.socialChip}
                      onPress={() => handleOpenLink(s.url)}
                      activeOpacity={0.75}
                      accessibilityRole="button"
                      accessibilityLabel={`Buka ${s.label}`}
                    >
                      <View style={[styles.socialChipIcon, { backgroundColor: s.iconBg }]}>
                        <Icon name={s.icon} size={15} color={s.iconColor} />
                      </View>
                      <Text style={styles.socialChipText} numberOfLines={1}>
                        {s.label}
                      </Text>
                    </TouchableOpacity>
                  ))}
              </View>
            </GroupedSection>
          ) : null}

          {/* Kartu Keamanan & Enkripsi End-to-End */}
          <GroupedSection>
            <GroupedRow
              icon="shield"
              iconColor={colors.colorOnline}
              iconBg={colors.tintSuccess10}
              title="Enkripsi End-to-End"
              subtitle={
                canVerifySafety
                  ? 'Ketuk untuk memverifikasi Nomor Keamanan perangkat.'
                  : 'Pesan dan panggilan diamankan dengan enkripsi E2EE.'
              }
              value={
                canVerifySafety
                  ? isSafetyVerified
                    ? 'Terverifikasi'
                    : 'Verifikasi'
                  : undefined
              }
              valueColor={isSafetyVerified ? colors.colorOnline : colors.accentPrimary}
              onPress={canVerifySafety ? () => setShowSafetyModal(true) : undefined}
              showChevron={canVerifySafety}
              isLast
            />
          </GroupedSection>

          {/* Aksi Destruktif Lembut di Bawah (hanya profil orang lain) */}
          {!isSelf && user ? (
            <GroupedSection>
              <GroupedRow
                icon="ban"
                title={
                  isBlockedByMe
                    ? `Buka Blokir ${user.display_name || user.username}`
                    : `Blokir ${user.display_name || user.username}`
                }
                destructive={!isBlockedByMe}
                showChevron={false}
                onPress={() => setShowBlockConfirm(true)}
              />
              <GroupedRow
                icon="alert"
                title="Laporkan Pengguna"
                destructive
                showChevron={false}
                onPress={() => setShowReport(true)}
                isLast
              />
            </GroupedSection>
          ) : null}
        </ScrollView>
      ) : null}

      {!isSelf && user && currentUser && peerPublicKey && e2eeKeyPair?.publicKeyJWK ? (
        <SafetyNumberModal
          visible={showSafetyModal}
          onClose={() => setShowSafetyModal(false)}
          currentUserId={currentUser.id}
          peerId={user.id}
          peerNickname={user.display_name || user.username}
          peerPublicKeyJWK={peerPublicKey}
          myPublicKeyJWK={e2eeKeyPair.publicKeyJWK}
          onVerificationChanged={setIsSafetyVerified}
        />
      ) : null}

      {/* Edit Profile Modal for Self Profile */}
      {isSelf && currentUser && (
        <EditProfileModal
          visible={showEditModal}
          onClose={() => setShowEditModal(false)}
          initialSection={editModalSection}
          currentDisplayName={currentUser.display_name}
          currentUsername={currentUser.username}
          currentAvatarUrl={currentUser.avatar_url}
          currentBio={user?.bio || currentUser.bio}
          currentRole={user?.role || currentUser.role}
          currentIsPrivateAccount={user?.is_private_account || currentUser.is_private_account}
          currentMetadata={user?.metadata || currentUser.metadata}
          onProfileUpdated={(updatedUser) => {
            setUser(updatedUser);
            if (updateCurrentUser) {
              updateCurrentUser(updatedUser);
            }
          }}
        />
      )}

      {/* Private Account Notice Modal */}
      <PrivateAccountNoticeModal
        visible={noticeModal.visible}
        onClose={() => setNoticeModal((prev) => ({ ...prev, visible: false }))}
        targetUser={
          user
            ? {
                id: user.id,
                display_name: user.display_name,
                username: user.username,
                avatar_url: user.avatar_url,
              }
            : null
        }
        mode={noticeModal.mode}
        title={noticeModal.title}
        description={noticeModal.description}
        connectionStatus={noticeModal.connectionStatus || connStatus?.status || 'none'}
        isAddingFriend={isConnActionLoading}
        onAddFriend={handleSendFriendRequest}
      />

      <ActionConfirmModal
        visible={showBlockConfirm}
        onClose={() => setShowBlockConfirm(false)}
        onConfirm={confirmBlockToggle}
        title={isBlockedByMe ? 'Buka Blokir' : 'Blokir Pengguna'}
        description={
          isBlockedByMe
            ? `${user?.display_name || 'Pengguna ini'} akan bisa mengirim pesan dan permintaan pertemanan lagi.`
            : `${user?.display_name || 'Pengguna ini'} tidak akan bisa mengirim pesan atau permintaan pertemanan kepadamu, dan pertemanan kalian diputus.`
        }
        confirmTitle={isBlockedByMe ? 'Buka Blokir' : 'Blokir'}
        confirmVariant={isBlockedByMe ? 'primary' : 'danger'}
        isLoading={isConnActionLoading}
        icon="🚫"
        iconBgVariant="danger"
      />

      <ReportModal
        visible={showReport}
        target={user ? { type: 'user', id: user.id, userId: user.id, label: user.display_name || 'pengguna' } : null}
        onClose={() => setShowReport(false)}
      />

      {/* Unfriend Confirmation Modal */}
      <ActionConfirmModal
        visible={showUnfriendConfirm}
        onClose={() => setShowUnfriendConfirm(false)}
        onConfirm={confirmUnfriend}
        title="Hapus Pertemanan"
        description={`Apakah kamu yakin ingin menghapus ${user?.display_name || 'pengguna ini'} dari daftar teman kamu?`}
        confirmTitle="Hapus Teman"
        cancelTitle="Batal"
        confirmVariant="danger"
        isLoading={isConnActionLoading}
        icon="👤❌"
        iconBgVariant="danger"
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
  navBar: {
    height: 56,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.md,
    backgroundColor: colors.bgSurface,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderSubtle,
  },
  backButton: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radius.full,
  },
  navTitle: {
    fontSize: 18,
    fontWeight: '600',
    color: colors.textPrimary,
    flex: 1,
    textAlign: 'center',
  },
  navRightSlot: {
    minWidth: 40,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'flex-end',
    gap: spacing.xs,
  },
  shareHeaderBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.md,
    backgroundColor: colors.tintAccent10,
    alignItems: 'center',
    justifyContent: 'center',
  },
  shareHeaderBtnText: {
    fontSize: 16,
  },
  editHeaderBtn: {
    paddingVertical: spacing.xs,
    paddingHorizontal: spacing.sm,
    borderRadius: radius.md,
    backgroundColor: colors.tintAccent10,
  },
  editHeaderBtnText: {
    fontSize: 14,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  loadingContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.md,
  },
  loadingText: {
    fontSize: 15,
    color: colors.textSecondary,
  },
  errorContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xl,
    gap: spacing.md,
  },
  errorEmoji: {
    fontSize: 48,
  },
  errorText: {
    fontSize: 15,
    color: colors.textSecondary,
    textAlign: 'center',
  },
  retryButton: {
    backgroundColor: colors.accentFill,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.lg,
    borderRadius: radius.full,
  },
  retryButtonText: {
    color: colors.textOnAccent,
    fontSize: 15,
    fontWeight: '600',
  },
  scrollView: {
    flex: 1,
  },
  scrollContent: {
    padding: spacing.md,
    gap: spacing.md,
  },
  heroCard: {
    backgroundColor: colors.bgSurface,
    borderRadius: radius.xl,
    padding: spacing.lg,
    alignItems: 'center',
    ...shadows.card,
  },
  avatarWrapper: {
    marginBottom: spacing.md,
  },
  nameRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
  },
  displayName: {
    fontSize: 22,
    fontWeight: '700',
    color: colors.textPrimary,
    textAlign: 'center',
  },
  badgeWrapper: {
    marginTop: 2,
  },
  usernameText: {
    fontSize: 15,
    color: colors.textMuted,
    marginTop: 2,
  },
  roleBadge: {
    backgroundColor: colors.tintAccent10,
    paddingHorizontal: spacing.md,
    paddingVertical: 4,
    borderRadius: radius.full,
    marginTop: spacing.sm,
    borderWidth: 1,
    borderColor: `${colors.accentPrimary}30`,
  },
  roleText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  actionsRow: {
    flexDirection: 'row',
    alignItems: 'center',
    width: '100%',
    gap: spacing.sm,
    marginTop: spacing.lg,
  },
  primaryActionBtn: {
    backgroundColor: colors.accentFill,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    height: 44,
    borderRadius: radius.full,
    gap: spacing.xs,
  },
  primaryActionText: {
    color: '#FFFFFF',
    fontSize: 15,
    fontWeight: '600',
  },
  privateProfileActionsContainer: {
    width: '100%',
    marginTop: spacing.md,
  },
  privateNoticeCard: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.tintWarning10,
    borderWidth: 1,
    borderColor: `${colors.colorWarning}40`,
    borderRadius: radius.md,
    padding: spacing.sm,
    gap: spacing.xs,
  },
  privateNoticeIcon: {
    fontSize: 16,
  },
  privateNoticeText: {
    ...typography.caption,
    color: colors.colorWarning,
    flex: 1,
    lineHeight: 16,
  },
  pendingActionBtn: {
    backgroundColor: colors.bgElevated,
    height: 44,
    borderRadius: radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  pendingActionText: {
    ...typography.bodySecondary,
    color: colors.textSecondary,
    fontWeight: '600',
  },
  connectionStatusPillRow: {
    flexDirection: 'row',
    justifyContent: 'center',
    marginTop: spacing.sm,
  },
  friendStatusPill: {
    backgroundColor: colors.tintAccent10,
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
    borderRadius: radius.full,
    borderWidth: 1,
    borderColor: `${colors.accentPrimary}30`,
  },
  friendStatusPillText: {
    ...typography.caption,
    color: colors.accentPrimary,
    fontWeight: '600',
  },
  pendingStatusPill: {
    backgroundColor: colors.bgElevated,
    paddingHorizontal: spacing.md,
    paddingVertical: 5,
    borderRadius: radius.full,
  },
  pendingStatusPillText: {
    ...typography.caption,
    color: colors.textSecondary,
  },
  incomingRequestPromptRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
  },
  incomingRequestPromptText: {
    ...typography.caption,
    color: colors.textSecondary,
  },
  miniAcceptBtn: {
    backgroundColor: colors.accentFill,
    paddingHorizontal: spacing.sm,
    paddingVertical: 3,
    borderRadius: radius.sm,
  },
  miniBtnText: {
    color: '#FFFFFF',
    fontSize: 11,
    fontWeight: '700',
  },
  addFriendMiniBtn: {
    paddingHorizontal: spacing.md,
    paddingVertical: 4,
    borderRadius: radius.full,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
    backgroundColor: colors.bgCard,
  },
  addFriendMiniBtnText: {
    ...typography.caption,
    color: colors.textSecondary,
    fontWeight: '600',
  },
  secondaryActionBtn: {
    backgroundColor: colors.bgElevated,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    height: 44,
    paddingHorizontal: spacing.lg,
    borderRadius: radius.full,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
    gap: spacing.xs,
  },
  safetyActionsRow: {
    flexDirection: 'row',
    justifyContent: 'center',
    gap: spacing.xxl,
    paddingVertical: spacing.sm,
  },
  safetyActionText: {
    ...typography.caption,
    color: colors.colorError,
    fontWeight: '600',
  },
  secondaryActionText: {
    color: colors.textPrimary,
    fontSize: 15,
    fontWeight: '600',
  },
  actionIcon: {
    fontSize: 16,
  },
  sectionCard: {
    backgroundColor: colors.bgSurface,
    borderRadius: radius.xl,
    padding: spacing.lg,
    ...shadows.card,
  },
  sectionTitle: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.textSecondary,
    textTransform: 'uppercase',
    letterSpacing: 0.8,
    marginBottom: spacing.sm,
  },
  bioText: {
    fontSize: 15,
    color: colors.textPrimary,
    lineHeight: 22,
  },
  infoRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: spacing.sm,
    gap: spacing.md,
  },
  clickableRow: {
    paddingVertical: spacing.sm,
  },
  infoRowIcon: {
    fontSize: 20,
    width: 28,
    textAlign: 'center',
  },
  infoRowContent: {
    flex: 1,
  },
  infoLabel: {
    fontSize: 12,
    color: colors.textMuted,
  },
  infoValue: {
    fontSize: 15,
    color: colors.textPrimary,
    fontWeight: '500',
    marginTop: 2,
  },
  linkText: {
    color: colors.accentPrimary,
    textDecorationLine: 'underline',
  },
  chevron: {
    fontSize: 16,
    color: colors.textMuted,
    fontWeight: '700',
  },
  socialRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: spacing.sm,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderSubtle,
  },
  socialIconBox: {
    width: 36,
    height: 36,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: spacing.md,
  },
  socialIconEmoji: {
    fontSize: 18,
  },
  socialInfo: {
    flex: 1,
  },
  socialPlatform: {
    fontSize: 12,
    color: colors.textMuted,
  },
  socialHandle: {
    fontSize: 15,
    color: colors.textPrimary,
    fontWeight: '600',
  },
  e2eeCard: {
    backgroundColor: `${colors.tintAccent10}`,
    borderRadius: radius.lg,
    padding: spacing.md,
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1,
    borderColor: `${colors.accentPrimary}20`,
    gap: spacing.md,
  },
  e2eeIcon: {
    fontSize: 22,
  },
  e2eeTextWrapper: {
    flex: 1,
  },
  e2eeTitle: {
    fontSize: 14,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  e2eeSubtitle: {
    fontSize: 12,
    color: colors.textSecondary,
    marginTop: 2,
    lineHeight: 16,
  },
  safetyCard: {
    backgroundColor: colors.bgCard,
    borderRadius: radius.lg,
    padding: spacing.md,
    borderWidth: 1,
    borderColor: `${colors.accentPrimary}40`,
    gap: spacing.sm,
  },
  safetyHeaderRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
  },
  safetyPill: {
    paddingVertical: 3,
    paddingHorizontal: 8,
    borderRadius: radius.full,
    borderWidth: 1,
  },
  safetyPillVerified: {
    backgroundColor: 'rgba(16, 185, 129, 0.15)',
    borderColor: 'rgba(16, 185, 129, 0.4)',
  },
  safetyPillActive: {
    backgroundColor: 'rgba(0, 180, 216, 0.15)',
    borderColor: 'rgba(0, 180, 216, 0.4)',
  },
  safetyPillText: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  safetyPreviewBox: {
    backgroundColor: colors.tintAccent10,
    padding: spacing.sm,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.tintAccent30,
  },
  safetyPreviewText: {
    fontFamily: 'monospace',
    fontSize: 14,
    fontWeight: '700',
    color: colors.textPrimary,
    letterSpacing: 1,
    textAlign: 'center',
  },
  safetyVerifyBtn: {
    backgroundColor: colors.accentFill,
    paddingVertical: spacing.sm + 2,
    borderRadius: radius.md,
    alignItems: 'center',
  },
  safetyVerifyBtnText: {
    fontSize: 14,
    fontWeight: '700',
    color: colors.textOnAccent,
  },
  topBar: {
    height: 48,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.sm,
    backgroundColor: 'transparent',
  },
  topBarSpacer: {
    flex: 1,
  },
  topIconBtn: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
  },
  topTextBtn: {
    minWidth: 52,
    height: 44,
    paddingHorizontal: spacing.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  topEditText: {
    fontSize: 15.5,
    fontWeight: '700',
    color: colors.accentPrimary,
  },
  topBarTitle: {
    flex: 1,
    fontSize: 18,
    fontWeight: '700',
    color: colors.textPrimary,
    marginLeft: spacing.xs,
  },
  topRightSlot: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  modernScrollContent: {
    paddingTop: 2,
  },
  modernHero: {
    alignItems: 'center',
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.xs,
    paddingBottom: spacing.lg,
  },
  modernAvatarRing: {
    padding: 3,
    borderRadius: radius.full,
    backgroundColor: colors.bgSurface,
    marginBottom: 14,
  },
  modernDisplayName: {
    fontSize: 23,
    fontWeight: '700',
    color: colors.textPrimary,
    letterSpacing: -0.3,
    maxWidth: '88%',
  },
  modernSubtitle: {
    fontSize: 14,
    fontWeight: '500',
    color: colors.textSecondary,
    marginTop: 4,
  },
  modernSubtitleMuted: {
    fontSize: 13.5,
    color: colors.textSecondary,
    marginTop: 4,
  },
  privateStatusPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    marginTop: 8,
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: radius.full,
    backgroundColor: colors.tintAccent10,
  },
  privateStatusPillText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  modernActionBar: {
    marginBottom: spacing.xs,
  },
  privateHeroWrap: {
    gap: 10,
  },
  modernPrivateBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    marginHorizontal: spacing.lg,
    paddingHorizontal: 14,
    paddingVertical: 11,
    borderRadius: radius.md,
    backgroundColor: colors.tintAccent10,
  },
  modernPrivateBannerText: {
    flex: 1,
    fontSize: 12.5,
    lineHeight: 18,
    color: colors.colorInfoText,
  },
  socialChipsWrap: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
  },
  socialChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 7,
    paddingHorizontal: 11,
    paddingVertical: 7,
    borderRadius: radius.full,
    backgroundColor: colors.bgInput,
    maxWidth: '100%',
  },
  socialChipIcon: {
    width: 24,
    height: 24,
    borderRadius: 7,
    alignItems: 'center',
    justifyContent: 'center',
  },
  socialChipText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textPrimary,
    flexShrink: 1,
  },
});
};
