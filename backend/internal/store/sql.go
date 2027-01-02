package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/feed"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

// SQLMessageStore adalah implementasi MessageStore berbasis SQL
// yang mendukung SQLite (lokal file) dan PostgreSQL (lokal / Supabase cloud).
type SQLMessageStore struct {
	db              *sql.DB
	driverName      string // "sqlite" atau "postgres"
	dmContactPolicy bool   // configured once, before serving; P7 owns activation
	contactNotifier func(ContactEvent)
}

// NewSQLMessageStore menginisialisasi koneksi database dan menjalankan auto-migration.
func NewSQLMessageStore(driverName, dataSourceName string) (*SQLMessageStore, error) {
	db, err := sql.Open(driverName, dataSourceName)
	if err != nil {
		return nil, fmt.Errorf("gagal membuka database (%s): %w", driverName, err)
	}

	// Konfigurasi connection pool yang dapat disetel via Environment Variable (Default aman untuk Supabase Free & Pro Tier)
	maxOpen := 25
	if v := os.Getenv("DB_MAX_OPEN_CONNS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxOpen = n
		}
	}

	maxIdle := 10
	if v := os.Getenv("DB_MAX_IDLE_CONNS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxIdle = n
		}
	}

	maxLifetime := 5 * time.Minute
	if v := os.Getenv("DB_CONN_MAX_LIFETIME_MINUTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxLifetime = time.Duration(n) * time.Minute
		}
	}

	maxIdleTime := 2 * time.Minute
	if v := os.Getenv("DB_CONN_MAX_IDLE_TIME_MINUTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxIdleTime = time.Duration(n) * time.Minute
		}
	}

	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(maxLifetime)
	db.SetConnMaxIdleTime(maxIdleTime)

	if driverName == "sqlite" {
		_, _ = db.Exec("PRAGMA journal_mode=WAL;")
		_, _ = db.Exec("PRAGMA busy_timeout=5000;")
	}

	// Uji koneksi
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("gagal terhubung ke database (%s): %w", driverName, err)
	}

	store := &SQLMessageStore{
		db:         db,
		driverName: driverName,
	}

	// Buat tabel jika belum ada (auto-migration)
	if err := store.autoMigrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("auto migration gagal: %w", err)
	}

	log.Printf("📦 Database berhasil terhubung (Driver: %s)", driverName)
	return store, nil
}

// autoMigrate memastikan tabel yang diperlukan sudah tersedia di database.
func (s *SQLMessageStore) autoMigrate() error {
	userMetadataType := "TEXT"
	if s.driverName == "postgres" {
		userMetadataType = "JSONB"
	}

	migrations := []string{
		// Tabel Users
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS users (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			external_user_id VARCHAR(128) DEFAULT '',
			username VARCHAR(64) NOT NULL,
			display_name VARCHAR(128) NOT NULL,
			password_hash VARCHAR(255) NOT NULL,
			status_message VARCHAR(255) DEFAULT 'Tersedia untuk mengobrol',
			bio VARCHAR(255) DEFAULT '',
			role VARCHAR(64) DEFAULT '',
			system_role VARCHAR(32) NOT NULL DEFAULT 'user',
			avatar_url TEXT DEFAULT '',
			metadata %s DEFAULT '{}',
			is_private_account BOOLEAN DEFAULT FALSE,
			public_key TEXT DEFAULT '',
			key_version INTEGER DEFAULT 1,
			active_device_id TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			UNIQUE(tenant_id, username)
		);`, userMetadataType),
		// Index Users
		`CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);`,
		// Tabel Conversations
		`CREATE TABLE IF NOT EXISTS conversations (
			id VARCHAR(128) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			type VARCHAR(32) NOT NULL,
			title VARCHAR(128) DEFAULT '',
			is_public BOOLEAN NOT NULL DEFAULT false,
			group_username VARCHAR(64) DEFAULT '',
			parent_id VARCHAR(128) DEFAULT NULL,
			expires_at TIMESTAMP DEFAULT NULL,
			created_by VARCHAR(64) DEFAULT '',
			avatar_url TEXT DEFAULT '',
			description TEXT DEFAULT '',
			is_e2ee BOOLEAN DEFAULT false,
			status VARCHAR(32) NOT NULL DEFAULT 'active',
			ai_summary TEXT DEFAULT '',
			extended_days INTEGER NOT NULL DEFAULT 0,
			deleted_at TIMESTAMP DEFAULT NULL,
			deleted_by VARCHAR(64) DEFAULT '',
			purge_after TIMESTAMP DEFAULT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		// Audit log append-only untuk transfer kepemilikan, soft-delete, pemulihan, dan purge grup.
		`CREATE TABLE IF NOT EXISTS group_ownership_audit (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			group_id VARCHAR(128) NOT NULL,
			action VARCHAR(32) NOT NULL,
			actor_user_id VARCHAR(64) NOT NULL,
			target_user_id VARCHAR(64) NOT NULL DEFAULT '',
			metadata TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_group_ownership_audit_group ON group_ownership_audit(group_id, created_at DESC);`,
		// Tabel Conversation Members
		`CREATE TABLE IF NOT EXISTS conversation_members (
			conversation_id VARCHAR(128) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			role VARCHAR(32) NOT NULL DEFAULT 'member',
			admin_permissions TEXT DEFAULT NULL,
			muted_until TIMESTAMP DEFAULT NULL,
			muted_by VARCHAR(64) DEFAULT NULL,
			mute_reason VARCHAR(200) DEFAULT NULL,
			notify_muted BOOLEAN NOT NULL DEFAULT FALSE,
			joined_at TIMESTAMP NOT NULL,
			PRIMARY KEY (conversation_id, user_id)
		);`,
		// Tabel Mention Presisi per User (tracking @username & @all tanpa scan JSON messages.mentions)
		`CREATE TABLE IF NOT EXISTS message_mentions (
			room_id VARCHAR(128) NOT NULL,
			message_id VARCHAR(128) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			mention_kind VARCHAR(16) NOT NULL DEFAULT 'direct',
			created_at TIMESTAMP NOT NULL,
			read_at TIMESTAMP DEFAULT NULL,
			PRIMARY KEY (room_id, message_id, user_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_message_mentions_unread ON message_mentions(user_id, room_id, read_at, created_at);`,
		// Kebijakan izin grup induk (grp_): require_approval, izin anggota, & izin bawaan admin.
		`CREATE TABLE IF NOT EXISTS group_permissions (
			group_id VARCHAR(128) PRIMARY KEY,
			require_approval BOOLEAN NOT NULL DEFAULT FALSE,
			member_permissions TEXT NOT NULL DEFAULT '{}',
			default_admin_permissions TEXT NOT NULL DEFAULT '{}',
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL
		);`,
		// Tabel Messages
		`CREATE TABLE IF NOT EXISTS messages (
			id VARCHAR(64) PRIMARY KEY,
			room_id VARCHAR(128) NOT NULL,
			from_id VARCHAR(64) NOT NULL,
			from_nickname VARCHAR(64) NOT NULL,
			to_id VARCHAR(128) NOT NULL,
			content TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		// Index Messages
		`CREATE INDEX IF NOT EXISTS idx_messages_room_time ON messages(room_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_conv_members_user ON conversation_members(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_conv_members_conv ON conversation_members(conversation_id);`,
		// Tabel Push Subscriptions (Multi-Platform: Web, Android, iOS)
		`CREATE TABLE IF NOT EXISTS push_subscriptions (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			platform VARCHAR(32) NOT NULL DEFAULT 'web',
			endpoint TEXT NOT NULL,
			p256dh_key TEXT DEFAULT '',
			auth_key TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_push_subs_user_id ON push_subscriptions(user_id);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_push_subs_endpoint ON push_subscriptions(endpoint);`,
		// Tabel Device Transfer Sessions (E2EE Key Transfer via QR Code / One-Time Token)
		`CREATE TABLE IF NOT EXISTS device_transfer_sessions (
			session_token VARCHAR(128) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			encrypted_bundle TEXT NOT NULL,
			is_used BOOLEAN DEFAULT FALSE,
			created_at TIMESTAMP NOT NULL,
			expires_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_transfer_user_exp ON device_transfer_sessions(user_id, expires_at);`,
		`CREATE TABLE IF NOT EXISTS conversation_join_requests (
			id VARCHAR(64) PRIMARY KEY,
			conversation_id VARCHAR(128) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			status VARCHAR(32) NOT NULL DEFAULT 'pending',
			reviewed_by VARCHAR(64) DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_join_requests_conv_status ON conversation_join_requests(conversation_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_join_requests_user ON conversation_join_requests(user_id);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_join_requests_conv_user ON conversation_join_requests(conversation_id, user_id);`,
		// Tabel Pinned Messages (Milestone 8.3D: Pin Message dalam percakapan)
		`CREATE TABLE IF NOT EXISTS pinned_messages (
			id VARCHAR(64) PRIMARY KEY,
			conversation_id VARCHAR(128) NOT NULL,
			message_id VARCHAR(64) NOT NULL,
			pinned_by VARCHAR(64) NOT NULL,
			pinned_at TIMESTAMP NOT NULL,
			expires_at TIMESTAMP DEFAULT NULL,
			UNIQUE(conversation_id, message_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_pinned_messages_conv ON pinned_messages(conversation_id, pinned_at DESC);`,

		// Group Memory AI (Fase 10 / Milestone 1)
		// 1. Tabel Forum Memory Jobs
		`CREATE TABLE IF NOT EXISTS forum_memory_jobs (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			forum_id VARCHAR(128) UNIQUE NOT NULL,
			group_id VARCHAR(128) NOT NULL,
			status VARCHAR(32) NOT NULL DEFAULT 'QUEUED',
			attempt_count INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 3,
			is_terminal_fail BOOLEAN NOT NULL DEFAULT FALSE,
			last_error TEXT DEFAULT '',
			message_count INTEGER DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			started_at TIMESTAMP DEFAULT NULL,
			completed_at TIMESTAMP DEFAULT NULL,
			next_retry_at TIMESTAMP DEFAULT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_fmj_status_next_retry ON forum_memory_jobs(status, next_retry_at);`,
		`CREATE INDEX IF NOT EXISTS idx_fmj_forum_id ON forum_memory_jobs(forum_id);`,
		`CREATE INDEX IF NOT EXISTS idx_fmj_group_id ON forum_memory_jobs(group_id);`,

		// 2. Tabel Memory Drafts
		`CREATE TABLE IF NOT EXISTS memory_drafts (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			job_id VARCHAR(64) UNIQUE NOT NULL,
			forum_id VARCHAR(128) NOT NULL,
			group_id VARCHAR(128) NOT NULL,
			status VARCHAR(32) NOT NULL DEFAULT 'DRAFT',
			message_count_processed INTEGER NOT NULL DEFAULT 0,
			was_truncated BOOLEAN NOT NULL DEFAULT FALSE,
			truncation_note TEXT DEFAULT '',
			reviewed_at TIMESTAMP DEFAULT NULL,
			reviewed_by VARCHAR(64) DEFAULT '',
			rejection_reason TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_md_forum_id ON memory_drafts(forum_id);`,
		`CREATE INDEX IF NOT EXISTS idx_md_group_id_status ON memory_drafts(group_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_md_reviewed_by ON memory_drafts(reviewed_by);`,

		// 3. Tabel Memory Artifacts
		`CREATE TABLE IF NOT EXISTS memory_artifacts (
			id VARCHAR(64) PRIMARY KEY,
			draft_id VARCHAR(64) NOT NULL,
			type VARCHAR(32) NOT NULL,
			content TEXT NOT NULL,
			ai_original_content TEXT NOT NULL,
			confidence VARCHAR(16) NOT NULL DEFAULT 'MEDIUM',
			is_human_edited BOOLEAN NOT NULL DEFAULT FALSE,
			is_removed BOOLEAN NOT NULL DEFAULT FALSE,
			position INTEGER DEFAULT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_ma_draft_id ON memory_artifacts(draft_id);`,
		`CREATE INDEX IF NOT EXISTS idx_ma_draft_id_type ON memory_artifacts(draft_id, type);`,

		// 4. Tabel Artifact Evidences
		`CREATE TABLE IF NOT EXISTS artifact_evidences (
			id VARCHAR(64) PRIMARY KEY,
			artifact_id VARCHAR(64) NOT NULL,
			message_id VARCHAR(64) NOT NULL,
			message_preview VARCHAR(255) NOT NULL,
			message_sender_name VARCHAR(128) NOT NULL,
			message_sent_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_ae_artifact_id ON artifact_evidences(artifact_id);`,
		`CREATE INDEX IF NOT EXISTS idx_ae_message_id ON artifact_evidences(message_id);`,

		// 5. Tabel Approved Memories (Immutable Read-Model Cache)
		`CREATE TABLE IF NOT EXISTS approved_memories (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			draft_id VARCHAR(64) UNIQUE NOT NULL,
			forum_id VARCHAR(128) UNIQUE NOT NULL,
			group_id VARCHAR(128) NOT NULL,
			approved_by VARCHAR(64) NOT NULL,
			approved_at TIMESTAMP NOT NULL,
			has_human_edits BOOLEAN NOT NULL DEFAULT FALSE,
			snapshot_summary TEXT NOT NULL,
			snapshot_summary_conf VARCHAR(16) NOT NULL DEFAULT 'MEDIUM',
			snapshot_decisions TEXT NOT NULL DEFAULT '[]',
			snapshot_journey_lite TEXT DEFAULT '',
			snapshot_journey_conf VARCHAR(16) DEFAULT '',
			is_journey_lite_removed BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_am_forum_id ON approved_memories(forum_id);`,
		`CREATE INDEX IF NOT EXISTS idx_am_group_id ON approved_memories(group_id);`,
		`CREATE INDEX IF NOT EXISTS idx_am_approved_at ON approved_memories(group_id, approved_at DESC);`,

		// 6. Tabel Memory Review Actions (Append-Only Audit Log)
		`CREATE TABLE IF NOT EXISTS memory_review_actions (
			id VARCHAR(64) PRIMARY KEY,
			draft_id VARCHAR(64) NOT NULL,
			admin_id VARCHAR(64) NOT NULL,
			action VARCHAR(32) NOT NULL,
			artifact_id VARCHAR(64) DEFAULT '',
			old_content TEXT DEFAULT '',
			new_content TEXT DEFAULT '',
			rejection_reason TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_mra_draft_id ON memory_review_actions(draft_id);`,
		`CREATE INDEX IF NOT EXISTS idx_mra_admin_id ON memory_review_actions(admin_id);`,
		`CREATE INDEX IF NOT EXISTS idx_mra_created_at ON memory_review_actions(created_at DESC);`,

		// 7. Tabel Memory View Events (Analytics Tracking)
		`CREATE TABLE IF NOT EXISTS memory_view_events (
			id VARCHAR(64) PRIMARY KEY,
			approved_memory_id VARCHAR(64) NOT NULL,
			forum_id VARCHAR(128) NOT NULL,
			group_id VARCHAR(128) NOT NULL,
			viewer_id VARCHAR(64) NOT NULL,
			viewer_role VARCHAR(16) NOT NULL DEFAULT 'MEMBER',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_mve_approved_memory_id ON memory_view_events(approved_memory_id);`,
		`CREATE INDEX IF NOT EXISTS idx_mve_viewer_memory ON memory_view_events(viewer_id, approved_memory_id);`,
		`CREATE INDEX IF NOT EXISTS idx_mve_group_created ON memory_view_events(group_id, created_at DESC);`,

		// Tabel Revoked Tokens (Phase 0: Quick Wins - JWT Revocation)
		`CREATE TABLE IF NOT EXISTS revoked_tokens (
			jti VARCHAR(64) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			revoked_at TIMESTAMP NOT NULL,
			expires_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_revoked_tokens_user ON revoked_tokens(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_revoked_tokens_expiry ON revoked_tokens(expires_at);`,

		// Tabel User Token Revocations (Global Revocation per User, misal saat Change Password)
		`CREATE TABLE IF NOT EXISTS user_token_revocations (
			user_id VARCHAR(64) PRIMARY KEY,
			revoked_before TIMESTAMP NOT NULL
		);`,

		// Tabel Sessions (Phase 1: Session Foundation & Remote Logout)
		`CREATE TABLE IF NOT EXISTS sessions (
			id VARCHAR(64) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			device_id TEXT DEFAULT '',
			user_agent TEXT DEFAULT '',
			ip_address VARCHAR(45) DEFAULT '',
			is_revoked BOOLEAN DEFAULT FALSE,
			created_at TIMESTAMP NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			last_active_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id, is_revoked);`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);`,
		// Tabel Devices — Registry perangkat yang pernah login
		`CREATE TABLE IF NOT EXISTS devices (
			id VARCHAR(64) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			name VARCHAR(128) DEFAULT '',
			platform VARCHAR(32) DEFAULT 'web',
			user_agent TEXT DEFAULT '',
			ip_address VARCHAR(45) DEFAULT '',
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			last_seen_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_devices_user_active ON devices(user_id, is_active);`,

		// Tabel Kredensial (Phase 3: Credential Separation)
		`CREATE TABLE IF NOT EXISTS user_credentials (
			id VARCHAR(64) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			type VARCHAR(32) NOT NULL,
			identifier TEXT DEFAULT '',
			secret_data TEXT NOT NULL,
			name VARCHAR(128) DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_credentials_user ON user_credentials(user_id, type);`,
		`CREATE INDEX IF NOT EXISTS idx_credentials_ident ON user_credentials(identifier);`,
		// Login Google: satu identitas ("google:<sub>") hanya boleh tertaut ke satu akun, dan satu akun hanya satu kredensial oauth.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_oauth_subject ON user_credentials(identifier) WHERE type = 'oauth';`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_oauth_user ON user_credentials(user_id) WHERE type = 'oauth';`,

		// Log penggantian akun oauth: dasar pembatasan "maksimal N kali per jendela" (lihat ReplaceOAuth).
		`CREATE TABLE IF NOT EXISTS oauth_replace_log (
			id VARCHAR(64) PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			provider VARCHAR(32) NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_oauth_replace_log_user ON oauth_replace_log(user_id, provider, created_at);`,

		// Tabel Tenants (Milestone 1: Multi-Tenant Architecture)
		`CREATE TABLE IF NOT EXISTS tenants (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			slug VARCHAR(64) UNIQUE NOT NULL,
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_tenants_slug ON tenants(slug);`,

		// Tabel Tenant API Keys (Milestone 1: External Auth & Provisioning)
		`CREATE TABLE IF NOT EXISTS tenant_api_keys (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL,
			app_id VARCHAR(64) UNIQUE NOT NULL,
			secret_hash VARCHAR(255) NOT NULL,
			name VARCHAR(128) DEFAULT '',
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_tenant_keys_app ON tenant_api_keys(app_id, is_active);`,
		`CREATE INDEX IF NOT EXISTS idx_tenant_keys_tenant ON tenant_api_keys(tenant_id);`,

		// Tabel Exchange Tokens (Milestone 3: JIT Provisioning & Short-Lived Token Exchange)
		`CREATE TABLE IF NOT EXISTS exchange_tokens (
			token VARCHAR(128) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			used_at TIMESTAMP DEFAULT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_exchange_tokens_lookup ON exchange_tokens(token, expires_at);`,
		`CREATE INDEX IF NOT EXISTS idx_exchange_tokens_tenant_user ON exchange_tokens(tenant_id, user_id);`,

		// Tabel Community Social Feed (Milestone M-Mobile-9.2)
		`CREATE TABLE IF NOT EXISTS feed_posts (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			content TEXT NOT NULL,
			media_urls TEXT NOT NULL DEFAULT '[]',
			post_type VARCHAR(32) NOT NULL DEFAULT 'standard',
			is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
			metadata TEXT NOT NULL DEFAULT '{}',
			likes_count INT NOT NULL DEFAULT 0,
			comments_count INT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_created ON feed_posts(tenant_id, is_pinned DESC, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_user ON feed_posts(tenant_id, user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_posts_author_page ON feed_posts(tenant_id, user_id, created_at DESC, id DESC) WHERE post_type<>'announcement';`,
		`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_created ON feed_posts(tenant_id, post_type, is_pinned DESC, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_latest ON feed_posts(tenant_id, post_type, created_at DESC);`,

		`CREATE TABLE IF NOT EXISTS feed_likes (
			post_id VARCHAR(64) NOT NULL,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			created_at TIMESTAMP NOT NULL,
			PRIMARY KEY (post_id, user_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_likes_lookup ON feed_likes(post_id, user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_likes_tenant_user ON feed_likes(tenant_id, user_id);`,

		`CREATE TABLE IF NOT EXISTS feed_comments (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			post_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			content TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_feed_comments_tenant_post ON feed_comments(tenant_id, post_id, created_at ASC);`,

		// Antrean penghapusan berkas fisik yang barisnya sudah hilang (mis. hapus akun); dikosongkan PurgeWorker.
		`CREATE TABLE IF NOT EXISTS media_purge_queue (
			media_url TEXT PRIMARY KEY,
			attempts INT NOT NULL DEFAULT 0,
			next_attempt_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_media_purge_queue_due ON media_purge_queue(next_attempt_at);`,

		// Tiket unggah langsung (signed URL) yang diterbitkan; dasar penyapu unggahan yatim (UploadOrphanSweeper).
		`CREATE TABLE IF NOT EXISTS upload_tickets (
			public_url TEXT PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL DEFAULT '',
			purpose VARCHAR(16) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_upload_tickets_created ON upload_tickets(created_at);`,

		// Tautan undangan grup privat (V2 Tahap 1). Riwayat semua tautan; paling banyak satu aktif per grup.
		`CREATE TABLE IF NOT EXISTS group_invite_links (
			id VARCHAR(64) PRIMARY KEY,
			conversation_id VARCHAR(128) NOT NULL,
			token VARCHAR(32) NOT NULL,
			mode VARCHAR(16) NOT NULL DEFAULT 'approval',
			created_by VARCHAR(64) NOT NULL,
			created_at TIMESTAMP NOT NULL,
			revoked_at TIMESTAMP DEFAULT NULL,
			revoked_by VARCHAR(64) NOT NULL DEFAULT ''
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_group_invite_token ON group_invite_links(token);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_group_invite_active ON group_invite_links(conversation_id) WHERE revoked_at IS NULL;`,

		// Star & grup privat berbayar (V2 Tahap 2a). Catatan keuangan: tidak dihapus penghapus akun (keputusan K1).
		`CREATE TABLE IF NOT EXISTS star_settings (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			setting_key VARCHAR(64) NOT NULL,
			setting_value TEXT NOT NULL,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, setting_key)
		);`,
		`CREATE TABLE IF NOT EXISTS star_wallets (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			balance INTEGER NOT NULL DEFAULT 0 CHECK (balance >= 0),
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS star_ledger (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			delta INTEGER NOT NULL,
			kind VARCHAR(24) NOT NULL,
			idempotency_key VARCHAR(200) NOT NULL,
			group_id VARCHAR(128) NOT NULL DEFAULT '',
			item_type VARCHAR(32) NOT NULL DEFAULT '',
			item_id VARCHAR(128) NOT NULL DEFAULT '',
			ref_id VARCHAR(64) NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			created_by VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_star_ledger_idem ON star_ledger(idempotency_key);`,
		`CREATE INDEX IF NOT EXISTS idx_star_ledger_user ON star_ledger(tenant_id, user_id, created_at);`,
		`CREATE TABLE IF NOT EXISTS creator_earnings (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			creator_id VARCHAR(64) NOT NULL,
			group_id VARCHAR(128) NOT NULL,
			item_type VARCHAR(32) NOT NULL DEFAULT 'group_access',
			item_id VARCHAR(128) NOT NULL DEFAULT '',
			buyer_id VARCHAR(64) NOT NULL,
			ledger_id VARCHAR(64) NOT NULL,
			stars INTEGER NOT NULL,
			gross_minor BIGINT NOT NULL,
			amount_minor BIGINT NOT NULL,
			currency VARCHAR(3) NOT NULL,
			star_value_minor BIGINT NOT NULL,
			store_fee_pct INTEGER NOT NULL,
			platform_pct INTEGER NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'pending',
			dispute_reason TEXT NOT NULL DEFAULT '',
			available_at TIMESTAMP NOT NULL,
			reversed_at TIMESTAMP DEFAULT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_creator_earnings_ledger ON creator_earnings(ledger_id);`,
		`CREATE INDEX IF NOT EXISTS idx_creator_earnings_creator ON creator_earnings(tenant_id, creator_id, created_at);`,
		`CREATE TABLE IF NOT EXISTS paid_group_creators (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'active',
			kyc_verified BOOLEAN NOT NULL DEFAULT FALSE,
			custom_price_max INTEGER DEFAULT NULL,
			custom_platform_pct INTEGER DEFAULT NULL,
			granted_by VARCHAR(64) NOT NULL DEFAULT '',
			revoked_by VARCHAR(64) NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,
		// Permohonan menjadi Creator (mitra kreator). Hanya permohonan; hak tetap diberikan admin (paid_group_creators).
		// Data pribadi biasa (bukan catatan keuangan): dihapus saat akun dihapus.
		`CREATE TABLE IF NOT EXISTS creator_applications (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'pending',
			message TEXT NOT NULL DEFAULT '',
			decided_by VARCHAR(64) NOT NULL DEFAULT '',
			decision_note TEXT NOT NULL DEFAULT '',
			decided_at TIMESTAMP DEFAULT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_creator_applications_pending ON creator_applications(tenant_id, user_id) WHERE status = 'pending';`,
		`CREATE INDEX IF NOT EXISTS idx_creator_applications_user ON creator_applications(tenant_id, user_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_creator_applications_status ON creator_applications(tenant_id, status, created_at);`,
		`CREATE TABLE IF NOT EXISTS paid_groups (
			group_id VARCHAR(128) PRIMARY KEY,
			creator_id VARCHAR(64) NOT NULL,
			price_stars INTEGER NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT FALSE,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_paid_groups_creator ON paid_groups(creator_id);`,
		// Escrow Star: menahan Star sementara untuk grup berbayar ber-approval (dan siap untuk item_type lain).
		`CREATE TABLE IF NOT EXISTS star_escrows (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			item_type VARCHAR(32) NOT NULL DEFAULT 'group_access',
			item_id VARCHAR(128) NOT NULL DEFAULT '',
			group_id VARCHAR(128) NOT NULL DEFAULT '',
			creator_id VARCHAR(64) NOT NULL,
			buyer_id VARCHAR(64) NOT NULL,
			join_request_id VARCHAR(64) NOT NULL DEFAULT '',
			stars INTEGER NOT NULL CHECK (stars > 0),
			hold_ledger_id VARCHAR(64) NOT NULL,
			refund_ledger_id VARCHAR(64) NOT NULL DEFAULT '',
			earning_id VARCHAR(64) NOT NULL DEFAULT '',
			status VARCHAR(24) NOT NULL DEFAULT 'held',
			star_value_minor BIGINT NOT NULL,
			store_fee_pct INTEGER NOT NULL,
			platform_pct INTEGER NOT NULL,
			currency VARCHAR(3) NOT NULL,
			expires_at TIMESTAMP NOT NULL,
			resolved_at TIMESTAMP DEFAULT NULL,
			resolved_by VARCHAR(64) NOT NULL DEFAULT '',
			resolve_reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_star_escrows_active_buyer ON star_escrows(group_id, buyer_id) WHERE status = 'held';`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_star_escrows_hold_ledger ON star_escrows(hold_ledger_id);`,
		`CREATE INDEX IF NOT EXISTS idx_star_escrows_expiry ON star_escrows(status, expires_at);`,
		`CREATE INDEX IF NOT EXISTS idx_star_escrows_join_req ON star_escrows(join_request_id);`,
		`CREATE INDEX IF NOT EXISTS idx_star_escrows_buyer_status ON star_escrows(buyer_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_star_escrows_item ON star_escrows(item_type, item_id);`,
		`CREATE TABLE IF NOT EXISTS paid_group_access (
			ledger_id VARCHAR(64) PRIMARY KEY,
			group_id VARCHAR(128) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			stars_paid INTEGER NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_paid_group_access_group_user ON paid_group_access(group_id, user_id);`,
		// Pembelian Star lewat Google Play (V2 Tahap 2b). Catatan keuangan: dipertahankan saat hapus akun (K1).
		`CREATE TABLE IF NOT EXISTS play_purchases (
			token_hash VARCHAR(64) PRIMARY KEY,
			purchase_token TEXT NOT NULL,
			order_id VARCHAR(128) NOT NULL DEFAULT '',
			product_id VARCHAR(64) NOT NULL,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			stars INTEGER NOT NULL,
			state VARCHAR(16) NOT NULL,
			consumed BOOLEAN NOT NULL DEFAULT FALSE,
			is_test BOOLEAN NOT NULL DEFAULT FALSE,
			purchase_time TIMESTAMP DEFAULT NULL,
			ledger_id VARCHAR(64) NOT NULL DEFAULT '',
			reversal_ledger_id VARCHAR(64) NOT NULL DEFAULT '',
			voided_reason INTEGER NOT NULL DEFAULT -1,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_play_purchases_user ON play_purchases(tenant_id, user_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_play_purchases_consume ON play_purchases(consumed, state);`,
		// Utang Star: sisa pembalikan pembelian yang tidak tertutup saldo (K4). Selama > 0, belanja Star diblokir.
		`CREATE TABLE IF NOT EXISTS star_debts (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			amount INTEGER NOT NULL DEFAULT 0 CHECK (amount >= 0),
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,

		// Tabel User Connections (Milestone M-Mobile-10)
		`CREATE TABLE IF NOT EXISTS user_connections (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			requester_id VARCHAR(64) NOT NULL,
			receiver_id VARCHAR(64) NOT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'pending',
			source_type VARCHAR(20) NOT NULL DEFAULT 'in_app_request',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_conn_requester_cursor ON user_connections(tenant_id, requester_id, status, updated_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_conn_receiver_cursor ON user_connections(tenant_id, receiver_id, status, updated_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_conn_blocked_pair ON user_connections(tenant_id, requester_id, receiver_id) WHERE status = 'blocked';`,
		`CREATE INDEX IF NOT EXISTS idx_conn_blocked_receiver ON user_connections(receiver_id) WHERE status = 'blocked';`,
		`CREATE INDEX IF NOT EXISTS idx_conn_receiver_pending ON user_connections(tenant_id, receiver_id, status, created_at DESC) WHERE status = 'pending';`,

		// Entitlement paket pengguna (monetisasi forum). Tanpa baris = Free. Lihat internal/entitlement.
		`CREATE TABLE IF NOT EXISTS user_entitlements (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			plan VARCHAR(16) NOT NULL DEFAULT 'free',
			status VARCHAR(16) NOT NULL DEFAULT 'active',
			valid_until TIMESTAMP DEFAULT NULL,
			source VARCHAR(16) NOT NULL DEFAULT 'manual',
			granted_by VARCHAR(64) NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,
		// Riwayat perubahan entitlement (append-only).
		`CREATE TABLE IF NOT EXISTS entitlement_events (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			actor_id VARCHAR(64) NOT NULL DEFAULT '',
			action VARCHAR(16) NOT NULL,
			plan VARCHAR(16) NOT NULL DEFAULT '',
			valid_until TIMESTAMP DEFAULT NULL,
			source VARCHAR(16) NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_entitlement_events_user ON entitlement_events(tenant_id, user_id, created_at);`,
		// Game harian Wuzz Grid (lihat internal/game). Tanggal puzzle = tanggal kalender lokal pengguna (YYYY-MM-DD).
		`CREATE TABLE IF NOT EXISTS game_puzzles (
			puzzle_date VARCHAR(10) PRIMARY KEY,
			size INT NOT NULL,
			regions TEXT NOT NULL,
			solution TEXT NOT NULL,
			seed BIGINT NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS game_attempts (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			puzzle_date VARCHAR(10) NOT NULL,
			started_at TIMESTAMP NOT NULL,
			solved_at TIMESTAMP DEFAULT NULL,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			mistakes INT NOT NULL DEFAULT 0,
			status VARCHAR(16) NOT NULL DEFAULT 'playing',
			PRIMARY KEY (tenant_id, user_id, puzzle_date)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_game_attempts_board ON game_attempts(tenant_id, puzzle_date, status, duration_ms);`,
		`CREATE TABLE IF NOT EXISTS game_streaks (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			current_streak INT NOT NULL DEFAULT 0,
			best_streak INT NOT NULL DEFAULT 0,
			last_solved_date VARCHAR(10) NOT NULL DEFAULT '',
			freezes_available INT NOT NULL DEFAULT 0,
			freeze_week VARCHAR(10) NOT NULL DEFAULT '',
			PRIMARY KEY (tenant_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS game_settings (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			leaderboard_public BOOLEAN NOT NULL DEFAULT FALSE,
			reminder_enabled BOOLEAN NOT NULL DEFAULT FALSE,
			hide_from_social BOOLEAN NOT NULL DEFAULT FALSE,
			tz VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta',
			tz_changed_at TIMESTAMP DEFAULT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,
		// Moderasi papan publik Wuzz Grid: baris di sini = pengguna dikeluarkan staf dari papan publik (akun tetap aktif).
		`CREATE TABLE IF NOT EXISTS game_board_hides (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			actor_id VARCHAR(64) NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, user_id)
		);`,
		// Jejak audit tindakan papan publik (append-only).
		`CREATE TABLE IF NOT EXISTS game_board_audit (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			actor_id VARCHAR(64) NOT NULL DEFAULT '',
			action VARCHAR(16) NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_game_board_audit_user ON game_board_audit(tenant_id, user_id, created_at);`,
		// Hitungan forum aktif per pembuat (batas paket).
		`CREATE INDEX IF NOT EXISTS idx_conv_created_by_status ON conversations(created_by, status);`,

		// Exclusive Group Live Streaming V1 (aditif, fail-closed bawaan; lihat docs/plans/backlog/GROUP_LIVE_STREAMING.md).
		`CREATE TABLE IF NOT EXISTS live_settings (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			setting_key VARCHAR(64) NOT NULL,
			setting_value TEXT NOT NULL,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, setting_key)
		);`,
		`CREATE TABLE IF NOT EXISTS live_gifts (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			code VARCHAR(32) NOT NULL,
			name VARCHAR(64) NOT NULL,
			icon_key VARCHAR(64) NOT NULL,
			asset_url TEXT NOT NULL DEFAULT '',
			animation_tier VARCHAR(24) NOT NULL DEFAULT 'mini',
			price_stars INTEGER NOT NULL CHECK (price_stars > 0),
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			rules_json TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			UNIQUE(tenant_id, code)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_live_gifts_active_sort ON live_gifts(tenant_id, is_active, sort_order);`,
		`CREATE TABLE IF NOT EXISTS live_sessions (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			group_id VARCHAR(128) NOT NULL,
			creator_id VARCHAR(64) NOT NULL,
			host_user_id VARCHAR(64) NOT NULL,
			title VARCHAR(120) NOT NULL,
			status VARCHAR(16) NOT NULL DEFAULT 'live',
			is_paid BOOLEAN NOT NULL DEFAULT FALSE,
			ticket_price_stars INTEGER NOT NULL DEFAULT 0 CHECK (ticket_price_stars >= 0),
			max_stage_guests INTEGER NOT NULL DEFAULT 3,
			max_duration_seconds INTEGER NOT NULL DEFAULT 1800,
			max_viewers INTEGER NOT NULL DEFAULT 20,
			media_provider VARCHAR(32) NOT NULL DEFAULT 'livekit',
			media_room_name VARCHAR(128) NOT NULL,
			started_at TIMESTAMP NOT NULL,
			resumed_at TIMESTAMP DEFAULT NULL,
			paused_at TIMESTAMP DEFAULT NULL,
			ended_at TIMESTAMP DEFAULT NULL,
			end_reason VARCHAR(32) NOT NULL DEFAULT '',
			active_duration_seconds INTEGER NOT NULL DEFAULT 0,
			peak_viewers INTEGER NOT NULL DEFAULT 0,
			current_viewers INTEGER NOT NULL DEFAULT 0,
			total_tickets_sold INTEGER NOT NULL DEFAULT 0,
			total_ticket_stars INTEGER NOT NULL DEFAULT 0,
			total_gift_stars INTEGER NOT NULL DEFAULT 0,
			metadata_json TEXT NOT NULL DEFAULT '{}'
		);`,
		`CREATE INDEX IF NOT EXISTS idx_live_sessions_group_status ON live_sessions(group_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_live_sessions_creator_status ON live_sessions(creator_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_live_sessions_host_started ON live_sessions(host_user_id, started_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_live_sessions_status_paused ON live_sessions(status, paused_at);`,
		`CREATE INDEX IF NOT EXISTS idx_live_sessions_media_room ON live_sessions(media_room_name);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_live_sessions_group_live ON live_sessions(group_id) WHERE status = 'live' AND ended_at IS NULL;`,
		`CREATE TABLE IF NOT EXISTS live_session_tickets (
			id VARCHAR(64) PRIMARY KEY,
			live_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			price_stars INTEGER NOT NULL CHECK (price_stars >= 0),
			star_ledger_id VARCHAR(64) NOT NULL,
			created_at TIMESTAMP NOT NULL,
			UNIQUE(live_id, user_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_live_tickets_user ON live_session_tickets(user_id, created_at DESC);`,
		`CREATE TABLE IF NOT EXISTS live_session_gifts (
			id VARCHAR(64) PRIMARY KEY,
			live_id VARCHAR(64) NOT NULL,
			sender_user_id VARCHAR(64) NOT NULL,
			gift_id VARCHAR(64) NOT NULL,
			gift_code VARCHAR(32) NOT NULL,
			quantity INTEGER NOT NULL DEFAULT 1 CHECK (quantity > 0),
			total_stars INTEGER NOT NULL CHECK (total_stars > 0),
			star_ledger_id VARCHAR(64) NOT NULL,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_live_session_gifts_live ON live_session_gifts(live_id, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_live_session_gifts_sender ON live_session_gifts(live_id, sender_user_id);`,
		`CREATE TABLE IF NOT EXISTS live_stage_participants (
			live_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			state VARCHAR(16) NOT NULL DEFAULT 'requested',
			is_muted_by_host BOOLEAN NOT NULL DEFAULT FALSE,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (live_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS live_creator_slots (
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			creator_id VARCHAR(64) NOT NULL,
			extra_paused_slots INTEGER NOT NULL DEFAULT 0 CHECK (extra_paused_slots >= 0),
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (tenant_id, creator_id)
		);`,
		`CREATE TABLE IF NOT EXISTS live_session_bans (
			live_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			ban_type VARCHAR(16) NOT NULL,
			banned_by VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			PRIMARY KEY (live_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS voice_room_settings (
			key VARCHAR(64) PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS voice_rooms (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			group_id VARCHAR(128) NOT NULL,
			creator_id VARCHAR(64) NOT NULL,
			host_user_id VARCHAR(64) NOT NULL,
			title VARCHAR(160) NOT NULL,
			mode VARCHAR(16) NOT NULL DEFAULT 'meeting',
			status VARCHAR(16) NOT NULL DEFAULT 'active',
			is_paid BOOLEAN NOT NULL DEFAULT FALSE,
			ticket_price_stars INTEGER NOT NULL DEFAULT 0,
			plan_tier VARCHAR(16) NOT NULL DEFAULT 'free',
			base_duration_minutes INTEGER NOT NULL DEFAULT 30,
			extended_minutes INTEGER NOT NULL DEFAULT 0,
			max_participants INTEGER NOT NULL DEFAULT 20,
			current_participants INTEGER NOT NULL DEFAULT 0,
			peak_participants INTEGER NOT NULL DEFAULT 0,
			livekit_room_name VARCHAR(128) NOT NULL,
			card_message_id VARCHAR(64) NOT NULL DEFAULT '',
			started_at TIMESTAMP NOT NULL,
			scheduled_end_at TIMESTAMP NOT NULL,
			empty_since TIMESTAMP NULL,
			ended_at TIMESTAMP NULL,
			end_reason VARCHAR(64) NOT NULL DEFAULT '',
			media_state VARCHAR(16) NOT NULL DEFAULT 'standby',
			media_sleep_at TIMESTAMP NULL,
			last_audio_activity_at TIMESTAMP NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_rooms_group_status ON voice_rooms(group_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_rooms_status_end ON voice_rooms(status, scheduled_end_at);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_rooms_host_started ON voice_rooms(host_user_id, plan_tier, started_at);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_rooms_group_started ON voice_rooms(group_id, plan_tier, started_at);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_voice_rooms_one_active_per_group ON voice_rooms(group_id) WHERE status IN ('active', 'paused') AND ended_at IS NULL;`,
		`CREATE TABLE IF NOT EXISTS pro_plan_settings (
			setting_key VARCHAR(64) PRIMARY KEY,
			setting_value TEXT NOT NULL,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS pro_purchases (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			payment_method VARCHAR(32) NOT NULL,
			stars_spent INTEGER NOT NULL,
			duration_days INTEGER NOT NULL,
			idempotency_key VARCHAR(128) NOT NULL,
			play_purchase_token_hash VARCHAR(128) NOT NULL DEFAULT '',
			status VARCHAR(24) NOT NULL DEFAULT 'active',
			valid_from TIMESTAMP NOT NULL,
			valid_until TIMESTAMP NOT NULL,
			revoked_at TIMESTAMP NULL,
			revoke_reason VARCHAR(128) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_pro_purchases_user_idem ON pro_purchases(user_id, idempotency_key);`,
		`CREATE INDEX IF NOT EXISTS idx_pro_purchases_user_created ON pro_purchases(user_id, created_at DESC);`,
		`CREATE TABLE IF NOT EXISTS voice_room_participants (
			room_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			role VARCHAR(16) NOT NULL DEFAULT 'listener',
			can_speak BOOLEAN NOT NULL DEFAULT FALSE,
			is_muted_by_host BOOLEAN NOT NULL DEFAULT FALSE,
			hand_raised BOOLEAN NOT NULL DEFAULT FALSE,
			hand_raised_at TIMESTAMP NULL,
			is_kicked BOOLEAN NOT NULL DEFAULT FALSE,
			is_connected BOOLEAN NOT NULL DEFAULT TRUE,
			joined_at TIMESTAMP NOT NULL,
			left_at TIMESTAMP NULL,
			PRIMARY KEY (room_id, user_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_participants_room_conn ON voice_room_participants(room_id, is_connected);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_participants_user_conn ON voice_room_participants(user_id, is_connected);`,
		`CREATE TABLE IF NOT EXISTS voice_room_tickets (
			id VARCHAR(64) PRIMARY KEY,
			room_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			price_stars INTEGER NOT NULL,
			ledger_id VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			UNIQUE(room_id, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS voice_room_extensions (
			id VARCHAR(64) PRIMARY KEY,
			room_id VARCHAR(64) NOT NULL,
			payer_user_id VARCHAR(64) NOT NULL,
			added_minutes INTEGER NOT NULL,
			stars_spent INTEGER NOT NULL,
			idempotency_key VARCHAR(160) NOT NULL UNIQUE,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_voice_ext_room ON voice_room_extensions(room_id, created_at);`,
		// Label tampilan role grup yang server-driven (dapat diubah dari /admin tanpa update APK).
		// Kolom metadata (JSON object) dicadangkan untuk perluasan masa depan (ikon, deskripsi, tema).
		`CREATE TABLE IF NOT EXISTS group_role_labels (
			role_key VARCHAR(32) PRIMARY KEY,
			display_label VARCHAR(32) NOT NULL,
			display_label_en VARCHAR(32),
			badge_variant VARCHAR(16) NOT NULL DEFAULT 'purple',
			show_in_chat BOOLEAN NOT NULL DEFAULT TRUE,
			sort_order INTEGER NOT NULL DEFAULT 100,
			metadata TEXT NOT NULL DEFAULT '{}',
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL
		);`,
		// Pengaturan dinamis kuota upload harian & keamanan file (dikelola dari /admin/uploads).
		`CREATE TABLE IF NOT EXISTS upload_settings (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			daily_quota_enabled BOOLEAN NOT NULL DEFAULT TRUE,
			daily_max_files INTEGER NOT NULL DEFAULT 100,
			daily_max_mb INTEGER NOT NULL DEFAULT 250,
			exempt_admin BOOLEAN NOT NULL DEFAULT TRUE,
			block_apk_uploads BOOLEAN NOT NULL DEFAULT TRUE,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL
		);`,
		// Sistem Verifikasi Akun (is_verified) — Dual-Track Scalable (5 tabel aditif).
		`CREATE TABLE IF NOT EXISTS verification_settings (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			paid_registration_enabled BOOLEAN NOT NULL DEFAULT FALSE,
			show_free_coming_soon BOOLEAN NOT NULL DEFAULT TRUE,
			show_entry_in_settings BOOLEAN NOT NULL DEFAULT TRUE,
			show_entry_in_profile BOOLEAN NOT NULL DEFAULT TRUE,
			require_admin_review BOOLEAN NOT NULL DEFAULT TRUE,
			renewal_instant_if_unchanged BOOLEAN NOT NULL DEFAULT TRUE,
			require_google_linked BOOLEAN NOT NULL DEFAULT TRUE,
			min_account_age_days INTEGER NOT NULL DEFAULT 7,
			reject_cooldown_hours INTEGER NOT NULL DEFAULT 24,
			review_expiry_days INTEGER NOT NULL DEFAULT 7,
			paid_price_stars INTEGER NOT NULL DEFAULT 150,
			paid_duration_days INTEGER NOT NULL DEFAULT 30,
			verified_play_product_id VARCHAR(64) NOT NULL DEFAULT 'star_verified_30d',
			verified_play_product_stars INTEGER NOT NULL DEFAULT 150,
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS account_verifications (
			user_id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			status VARCHAR(24) NOT NULL DEFAULT 'none',
			source VARCHAR(24) NOT NULL DEFAULT 'paid_star',
			category VARCHAR(24) NOT NULL DEFAULT 'individual',
			verified_at TIMESTAMP NULL,
			verified_until TIMESTAMP NULL,
			approved_display_name VARCHAR(128) NOT NULL DEFAULT '',
			approved_username VARCHAR(64) NOT NULL DEFAULT '',
			last_application_id VARCHAR(64) NOT NULL DEFAULT '',
			last_spend_ledger_id VARCHAR(64) NOT NULL DEFAULT '',
			external_sub_id VARCHAR(128) NOT NULL DEFAULT '',
			revoke_reason TEXT NOT NULL DEFAULT '',
			revoked_by VARCHAR(64) NOT NULL DEFAULT '',
			revoked_at TIMESTAMP NULL,
			reminder_h3_sent_at TIMESTAMP NULL,
			cooldown_until TIMESTAMP NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_account_verifications_status_until ON account_verifications(status, verified_until);`,
		`CREATE INDEX IF NOT EXISTS idx_account_verifications_h3_reminder ON account_verifications(status, reminder_h3_sent_at, verified_until);`,
		`CREATE TABLE IF NOT EXISTS verification_applications (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			user_id VARCHAR(64) NOT NULL,
			kind VARCHAR(24) NOT NULL DEFAULT 'paid_initial',
			track VARCHAR(24) NOT NULL DEFAULT 'paid_star',
			status VARCHAR(24) NOT NULL DEFAULT 'pending_review',
			category VARCHAR(24) NOT NULL DEFAULT 'individual',
			evidence_json TEXT NOT NULL DEFAULT '[]',
			applicant_note TEXT NOT NULL DEFAULT '',
			stars_amount INTEGER NOT NULL DEFAULT 0,
			duration_days INTEGER NOT NULL DEFAULT 30,
			escrow_id VARCHAR(64) NOT NULL DEFAULT '',
			prev_display_name VARCHAR(128) NOT NULL DEFAULT '',
			new_display_name VARCHAR(128) NOT NULL DEFAULT '',
			prev_username VARCHAR(64) NOT NULL DEFAULT '',
			new_username VARCHAR(64) NOT NULL DEFAULT '',
			reviewed_by VARCHAR(64) NOT NULL DEFAULT '',
			review_note TEXT NOT NULL DEFAULT '',
			reviewed_at TIMESTAMP NULL,
			expires_at TIMESTAMP NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_verification_apps_status_created ON verification_applications(status, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_verification_apps_user_created ON verification_applications(user_id, created_at DESC);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_verification_apps_one_pending_per_user ON verification_applications(user_id) WHERE status = 'pending_review';`,
		`CREATE INDEX IF NOT EXISTS idx_verification_apps_status_expires ON verification_applications(status, expires_at);`,
		`CREATE TABLE IF NOT EXISTS verification_reviewers (
			user_id VARCHAR(64) PRIMARY KEY,
			active BOOLEAN NOT NULL DEFAULT TRUE,
			granted_by VARCHAR(64) NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS verification_audit_logs (
			id VARCHAR(64) PRIMARY KEY,
			tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
			target_user_id VARCHAR(64) NOT NULL,
			actor_user_id VARCHAR(64) NOT NULL,
			action VARCHAR(32) NOT NULL,
			application_id VARCHAR(64) NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			meta_json TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_verification_audit_created ON verification_audit_logs(created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_verification_audit_target ON verification_audit_logs(target_user_id, created_at DESC);`,
		// Fitur Stiker Chat (Gratis & PRO) v1
		`CREATE TABLE IF NOT EXISTS sticker_packs (
			id VARCHAR(64) PRIMARY KEY,
			slug VARCHAR(80) NOT NULL UNIQUE,
			name VARCHAR(120) NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			cover_url TEXT NOT NULL DEFAULT '',
			access_tier VARCHAR(16) NOT NULL DEFAULT 'free',
			source_type VARCHAR(16) NOT NULL DEFAULT 'official',
			creator_id VARCHAR(64) NOT NULL DEFAULT '',
			price_stars INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_active BOOLEAN NOT NULL DEFAULT FALSE,
			created_by VARCHAR(64) NOT NULL DEFAULT '',
			updated_by VARCHAR(64) NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_sticker_packs_active_order ON sticker_packs(is_active, access_tier, sort_order);`,
		`CREATE TABLE IF NOT EXISTS stickers (
			id VARCHAR(64) PRIMARY KEY,
			pack_id VARCHAR(64) NOT NULL,
			image_url TEXT NOT NULL,
			media_format VARCHAR(16) NOT NULL DEFAULT 'static',
			audio_url TEXT NOT NULL DEFAULT '',
			mime_type VARCHAR(32) NOT NULL DEFAULT 'image/webp',
			emoji_tag VARCHAR(16) NOT NULL DEFAULT '',
			width INTEGER NOT NULL DEFAULT 512,
			height INTEGER NOT NULL DEFAULT 512,
			file_size BIGINT NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMP NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_stickers_pack_sort ON stickers(pack_id, is_active, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_stickers_image_url ON stickers(image_url);`,
		`CREATE TABLE IF NOT EXISTS user_favorite_stickers (
			user_id VARCHAR(64) NOT NULL,
			sticker_id VARCHAR(64) NOT NULL,
			created_at TIMESTAMP NOT NULL,
			PRIMARY KEY (user_id, sticker_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_user_fav_stickers_user_created ON user_favorite_stickers(user_id, created_at DESC);`,
	}

	for _, query := range migrations {
		if _, err := s.db.Exec(query); err != nil {
			return fmt.Errorf("gagal eksekusi migrasi (%s): %w", query, err)
		}
	}

	if err := s.migrateStorageStatus(); err != nil {
		return fmt.Errorf("migrasi status penyimpanan: %w", err)
	}

	if s.driverName == "postgres" {
		if _, err := s.db.Exec(`ALTER TABLE group_role_labels ADD COLUMN IF NOT EXISTS display_label_en VARCHAR(32)`); err != nil {
			return fmt.Errorf("gagal menambahkan display_label_en: %w", err)
		}
	} else {
		if _, err := s.db.Exec(`ALTER TABLE group_role_labels ADD COLUMN display_label_en VARCHAR(32)`); err != nil &&
			!strings.Contains(err.Error(), "duplicate column name: display_label_en") {
			return fmt.Errorf("gagal menambahkan display_label_en: %w", err)
		}
	}

	// Auto-migration non-destruktif untuk kolom status, reply_to, reactions, media, dan public_key di tabel messages & users
	if s.driverName == "postgres" {
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS status_message VARCHAR(255) DEFAULT 'Tersedia untuk mengobrol';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS bio VARCHAR(255) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS role VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS system_role VARCHAR(32) NOT NULL DEFAULT 'user';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_url TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE feed_posts ADD COLUMN IF NOT EXISTS post_type VARCHAR(32) NOT NULL DEFAULT 'standard';`)
		_, _ = s.db.Exec(`ALTER TABLE feed_posts ADD COLUMN IF NOT EXISTS is_pinned BOOLEAN NOT NULL DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE feed_posts ADD COLUMN IF NOT EXISTS metadata TEXT NOT NULL DEFAULT '{}';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_pinned ON feed_posts(tenant_id, is_pinned DESC, created_at DESC);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_created ON feed_posts(tenant_id, post_type, is_pinned DESC, created_at DESC);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_latest ON feed_posts(tenant_id, post_type, created_at DESC);`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS metadata JSONB DEFAULT '{}'::jsonb;`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS is_verified BOOLEAN DEFAULT false;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_is_verified_true ON users(id) WHERE is_verified = TRUE;`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS public_key TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS key_version INTEGER DEFAULT 1;`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS active_device_id TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS status VARCHAR(32) DEFAULT 'sent';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS reply_to_id VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS reply_to_nickname VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS reply_to_content TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS reactions TEXT DEFAULT '[]';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_url TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_type VARCHAR(32) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS file_name VARCHAR(255) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS file_size BIGINT DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_status VARCHAR(32) DEFAULT 'active';`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS cleared_at TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS is_pinned BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS pinned_at TIMESTAMP WITH TIME ZONE DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS deleted_for_users TEXT DEFAULT '[]';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS mentions TEXT DEFAULT '[]';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS is_edited BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS edited_at TIMESTAMP WITH TIME ZONE DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN IF NOT EXISTS is_forwarded BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ALTER COLUMN to_id TYPE VARCHAR(128);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_unread ON messages(room_id, status);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_to_status ON messages(to_id, status);`)

		// Auto-migration Milestone 8.2A & 8.2B: Group Chat Engine, Visibility & Subgroups (PostgreSQL)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS is_public BOOLEAN NOT NULL DEFAULT false;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS group_username VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS parent_id VARCHAR(128) DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS expires_at TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS created_by VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS avatar_url TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS description TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS is_e2ee BOOLEAN DEFAULT false;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS status VARCHAR(32) NOT NULL DEFAULT 'active';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS ai_summary TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS extended_days INTEGER NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS role VARCHAR(32) NOT NULL DEFAULT 'member';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conv_parent ON conversations(parent_id);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conv_members_role ON conversation_members(conversation_id, role);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conv_public ON conversations(is_public, group_username);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_subgroups_active ON conversations(parent_id, expires_at);`)

		// Auto-migration Milestone 1: Multi-Tenancy Scoping (PostgreSQL)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_tenant_username ON users(tenant_id, username);`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conversations_tenant ON conversations(tenant_id);`)
		// Keunikan username grup dijamin di level DB (menutup race check-then-insert)
		_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_conv_group_username ON conversations(tenant_id, LOWER(group_username)) WHERE group_username IS NOT NULL AND group_username <> '';`)
		// Kode tautan pendek grup/subgrup (diberikan malas saat pertama dibagikan); unik di level DB
		_, _ = s.db.Exec(`ALTER TABLE conversation_join_requests ADD COLUMN IF NOT EXISTS invite_link_id VARCHAR(64) DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS short_code VARCHAR(16);`)
		_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_conv_short_code ON conversations(short_code) WHERE short_code IS NOT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE forum_memory_jobs ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_fmj_tenant ON forum_memory_jobs(tenant_id);`)
		_, _ = s.db.Exec(`ALTER TABLE memory_drafts ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_md_tenant ON memory_drafts(tenant_id);`)
		_, _ = s.db.Exec(`ALTER TABLE approved_memories ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_am_tenant ON approved_memories(tenant_id);`)

		// Auto-migration Milestone 3: External Provisioning (PostgreSQL)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS external_user_id VARCHAR(128) DEFAULT '';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_tenant_ext ON users(tenant_id, external_user_id);`)
		_, _ = s.db.Exec(`ALTER TABLE push_subscriptions ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_push_subs_tenant_user ON push_subscriptions(tenant_id, user_id);`)

		// Auto-migration Milestone M-Mobile-10: User Connections & Private Profile (PostgreSQL)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS is_private_account BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_canonical_connection ON user_connections (tenant_id, LEAST(requester_id, receiver_id), GREATEST(requester_id, receiver_id));`)
		// Wuzz Grid: sembunyikan hasil dari papan teman dan grup (tabel game_settings sudah ada di produksi sejak 25 Okt 2026).
		_, _ = s.db.Exec(`ALTER TABLE game_settings ADD COLUMN IF NOT EXISTS hide_from_social BOOLEAN NOT NULL DEFAULT FALSE;`)
		// Grup berbayar terbuka, permission grup, escrow Star, & generalisasi multi-item (non-destruktif).
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS admin_permissions TEXT DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS muted_until TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS muted_by VARCHAR(64) DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS mute_reason VARCHAR(200) DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE star_ledger ALTER COLUMN kind TYPE VARCHAR(24);`)
		_, _ = s.db.Exec(`ALTER TABLE star_ledger ADD COLUMN IF NOT EXISTS item_type VARCHAR(32) NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE star_ledger ADD COLUMN IF NOT EXISTS item_id VARCHAR(128) NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE creator_earnings ADD COLUMN IF NOT EXISTS item_type VARCHAR(32) NOT NULL DEFAULT 'group_access';`)
		_, _ = s.db.Exec(`ALTER TABLE voice_rooms ADD COLUMN IF NOT EXISTS media_state VARCHAR(16) NOT NULL DEFAULT 'standby';`)
		_, _ = s.db.Exec(`ALTER TABLE voice_rooms ADD COLUMN IF NOT EXISTS media_sleep_at TIMESTAMP NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE voice_rooms ADD COLUMN IF NOT EXISTS last_audio_activity_at TIMESTAMP NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE creator_earnings ADD COLUMN IF NOT EXISTS item_id VARCHAR(128) NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE creator_earnings ADD COLUMN IF NOT EXISTS dispute_reason TEXT NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE paid_group_creators ADD COLUMN IF NOT EXISTS kyc_verified BOOLEAN NOT NULL DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE paid_group_creators ADD COLUMN IF NOT EXISTS custom_price_max INTEGER DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE paid_group_creators ADD COLUMN IF NOT EXISTS custom_platform_pct INTEGER DEFAULT NULL;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_creator_earnings_buyer_status ON creator_earnings(buyer_id, status, created_at);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_creator_earnings_item ON creator_earnings(item_type, item_id);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_paid_groups_enabled ON paid_groups(enabled, group_id);`)
		// Kuota upload harian per user: kolom aditif file_size pada upload_tickets + indeks agregasi cepat.
		_, _ = s.db.Exec(`ALTER TABLE upload_tickets ADD COLUMN IF NOT EXISTS file_size BIGINT NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_upload_tickets_user_created ON upload_tickets(user_id, created_at);`)
		// Soft-delete 7 hari grup induk + indeks purge permanen (PostgreSQL).
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS deleted_by VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN IF NOT EXISTS purge_after TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conversations_pending_purge ON conversations(status, purge_after);`)
		// Preferensi mute notifikasi per percakapan (terpisah dari muted_until moderasi admin) + indeks mention presisi.
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS notify_muted BOOLEAN NOT NULL DEFAULT FALSE;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_message_mentions_unread ON message_mentions(user_id, room_id, read_at, created_at);`)
	} else {
		// SQLite ALTER TABLE ADD COLUMN
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN status_message VARCHAR(255) DEFAULT 'Tersedia untuk mengobrol';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN bio VARCHAR(255) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN role VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN avatar_url TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN metadata TEXT DEFAULT '{}';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN is_verified BOOLEAN DEFAULT false;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_is_verified_true ON users(id) WHERE is_verified = TRUE;`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN public_key TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN key_version INTEGER DEFAULT 1;`)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN active_device_id TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN status VARCHAR(32) DEFAULT 'sent';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN reply_to_id VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN reply_to_nickname VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN reply_to_content TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN reactions TEXT DEFAULT '[]';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN media_url TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN media_type VARCHAR(32) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN file_name VARCHAR(255) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN file_size BIGINT DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN media_status VARCHAR(32) DEFAULT 'active';`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN cleared_at TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN is_pinned BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN pinned_at DATETIME DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN is_deleted BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN deleted_for_users TEXT DEFAULT '[]';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN mentions TEXT DEFAULT '[]';`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN is_edited BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN edited_at DATETIME DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE messages ADD COLUMN is_forwarded BOOLEAN DEFAULT FALSE;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_unread ON messages(room_id, status);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_to_status ON messages(to_id, status);`)

		// Auto-migration Milestone 8.2A & 8.2B: Group Chat Engine, Visibility & Subgroups (SQLite)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN is_public BOOLEAN NOT NULL DEFAULT false;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN group_username VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN parent_id VARCHAR(128) DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN expires_at TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN created_by VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN avatar_url TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN description TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN is_e2ee BOOLEAN DEFAULT false;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN status VARCHAR(32) NOT NULL DEFAULT 'active';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN ai_summary TEXT DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN extended_days INTEGER NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN role VARCHAR(32) NOT NULL DEFAULT 'member';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conv_parent ON conversations(parent_id);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conv_members_role ON conversation_members(conversation_id, role);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conv_public ON conversations(is_public, group_username);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_subgroups_active ON conversations(parent_id, expires_at);`)

		// Auto-migration Milestone 1: Multi-Tenancy Scoping (SQLite)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_tenant_username ON users(tenant_id, username);`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conversations_tenant ON conversations(tenant_id);`)
		// Keunikan username grup dijamin di level DB (menutup race check-then-insert)
		_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_conv_group_username ON conversations(tenant_id, LOWER(group_username)) WHERE group_username IS NOT NULL AND group_username <> '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_join_requests ADD COLUMN invite_link_id VARCHAR(64) DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN short_code VARCHAR(16);`)
		_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_conv_short_code ON conversations(short_code) WHERE short_code IS NOT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE forum_memory_jobs ADD COLUMN tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_fmj_tenant ON forum_memory_jobs(tenant_id);`)
		_, _ = s.db.Exec(`ALTER TABLE memory_drafts ADD COLUMN tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_md_tenant ON memory_drafts(tenant_id);`)
		_, _ = s.db.Exec(`ALTER TABLE approved_memories ADD COLUMN tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_am_tenant ON approved_memories(tenant_id);`)

		// Auto-migration Milestone 3: External Provisioning (SQLite)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN external_user_id VARCHAR(128) DEFAULT '';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_tenant_ext ON users(tenant_id, external_user_id);`)
		_, _ = s.db.Exec(`ALTER TABLE push_subscriptions ADD COLUMN tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_push_subs_tenant_user ON push_subscriptions(tenant_id, user_id);`)

		// Auto-migration Milestone M-Mobile-9.2: system_role & feed post types (SQLite)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN system_role VARCHAR(32) NOT NULL DEFAULT 'user';`)
		_, _ = s.db.Exec(`ALTER TABLE feed_posts ADD COLUMN post_type VARCHAR(32) NOT NULL DEFAULT 'standard';`)
		_, _ = s.db.Exec(`ALTER TABLE feed_posts ADD COLUMN is_pinned BOOLEAN NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE feed_posts ADD COLUMN metadata TEXT NOT NULL DEFAULT '{}';`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_pinned ON feed_posts(tenant_id, is_pinned DESC, created_at DESC);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_created ON feed_posts(tenant_id, post_type, is_pinned DESC, created_at DESC);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_latest ON feed_posts(tenant_id, post_type, created_at DESC);`)

		// Auto-migration Milestone M-Mobile-10: User Connections & Private Profile (SQLite)
		_, _ = s.db.Exec(`ALTER TABLE users ADD COLUMN is_private_account BOOLEAN DEFAULT 0;`)
		_, _ = s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_canonical_connection ON user_connections (tenant_id, MIN(requester_id, receiver_id), MAX(requester_id, receiver_id));`)
		// Grup berbayar terbuka, permission grup, escrow Star, & generalisasi multi-item (SQLite).
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN admin_permissions TEXT DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN muted_until DATETIME DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN muted_by TEXT DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN mute_reason TEXT DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE star_ledger ADD COLUMN item_type VARCHAR(32) NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE star_ledger ADD COLUMN item_id VARCHAR(128) NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE creator_earnings ADD COLUMN item_type VARCHAR(32) NOT NULL DEFAULT 'group_access';`)
		_, _ = s.db.Exec(`ALTER TABLE creator_earnings ADD COLUMN item_id VARCHAR(128) NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE creator_earnings ADD COLUMN dispute_reason TEXT NOT NULL DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE paid_group_creators ADD COLUMN kyc_verified BOOLEAN NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE paid_group_creators ADD COLUMN custom_price_max INTEGER DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE paid_group_creators ADD COLUMN custom_platform_pct INTEGER DEFAULT NULL;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_creator_earnings_buyer_status ON creator_earnings(buyer_id, status, created_at);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_creator_earnings_item ON creator_earnings(item_type, item_id);`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_paid_groups_enabled ON paid_groups(enabled, group_id);`)
		_, _ = s.db.Exec(`ALTER TABLE game_settings ADD COLUMN hide_from_social BOOLEAN NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`ALTER TABLE voice_rooms ADD COLUMN media_state VARCHAR(16) NOT NULL DEFAULT 'standby';`)
		_, _ = s.db.Exec(`ALTER TABLE voice_rooms ADD COLUMN media_sleep_at TIMESTAMP NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE voice_rooms ADD COLUMN last_audio_activity_at TIMESTAMP NULL;`)
		// Kuota upload harian per user: kolom aditif file_size pada upload_tickets + indeks agregasi cepat (SQLite).
		_, _ = s.db.Exec(`ALTER TABLE upload_tickets ADD COLUMN file_size BIGINT NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_upload_tickets_user_created ON upload_tickets(user_id, created_at);`)
		// Soft-delete 7 hari grup induk + indeks purge permanen (SQLite).
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN deleted_at TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN deleted_by VARCHAR(64) DEFAULT '';`)
		_, _ = s.db.Exec(`ALTER TABLE conversations ADD COLUMN purge_after TIMESTAMP DEFAULT NULL;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_conversations_pending_purge ON conversations(status, purge_after);`)
		// Preferensi mute notifikasi per percakapan (terpisah dari muted_until moderasi admin) + indeks mention presisi (SQLite).
		_, _ = s.db.Exec(`ALTER TABLE conversation_members ADD COLUMN notify_muted INTEGER NOT NULL DEFAULT 0;`)
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_message_mentions_unread ON message_mentions(user_id, room_id, read_at, created_at);`)
	}

	// Auto-seeder tenant default (Milestone 1)
	if err := s.seedDefaultTenant(); err != nil {
		return fmt.Errorf("seeder default tenant gagal: %w", err)
	}
	// Backfill idempoten: pastikan seluruh percakapan direct (1-on-1 DM) lama juga bertanda is_e2ee = TRUE.
	if s.driverName == "postgres" {
		_, _ = s.db.Exec(`UPDATE conversations SET is_e2ee = TRUE WHERE type = 'direct' AND COALESCE(is_e2ee, FALSE) = FALSE`)
	} else {
		_, _ = s.db.Exec(`UPDATE conversations SET is_e2ee = 1 WHERE type = 'direct' AND COALESCE(is_e2ee, 0) = 0`)
	}
	// Backfill sekali jalan: mitra aktif lama ditandai kyc_verified=true (tidak menimpa perubahan admin sesudahnya).
	s.backfillStarCommerceOnce()
	// Seed sekali jalan katalog Gift bawaan Live Streaming (tidak menimpa perubahan/penonaktifan admin sesudahnya).
	if err := s.seedDefaultLiveGiftsOnce(); err != nil {
		return fmt.Errorf("seeder live gifts gagal: %w", err)
	}
	// Schema only. Historical follow/contact data is migrated explicitly while
	// legacy writers are paused; startup must never replay that backfill.
	if err := s.ensureFollowContactSchema(context.Background()); err != nil {
		return fmt.Errorf("follow contact schema gagal: %w", err)
	}

	// Seed singleton verification_settings (id = 1) secara idempoten.
	_, _ = s.db.Exec(rebindQuery(s.driverName, `INSERT INTO verification_settings (id, updated_at) VALUES (1, ?) ON CONFLICT(id) DO NOTHING`), time.Now().UTC())

	log.Printf("🛠️ [Auto-Migration] Tabel 'users' (dengan tenant_id & is_verified), 'tenants', 'tenant_api_keys', 'conversations', 'conversation_members', dan 'messages' berhasil dipastikan ada!")
	return nil
}

func (s *SQLMessageStore) backfillStarCommerceOnce() {
	const markerKey = "_migration_kyc_backfill_v1"
	var existing string
	qCheck := rebindQuery(s.driverName, `SELECT setting_value FROM star_settings WHERE tenant_id = ? AND setting_key = ?`)
	if err := s.db.QueryRow(qCheck, "default", markerKey).Scan(&existing); err == nil && existing != "" {
		return
	}
	now := time.Now().UTC()
	_, _ = s.db.Exec(rebindQuery(s.driverName, `UPDATE paid_group_creators SET kyc_verified = ? WHERE status = 'active' AND kyc_verified = ?`), true, false)
	_, _ = s.db.Exec(rebindQuery(s.driverName, `UPDATE creator_earnings SET item_id = group_id WHERE COALESCE(item_id, '') = '' AND COALESCE(group_id, '') <> ''`))
	_, _ = s.db.Exec(rebindQuery(s.driverName, `INSERT INTO star_settings (tenant_id, setting_key, setting_value, updated_by, updated_at)
		VALUES (?, ?, ?, 'system', ?) ON CONFLICT (tenant_id, setting_key) DO NOTHING`), "default", markerKey, "1", now)
}

// seedDefaultTenant memastikan record tenant 'default' otomatis tersedia di database.
func (s *SQLMessageStore) seedDefaultTenant() error {
	now := time.Now().UTC()
	if s.driverName == "postgres" {
		_, err := s.db.Exec(`
			INSERT INTO tenants (id, name, slug, is_active, created_at, updated_at)
			VALUES ('default', 'Default Tenant', 'default', true, $1, $2)
			ON CONFLICT (id) DO NOTHING;
		`, now, now)
		if err != nil {
			return fmt.Errorf("gagal seeding default tenant (postgres): %w", err)
		}
		return nil
	}

	// SQLite
	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO tenants (id, name, slug, is_active, created_at, updated_at)
		VALUES ('default', 'Default Tenant', 'default', 1, ?, ?);
	`, now, now)
	if err != nil {
		return fmt.Errorf("gagal seeding default tenant (sqlite): %w", err)
	}
	return nil
}

// DB mengembalikan objek *sql.DB mentah untuk digunakan oleh store lain.
func (s *SQLMessageStore) DB() *sql.DB {
	return s.db
}

// DriverName mengembalikan nama driver database.
func (s *SQLMessageStore) DriverName() string {
	return s.driverName
}

// Save menyimpan pesan baru ke database (idempoten via ON CONFLICT / INSERT OR IGNORE).
func (s *SQLMessageStore) Save(msg StoredMessage) error {
	_, err := s.SaveWithResult(msg)
	return err
}

// SaveWithResult menyimpan pesan dengan context timeout 5 detik dan mengembalikan inserted=true bila baris baru benar-benar tersimpan
// (inserted=false menandakan duplikat idempoten yang sudah ada di DB).
func (s *SQLMessageStore) SaveWithResult(msg StoredMessage) (bool, error) {
	if s.dmContactPolicy {
		// Server-authored timeline events never grant a reply exception.
		if msg.FromID == "server" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var tenant string
			if err := s.db.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT tenant_id FROM conversations WHERE id=?`), msg.RoomID).Scan(&tenant); err != nil {
				return false, ErrContactRoom
			}
			if msg.TenantID != "" && msg.TenantID != tenant {
				return false, ErrContactRoom
			}
			return s.insertMessage(ctx, s.db, msg)
		}
		inserted, err := s.saveContactMessages(context.Background(), []StoredMessage{msg}, "")
		return len(inserted) == 1 && inserted[0], err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.insertMessage(ctx, s.db, msg)
}

type messageExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *SQLMessageStore) insertMessage(ctx context.Context, db messageExecutor, msg StoredMessage) (bool, error) {
	status := msg.Status
	if status == "" {
		status = "sent"
	}
	reactions := msg.Reactions
	if reactions == "" {
		reactions = "[]"
	}
	mediaStatus := msg.MediaStatus
	if mediaStatus == "" {
		mediaStatus = "active"
	}
	deletedForUsers := msg.DeletedForUsers
	if deletedForUsers == "" {
		deletedForUsers = "[]"
	}
	mentions := msg.Mentions
	if mentions == "" {
		mentions = "[]"
	}

	var query string
	if s.driverName == "postgres" {
		query = `INSERT INTO messages (id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at)
		         VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23)
		         ON CONFLICT (id) DO NOTHING`
	} else {
		query = `INSERT INTO messages (id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at)
		         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`
	}

	res, err := db.ExecContext(
		ctx,
		query,
		msg.ID,
		msg.RoomID,
		msg.FromID,
		msg.Nickname,
		msg.ToID,
		msg.Content,
		status,
		msg.ReplyToID,
		msg.ReplyToNickname,
		msg.ReplyToContent,
		reactions,
		msg.MediaURL,
		msg.MediaType,
		msg.FileName,
		msg.FileSize,
		mediaStatus,
		msg.IsDeleted,
		deletedForUsers,
		mentions,
		msg.IsEdited,
		msg.EditedAt,
		msg.IsForwarded,
		msg.Timestamp.UTC(),
	)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		var room, sender string
		if err := db.QueryRowContext(ctx, rebindQuery(s.driverName, `SELECT room_id,from_id FROM messages WHERE id=?`), msg.ID).Scan(&room, &sender); err != nil {
			return false, err
		}
		if room != msg.RoomID || sender != msg.FromID {
			return false, ErrMessageScope
		}
	}
	return affected > 0, nil
}

// UpdateMessageStatus memperbarui status tanda terima pesan (sent < delivered < read) secara monotonik.
func (s *SQLMessageStore) UpdateMessageStatus(msgID, roomID, status string) error {
	_, err := s.UpdateMessageStatusForUser(msgID, roomID, "", status)
	return err
}

// UpdateMessageFileName memperbarui kolom file_name pada pesan tertentu (dipakai untuk arsip In-Chat Voice Card).
func (s *SQLMessageStore) UpdateMessageFileName(ctx context.Context, msgID, fileName string) error {
	if msgID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, rebindQuery(s.driverName, `UPDATE messages SET file_name = ? WHERE id = ?`), fileName, msgID)
	return err
}

// UpdateMessageStatusForUser memperbarui status tanda terima pesan secara monotonik (tidak pernah turun pangkat)
// dengan filter opsional actorID (from_id != actorID agar pengirim tidak menandai pesannya sendiri).
// Mengembalikan updated=true hanya jika baris benar-benar berubah.
func (s *SQLMessageStore) UpdateMessageStatusForUser(msgID, roomID, actorID, status string) (bool, error) {
	// Dibatasi ke room_id: keanggotaan diperiksa untuk room itu, jadi pesan di room lain tidak boleh ikut berubah.
	if msgID == "" || roomID == "" {
		return false, nil
	}
	if status != "delivered" && status != "read" {
		return false, nil
	}

	var guard string
	if status == "delivered" {
		// Tolak regresi read/deleted -> delivered; idempoten untuk sent/delivered -> delivered.
		guard = `status NOT IN ('read', 'deleted')`
	} else {
		guard = `status NOT IN ('deleted')`
	}

	var query string
	var args []any
	if actorID != "" {
		if s.driverName == "postgres" {
			query = `UPDATE messages SET status = $1 WHERE id = $2 AND room_id = $3 AND from_id != $4 AND ` + guard
		} else {
			query = `UPDATE messages SET status = ? WHERE id = ? AND room_id = ? AND from_id != ? AND ` + guard
		}
		args = []any{status, msgID, roomID, actorID}
	} else {
		if s.driverName == "postgres" {
			query = `UPDATE messages SET status = $1 WHERE id = $2 AND room_id = $3 AND ` + guard
		} else {
			query = `UPDATE messages SET status = ? WHERE id = ? AND room_id = ? AND ` + guard
		}
		args = []any{status, msgID, roomID}
	}

	res, err := s.db.Exec(query, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ToggleReaction menambah atau menghapus reaksi emoji user terhadap pesan tertentu dalam roomID yang sah.
// Menggunakan transaksi + row lock (FOR UPDATE di Postgres) + filter room_id untuk menutup IDOR lintas ruang dan race JSON.
func (s *SQLMessageStore) ToggleReaction(msgID, roomID, emoji, userID string) (string, error) {
	if msgID == "" || roomID == "" || emoji == "" || userID == "" {
		return "[]", fmt.Errorf("parameter reaksi tidak valid")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return "[]", err
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Ambil reaksi saat ini (wajib cocok id DAN room_id)
	var rawReactions sql.NullString
	var queryGet string
	if s.driverName == "postgres" {
		queryGet = `SELECT reactions FROM messages WHERE id = $1 AND room_id = $2 FOR UPDATE`
	} else {
		queryGet = `SELECT reactions FROM messages WHERE id = ? AND room_id = ?`
	}
	if err := tx.QueryRow(queryGet, msgID, roomID).Scan(&rawReactions); err != nil {
		return "[]", err
	}

	var items []struct {
		Emoji string   `json:"emoji"`
		Users []string `json:"users"`
		Count int      `json:"count"`
	}

	if rawReactions.Valid && rawReactions.String != "" {
		_ = json.Unmarshal([]byte(rawReactions.String), &items)
	}

	// 2. Toggle emoji untuk userID (exact match UUID, tidak butuh EqualFold)
	foundEmoji := false
	var updatedItems []struct {
		Emoji string   `json:"emoji"`
		Users []string `json:"users"`
		Count int      `json:"count"`
	}

	for _, item := range items {
		if item.Emoji == emoji {
			foundEmoji = true
			userExists := false
			var newUsers []string
			for _, u := range item.Users {
				if u == userID {
					userExists = true
				} else {
					newUsers = append(newUsers, u)
				}
			}
			if !userExists {
				newUsers = append(newUsers, userID)
			}
			if len(newUsers) > 0 {
				updatedItems = append(updatedItems, struct {
					Emoji string   `json:"emoji"`
					Users []string `json:"users"`
					Count int      `json:"count"`
				}{
					Emoji: emoji,
					Users: newUsers,
					Count: len(newUsers),
				})
			}
		} else {
			updatedItems = append(updatedItems, item)
		}
	}

	if !foundEmoji {
		updatedItems = append(updatedItems, struct {
			Emoji string   `json:"emoji"`
			Users []string `json:"users"`
			Count int      `json:"count"`
		}{
			Emoji: emoji,
			Users: []string{userID},
			Count: 1,
		})
	}

	bytes, _ := json.Marshal(updatedItems)
	jsonStr := string(bytes)

	// 3. Simpan kembali ke database (wajib cocok id DAN room_id)
	var queryUpdate string
	if s.driverName == "postgres" {
		queryUpdate = `UPDATE messages SET reactions = $1 WHERE id = $2 AND room_id = $3`
	} else {
		queryUpdate = `UPDATE messages SET reactions = ? WHERE id = ? AND room_id = ?`
	}
	if _, err := tx.Exec(queryUpdate, jsonStr, msgID, roomID); err != nil {
		return "[]", err
	}
	if err := tx.Commit(); err != nil {
		return "[]", err
	}
	return jsonStr, nil
}

// MarkRoomMessagesAsRead menandai seluruh pesan di room tertentu yang bukan dikirim oleh excludeUserID sebagai 'read'.
// Menggunakan from_id (UUID) sebagai filter primer — tidak bergantung pada nickname.
func (s *SQLMessageStore) MarkRoomMessagesAsRead(roomID, excludeUserID string) error {
	var query string
	var err error
	if excludeUserID != "" {
		if s.driverName == "postgres" {
			query = `UPDATE messages SET status = 'read' WHERE room_id = $1 AND from_id != $2 AND status != 'read'`
		} else {
			query = `UPDATE messages SET status = 'read' WHERE room_id = ? AND from_id != ? AND status != 'read'`
		}
		_, err = s.db.Exec(query, roomID, excludeUserID)
	} else {
		if s.driverName == "postgres" {
			query = `UPDATE messages SET status = 'read' WHERE room_id = $1 AND status != 'read'`
		} else {
			query = `UPDATE messages SET status = 'read' WHERE room_id = ? AND status != 'read'`
		}
		_, err = s.db.Exec(query, roomID)
	}
	return err
}

// MarkUserMessagesAsDelivered menandai pesan berstatus 'sent' dari pengirim lain menjadi 'delivered'
// HANYA pada percakapan tempat userID terdaftar sebagai anggota (conversation_members).
// Mengembalikan daftar room_id yang terpengaruh.
func (s *SQLMessageStore) MarkUserMessagesAsDelivered(userID string) ([]string, error) {
	if userID == "" {
		return nil, nil
	}

	var querySelect string
	if s.driverName == "postgres" {
		querySelect = `SELECT DISTINCT m.room_id
		               FROM messages m
		               JOIN conversation_members cm ON cm.conversation_id = m.room_id AND cm.user_id = $1
		               WHERE m.from_id != $1 AND m.status = 'sent'`
	} else {
		querySelect = `SELECT DISTINCT m.room_id
		               FROM messages m
		               JOIN conversation_members cm ON cm.conversation_id = m.room_id AND cm.user_id = ?
		               WHERE m.from_id != ? AND m.status = 'sent'`
	}

	var rows *sql.Rows
	var err error
	if s.driverName == "postgres" {
		rows, err = s.db.Query(querySelect, userID)
	} else {
		rows, err = s.db.Query(querySelect, userID, userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roomIDs []string
	for rows.Next() {
		var rID string
		if err := rows.Scan(&rID); err == nil && rID != "" {
			roomIDs = append(roomIDs, rID)
		}
	}

	if len(roomIDs) == 0 {
		return nil, nil
	}

	var queryUpdate string
	if s.driverName == "postgres" {
		queryUpdate = `UPDATE messages SET status = 'delivered'
		               WHERE from_id != $1 AND status = 'sent'
		                 AND room_id IN (SELECT conversation_id FROM conversation_members WHERE user_id = $1)`
		_, err = s.db.Exec(queryUpdate, userID)
	} else {
		queryUpdate = `UPDATE messages SET status = 'delivered'
		               WHERE from_id != ? AND status = 'sent'
		                 AND room_id IN (SELECT conversation_id FROM conversation_members WHERE user_id = ?)`
		_, err = s.db.Exec(queryUpdate, userID, userID)
	}
	return roomIDs, err
}

// GetRoomHistory mengambil riwayat pesan dalam suatu room/percakapan (default).
func (s *SQLMessageStore) GetRoomHistory(roomID string, limit int) ([]StoredMessage, error) {
	return s.GetRoomHistoryForUser(roomID, "", limit)
}

const historyOuterSelect = `
			SELECT sub.id, sub.room_id, sub.from_id, sub.from_nickname, sub.to_id, sub.content,
			       COALESCE(sub.status, 'sent'), COALESCE(sub.reply_to_id, ''), COALESCE(sub.reply_to_nickname, ''), COALESCE(sub.reply_to_content, ''), COALESCE(sub.reactions, '[]'),
			       COALESCE(sub.media_url, ''), COALESCE(sub.media_type, ''), COALESCE(sub.file_name, ''), COALESCE(sub.file_size, 0), COALESCE(sub.media_status, 'active'),
			       COALESCE(sub.is_deleted, FALSE), COALESCE(sub.deleted_for_users, '[]'), COALESCE(sub.mentions, '[]'),
			       COALESCE(sub.is_edited, FALSE), sub.edited_at, COALESCE(sub.is_forwarded, FALSE), sub.created_at,
			       COALESCE(u.avatar_url, ''), COALESCE(u.is_verified, FALSE), COALESCE(u.username, ''),
			       CASE
			           WHEN COALESCE(conv.type, '') = 'direct' THEN ''
			           WHEN COALESCE(sender_cm.role, '') NOT IN ('', 'member') THEN sender_cm.role
			           WHEN COALESCE(parent_cm.role, '') <> '' THEN parent_cm.role
			           ELSE COALESCE(sender_cm.role, '')
			       END
			FROM (`

const historyOuterJoins = `
			) sub
			LEFT JOIN users u ON sub.from_id = u.id
			LEFT JOIN conversations conv ON conv.id = sub.room_id
			LEFT JOIN conversation_members sender_cm ON sender_cm.conversation_id = sub.room_id AND sender_cm.user_id = sub.from_id
			LEFT JOIN conversation_members parent_cm ON conv.parent_id IS NOT NULL AND conv.parent_id <> '' AND parent_cm.conversation_id = conv.parent_id AND parent_cm.user_id = sub.from_id
			ORDER BY sub.created_at ASC;`

func scanHistoryRows(rows *sql.Rows, userID, label string) ([]StoredMessage, error) {
	var history []StoredMessage
	for rows.Next() {
		var m StoredMessage
		var createdAt time.Time
		var status, replyToID, replyToNickname, replyToContent, reactions string
		var mediaURL, mediaType, fileName, mediaStatus string
		var fileSize int64
		var isDeleted bool
		var deletedForUsers, mentions string

		if err := rows.Scan(
			&m.ID,
			&m.RoomID,
			&m.FromID,
			&m.Nickname,
			&m.ToID,
			&m.Content,
			&status,
			&replyToID,
			&replyToNickname,
			&replyToContent,
			&reactions,
			&mediaURL,
			&mediaType,
			&fileName,
			&fileSize,
			&mediaStatus,
			&isDeleted,
			&deletedForUsers,
			&mentions,
			&m.IsEdited,
			&m.EditedAt,
			&m.IsForwarded,
			&createdAt,
			&m.AvatarURL,
			&m.IsVerified,
			&m.SenderUsername,
			&m.SenderRole,
		); err != nil {
			return nil, fmt.Errorf("gagal scan baris %s: %w", label, err)
		}

		// Filter pesan jika user telah menghapus untuk diri sendiri (Delete for Me)
		if userID != "" && deletedForUsers != "" && deletedForUsers != "[]" {
			var delUsers []string
			if err := json.Unmarshal([]byte(deletedForUsers), &delUsers); err == nil {
				skip := false
				for _, u := range delUsers {
					if u == userID {
						skip = true
						break
					}
				}
				if skip {
					continue
				}
			}
		}

		m.Status = status
		m.ReplyToID = replyToID
		m.ReplyToNickname = replyToNickname
		m.ReplyToContent = replyToContent
		m.Reactions = reactions
		m.MediaURL = mediaURL
		m.MediaType = mediaType
		m.FileName = fileName
		m.FileSize = fileSize
		m.MediaStatus = mediaStatus
		m.IsDeleted = isDeleted
		m.DeletedForUsers = deletedForUsers
		m.Mentions = mentions
		m.Timestamp = createdAt.UTC()
		history = append(history, m)
	}

	if history == nil {
		history = []StoredMessage{}
	}
	return history, nil
}

// GetSenderEffectiveRole mengambil role pengirim di room grup/sub-grup (mewarisi role grup induk jika di sub-grup hanya 'member').
// Mengembalikan "" untuk percakapan 1-on-1 (direct) atau jika bukan anggota.
func (s *SQLMessageStore) GetSenderEffectiveRole(roomID, userID string) (string, error) {
	if roomID == "" || userID == "" {
		return "", nil
	}
	var query string
	if s.driverName == "postgres" {
		query = `
			SELECT CASE
				WHEN COALESCE(conv.type, '') = 'direct' THEN ''
				WHEN COALESCE(sender_cm.role, '') NOT IN ('', 'member') THEN sender_cm.role
				WHEN COALESCE(parent_cm.role, '') <> '' THEN parent_cm.role
				ELSE COALESCE(sender_cm.role, '')
			END
			FROM conversations conv
			LEFT JOIN conversation_members sender_cm ON sender_cm.conversation_id = conv.id AND sender_cm.user_id = $1
			LEFT JOIN conversation_members parent_cm ON conv.parent_id IS NOT NULL AND conv.parent_id <> '' AND parent_cm.conversation_id = conv.parent_id AND parent_cm.user_id = $1
			WHERE conv.id = $2;`
	} else {
		query = `
			SELECT CASE
				WHEN COALESCE(conv.type, '') = 'direct' THEN ''
				WHEN COALESCE(sender_cm.role, '') NOT IN ('', 'member') THEN sender_cm.role
				WHEN COALESCE(parent_cm.role, '') <> '' THEN parent_cm.role
				ELSE COALESCE(sender_cm.role, '')
			END
			FROM conversations conv
			LEFT JOIN conversation_members sender_cm ON sender_cm.conversation_id = conv.id AND sender_cm.user_id = ?
			LEFT JOIN conversation_members parent_cm ON conv.parent_id IS NOT NULL AND conv.parent_id <> '' AND parent_cm.conversation_id = conv.parent_id AND parent_cm.user_id = ?
			WHERE conv.id = ?;`
	}
	var role string
	var err error
	if s.driverName == "postgres" {
		err = s.db.QueryRow(query, userID, roomID).Scan(&role)
	} else {
		err = s.db.QueryRow(query, userID, userID, roomID).Scan(&role)
	}
	if err == sql.ErrNoRows {
		return "", nil
	}
	return role, err
}

// GetRoomHistoryForUser mengambil riwayat pesan dalam suatu room yang difilter berdasarkan cleared_at milik userID (jika ada).
func (s *SQLMessageStore) GetRoomHistoryForUser(roomID, userID string, limit int) ([]StoredMessage, error) {
	if limit <= 0 {
		limit = 50
	}

	var query string
	var rows *sql.Rows
	var err error

	if userID != "" {
		if s.driverName == "postgres" {
			query = historyOuterSelect + `
				SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, m.status, m.reply_to_id, m.reply_to_nickname, m.reply_to_content, m.reactions, m.media_url, m.media_type, m.file_name, m.file_size, m.media_status, m.is_deleted, m.deleted_for_users, m.mentions, m.is_edited, m.edited_at, m.is_forwarded, m.created_at
				FROM messages m
				LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = $1
				WHERE m.room_id = $2
				  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
				ORDER BY m.created_at DESC
				LIMIT $3` + historyOuterJoins
			rows, err = s.db.Query(query, userID, roomID, limit)
		} else {
			query = historyOuterSelect + `
				SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, m.status, m.reply_to_id, m.reply_to_nickname, m.reply_to_content, m.reactions, m.media_url, m.media_type, m.file_name, m.file_size, m.media_status, m.is_deleted, m.deleted_for_users, m.mentions, m.is_edited, m.edited_at, m.is_forwarded, m.created_at
				FROM messages m
				LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = ?
				WHERE m.room_id = ?
				  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
				ORDER BY m.created_at DESC
				LIMIT ?` + historyOuterJoins
			rows, err = s.db.Query(query, userID, roomID, limit)
		}
	} else {
		if s.driverName == "postgres" {
			query = historyOuterSelect + `
				SELECT id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at
				FROM messages
				WHERE room_id = $1
				ORDER BY created_at DESC
				LIMIT $2` + historyOuterJoins
			rows, err = s.db.Query(query, roomID, limit)
		} else {
			query = historyOuterSelect + `
				SELECT id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at
				FROM messages
				WHERE room_id = ?
				ORDER BY created_at DESC
				LIMIT ?` + historyOuterJoins
			rows, err = s.db.Query(query, roomID, limit)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("gagal query history: %w", err)
	}
	defer rows.Close()

	return scanHistoryRows(rows, userID, "history")
}

// GetRoomHistorySince mengambil riwayat pesan dalam suatu room yang lebih baru dari timestamp since (delta sync).
func (s *SQLMessageStore) GetRoomHistorySince(roomID, userID string, since time.Time, limit int) ([]StoredMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}

	var query string
	var rows *sql.Rows
	var err error

	if userID != "" {
		if s.driverName == "postgres" {
			query = historyOuterSelect + `
				SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, m.status, m.reply_to_id, m.reply_to_nickname, m.reply_to_content, m.reactions, m.media_url, m.media_type, m.file_name, m.file_size, m.media_status, m.is_deleted, m.deleted_for_users, m.mentions, m.is_edited, m.edited_at, m.is_forwarded, m.created_at
				FROM messages m
				LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = $1
				WHERE m.room_id = $2
				  AND m.created_at > $3
				  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
				ORDER BY m.created_at ASC
				LIMIT $4` + historyOuterJoins
			rows, err = s.db.Query(query, userID, roomID, since, limit)
		} else {
			query = historyOuterSelect + `
				SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, m.status, m.reply_to_id, m.reply_to_nickname, m.reply_to_content, m.reactions, m.media_url, m.media_type, m.file_name, m.file_size, m.media_status, m.is_deleted, m.deleted_for_users, m.mentions, m.is_edited, m.edited_at, m.is_forwarded, m.created_at
				FROM messages m
				LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = ?
				WHERE m.room_id = ?
				  AND m.created_at > ?
				  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
				ORDER BY m.created_at ASC
				LIMIT ?` + historyOuterJoins
			rows, err = s.db.Query(query, userID, roomID, since, limit)
		}
	} else {
		if s.driverName == "postgres" {
			query = historyOuterSelect + `
				SELECT id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at
				FROM messages
				WHERE room_id = $1
				  AND created_at > $2
				ORDER BY created_at ASC
				LIMIT $3` + historyOuterJoins
			rows, err = s.db.Query(query, roomID, since, limit)
		} else {
			query = historyOuterSelect + `
				SELECT id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at
				FROM messages
				WHERE room_id = ?
				  AND created_at > ?
				ORDER BY created_at ASC
				LIMIT ?` + historyOuterJoins
			rows, err = s.db.Query(query, roomID, since, limit)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("gagal query history since: %w", err)
	}
	defer rows.Close()

	return scanHistoryRows(rows, userID, "history since")
}

// GetRoomHistoryBefore mengambil riwayat pesan dalam suatu room yang dibuat sebelum timestamp before (reverse infinite scroll/pagination).
func (s *SQLMessageStore) GetRoomHistoryBefore(roomID, userID string, before time.Time, limit int) ([]StoredMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	var query string
	var rows *sql.Rows
	var err error

	if userID != "" {
		if s.driverName == "postgres" {
			query = historyOuterSelect + `
				SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, m.status, m.reply_to_id, m.reply_to_nickname, m.reply_to_content, m.reactions, m.media_url, m.media_type, m.file_name, m.file_size, m.media_status, m.is_deleted, m.deleted_for_users, m.mentions, m.is_edited, m.edited_at, m.is_forwarded, m.created_at
				FROM messages m
				LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = $1
				WHERE m.room_id = $2
				  AND m.created_at < $3
				  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
				ORDER BY m.created_at DESC
				LIMIT $4` + historyOuterJoins
			rows, err = s.db.Query(query, userID, roomID, before, limit)
		} else {
			query = historyOuterSelect + `
				SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, m.status, m.reply_to_id, m.reply_to_nickname, m.reply_to_content, m.reactions, m.media_url, m.media_type, m.file_name, m.file_size, m.media_status, m.is_deleted, m.deleted_for_users, m.mentions, m.is_edited, m.edited_at, m.is_forwarded, m.created_at
				FROM messages m
				LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = ?
				WHERE m.room_id = ?
				  AND m.created_at < ?
				  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
				ORDER BY m.created_at DESC
				LIMIT ?` + historyOuterJoins
			rows, err = s.db.Query(query, userID, roomID, before, limit)
		}
	} else {
		if s.driverName == "postgres" {
			query = historyOuterSelect + `
				SELECT id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at
				FROM messages
				WHERE room_id = $1
				  AND created_at < $2
				ORDER BY created_at DESC
				LIMIT $3` + historyOuterJoins
			rows, err = s.db.Query(query, roomID, before, limit)
		} else {
			query = historyOuterSelect + `
				SELECT id, room_id, from_id, from_nickname, to_id, content, status, reply_to_id, reply_to_nickname, reply_to_content, reactions, media_url, media_type, file_name, file_size, media_status, is_deleted, deleted_for_users, mentions, is_edited, edited_at, is_forwarded, created_at
				FROM messages
				WHERE room_id = ?
				  AND created_at < ?
				ORDER BY created_at DESC
				LIMIT ?` + historyOuterJoins
			rows, err = s.db.Query(query, roomID, before, limit)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("gagal query history before: %w", err)
	}
	defer rows.Close()

	return scanHistoryRows(rows, userID, "history before")
}

// GetMessageByID mengambil record pesan tunggal berdasarkan ID.
func (s *SQLMessageStore) GetMessageByID(msgID string) (*StoredMessage, error) {
	var query string
	if s.driverName == "postgres" {
		query = `SELECT id, room_id, from_id, from_nickname, to_id, content, 
		                COALESCE(status, 'sent'), COALESCE(reply_to_id, ''), COALESCE(reply_to_nickname, ''), COALESCE(reply_to_content, ''), COALESCE(reactions, '[]'),
		                COALESCE(media_url, ''), COALESCE(media_type, ''), COALESCE(file_name, ''), COALESCE(file_size, 0), COALESCE(media_status, 'active'),
		                COALESCE(is_deleted, FALSE), COALESCE(deleted_for_users, '[]'), COALESCE(mentions, '[]'),
		                COALESCE(is_edited, FALSE), edited_at, COALESCE(is_forwarded, FALSE), created_at
		         FROM messages WHERE id = $1`
	} else {
		query = `SELECT id, room_id, from_id, from_nickname, to_id, content, 
		                COALESCE(status, 'sent'), COALESCE(reply_to_id, ''), COALESCE(reply_to_nickname, ''), COALESCE(reply_to_content, ''), COALESCE(reactions, '[]'),
		                COALESCE(media_url, ''), COALESCE(media_type, ''), COALESCE(file_name, ''), COALESCE(file_size, 0), COALESCE(media_status, 'active'),
		                COALESCE(is_deleted, FALSE), COALESCE(deleted_for_users, '[]'), COALESCE(mentions, '[]'),
		                COALESCE(is_edited, FALSE), edited_at, COALESCE(is_forwarded, FALSE), created_at
		         FROM messages WHERE id = ?`
	}

	var m StoredMessage
	var createdAt time.Time
	var status, replyToID, replyToNickname, replyToContent, reactions string
	var mediaURL, mediaType, fileName, mediaStatus string
	var fileSize int64
	var isDeleted bool
	var deletedForUsers, mentions string

	err := s.db.QueryRow(query, msgID).Scan(
		&m.ID,
		&m.RoomID,
		&m.FromID,
		&m.Nickname,
		&m.ToID,
		&m.Content,
		&status,
		&replyToID,
		&replyToNickname,
		&replyToContent,
		&reactions,
		&mediaURL,
		&mediaType,
		&fileName,
		&fileSize,
		&mediaStatus,
		&isDeleted,
		&deletedForUsers,
		&mentions,
		&m.IsEdited,
		&m.EditedAt,
		&m.IsForwarded,
		&createdAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("pesan tidak ditemukan")
		}
		return nil, err
	}

	m.Status = status
	m.ReplyToID = replyToID
	m.ReplyToNickname = replyToNickname
	m.ReplyToContent = replyToContent
	m.Reactions = reactions
	m.MediaURL = mediaURL
	m.MediaType = mediaType
	m.FileName = fileName
	m.FileSize = fileSize
	m.MediaStatus = mediaStatus
	m.IsDeleted = isDeleted
	m.DeletedForUsers = deletedForUsers
	m.Mentions = mentions
	m.Timestamp = createdAt.UTC()
	return &m, nil
}

// DeleteMessage menghapus pesan (untuk saya saja atau untuk semua orang).
// Ownership check HANYA menggunakan userID (users.id UUID) — bukan display_name/nickname.
func (s *SQLMessageStore) DeleteMessage(msgID, userID string, deleteForEveryone bool) (*StoredMessage, error) {
	msg, err := s.GetMessageByID(msgID)
	if err != nil {
		return nil, err
	}

	if deleteForEveryone {
		// Validasi kepemilikan pesan: HANYA berdasarkan from_id (UUID)
		if msg.FromID == "" || msg.FromID != userID {
			return nil, fmt.Errorf("hanya pengirim yang dapat menghapus pesan untuk semua orang")
		}
		// Validasi usia pesan <= 60 detik (1 menit)
		if time.Since(msg.Timestamp) > 60*time.Second {
			return nil, fmt.Errorf("pesan sudah lebih dari 1 menit dan tidak dapat dihapus untuk semua orang")
		}

		var query string
		if s.driverName == "postgres" {
			query = `UPDATE messages 
			         SET content = '🚫 Pesan ini telah dihapus', 
			             media_url = '', media_type = '', file_name = '', file_size = 0, 
			             reactions = '[]', is_deleted = TRUE 
			         WHERE id = $1`
		} else {
			query = `UPDATE messages 
			         SET content = '🚫 Pesan ini telah dihapus', 
			             media_url = '', media_type = '', file_name = '', file_size = 0, 
			             reactions = '[]', is_deleted = TRUE 
			         WHERE id = ?`
		}
		if _, err := s.db.Exec(query, msgID); err != nil {
			return nil, err
		}
		_ = s.UnpinMessage(msg.RoomID, msgID)
		msg.Content = "🚫 Pesan ini telah dihapus"
		msg.MediaURL = ""
		msg.MediaType = ""
		msg.FileName = ""
		msg.FileSize = 0
		msg.Reactions = "[]"
		msg.IsDeleted = true
		return msg, nil
	} else {
		// Hapus untuk saya saja: tambahkan userID ke deleted_for_users
		var deletedUsers []string
		if msg.DeletedForUsers != "" && msg.DeletedForUsers != "[]" {
			_ = json.Unmarshal([]byte(msg.DeletedForUsers), &deletedUsers)
		}
		alreadyDeleted := false
		for _, u := range deletedUsers {
			if u == userID {
				alreadyDeleted = true
				break
			}
		}
		if !alreadyDeleted {
			deletedUsers = append(deletedUsers, userID)
		}
		bytes, _ := json.Marshal(deletedUsers)
		jsonStr := string(bytes)

		var query string
		if s.driverName == "postgres" {
			query = `UPDATE messages SET deleted_for_users = $1 WHERE id = $2`
		} else {
			query = `UPDATE messages SET deleted_for_users = ? WHERE id = ?`
		}
		if _, err := s.db.Exec(query, jsonStr, msgID); err != nil {
			return nil, err
		}
		msg.DeletedForUsers = jsonStr
		return msg, nil
	}
}

// DeleteMessageAsModerator menghapus pesan grup/forum oleh Creator/Admin tanpa batas 60 detik.
func (s *SQLMessageStore) DeleteMessageAsModerator(msgID, replacementText string) (*StoredMessage, error) {
	msg, err := s.GetMessageByID(msgID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(replacementText) == "" {
		replacementText = "🚫 Pesan ini dihapus oleh Admin"
	}
	var query string
	if s.driverName == "postgres" {
		query = `UPDATE messages
		         SET content = $1,
		             media_url = '', media_type = '', file_name = '', file_size = 0,
		             reactions = '[]', is_deleted = TRUE
		         WHERE id = $2`
	} else {
		query = `UPDATE messages
		         SET content = ?,
		             media_url = '', media_type = '', file_name = '', file_size = 0,
		             reactions = '[]', is_deleted = TRUE
		         WHERE id = ?`
	}
	if _, err := s.db.Exec(query, replacementText, msgID); err != nil {
		return nil, err
	}
	_ = s.UnpinMessage(msg.RoomID, msgID)
	msg.Content = replacementText
	msg.MediaURL = ""
	msg.MediaType = ""
	msg.FileName = ""
	msg.FileSize = 0
	msg.Reactions = "[]"
	msg.IsDeleted = true
	return msg, nil
}

// EditMessage mengedit isi pesan yang sudah terkirim dalam batas window 15 menit.
// Ownership check HANYA menggunakan userID (users.id UUID) — hanya pengirim yang dapat mengedit.
func (s *SQLMessageStore) EditMessage(msgID, userID, newContent string) (*StoredMessage, error) {
	msg, err := s.GetMessageByID(msgID)
	if err != nil || msg == nil {
		return nil, fmt.Errorf("pesan tidak ditemukan")
	}

	// Validasi kepemilikan pesan: HANYA berdasarkan from_id (UUID)
	if msg.FromID == "" || msg.FromID != userID {
		return nil, fmt.Errorf("hanya pengirim yang dapat mengedit pesan ini")
	}

	// Validasi pesan tidak terhapus
	if msg.IsDeleted {
		return nil, fmt.Errorf("pesan yang telah dihapus tidak dapat diedit")
	}

	// Validasi pesan bukan media
	if msg.MediaURL != "" {
		return nil, fmt.Errorf("pesan media tidak dapat diedit")
	}

	// Validasi window waktu <= 15 menit (900 detik)
	if time.Since(msg.Timestamp) > 15*time.Minute {
		return nil, fmt.Errorf("pesan sudah lebih dari 15 menit dan tidak dapat diedit")
	}

	newContent = strings.TrimSpace(newContent)
	if newContent == "" {
		return nil, fmt.Errorf("isi pesan baru tidak boleh kosong")
	}

	now := time.Now().UTC()
	var query string
	if s.driverName == "postgres" {
		query = `UPDATE messages SET content = $1, is_edited = TRUE, edited_at = $2 WHERE id = $3`
	} else {
		query = `UPDATE messages SET content = ?, is_edited = TRUE, edited_at = ? WHERE id = ?`
	}

	if _, err := s.db.Exec(query, newContent, now, msgID); err != nil {
		return nil, fmt.Errorf("gagal update pesan: %w", err)
	}

	msg.Content = newContent
	msg.IsEdited = true
	msg.EditedAt = &now
	return msg, nil
}

// ForwardMessage meneruskan pesan ke 1 sampai 5 percakapan target.
// plaintextContent adalah plaintext override dari frontend (sudah di-decrypt dari ciphertext E2EE room asal).
// Jika diisi, digunakan sebagai konten pesan terusan agar tidak menyalin ciphertext antar room yang kuncinya berbeda.
func (s *SQLMessageStore) ForwardMessage(srcMsgID, senderID, senderNickname string, targetRoomIDs []string, plaintextContent string) ([]StoredMessage, error) {
	return s.ForwardMessageForTenant("", srcMsgID, senderID, senderNickname, targetRoomIDs, plaintextContent)
}

func (s *SQLMessageStore) ForwardMessageForTenant(tenant, srcMsgID, senderID, senderNickname string, targetRoomIDs []string, plaintextContent string) ([]StoredMessage, error) {
	if len(targetRoomIDs) == 0 {
		return nil, fmt.Errorf("target_room_ids tidak boleh kosong")
	}
	if len(targetRoomIDs) > 5 {
		return nil, fmt.Errorf("maksimal meneruskan pesan ke 5 percakapan sekaligus")
	}

	srcMsg, err := s.GetMessageByID(srcMsgID)
	if err != nil {
		return nil, fmt.Errorf("pesan sumber tidak ditemukan: %w", err)
	}
	if srcMsg.IsDeleted {
		return nil, fmt.Errorf("tidak dapat meneruskan pesan yang telah dihapus")
	}

	// Tentukan konten pesan terusan:
	// Prioritaskan plaintext dari frontend agar tidak menyalin ciphertext E2EE antar room yang berbeda kunci AES-nya.
	forwardContent := srcMsg.Content
	if strings.TrimSpace(plaintextContent) != "" {
		forwardContent = strings.TrimSpace(plaintextContent)
	}

	forwardContent = feed.ShareReference(forwardContent)
	var forwardedMessages []StoredMessage
	now := time.Now().UTC()

	seenRooms := map[string]bool{}
	for _, targetRoomID := range targetRoomIDs {
		targetRoomID = strings.TrimSpace(targetRoomID)
		if targetRoomID == "" || seenRooms[targetRoomID] {
			continue
		}
		seenRooms[targetRoomID] = true

		newMsg := StoredMessage{
			TenantID:        tenant,
			ID:              uuid.New().String(),
			RoomID:          targetRoomID,
			FromID:          senderID,
			Nickname:        senderNickname,
			ToID:            "",
			Content:         forwardContent,
			Status:          "sent",
			ReplyToID:       "",
			ReplyToNickname: "",
			ReplyToContent:  "",
			Reactions:       "[]",
			MediaURL:        srcMsg.MediaURL,
			MediaType:       srcMsg.MediaType,
			FileName:        srcMsg.FileName,
			FileSize:        srcMsg.FileSize,
			MediaStatus:     srcMsg.MediaStatus,
			IsDeleted:       false,
			DeletedForUsers: "[]",
			Mentions:        "[]",
			IsEdited:        false,
			EditedAt:        nil,
			IsForwarded:     true,
			Timestamp:       now,
		}

		forwardedMessages = append(forwardedMessages, newMsg)
	}

	if s.dmContactPolicy {
		if _, err := s.saveContactMessages(context.Background(), forwardedMessages, srcMsgID); err != nil {
			return nil, err
		}
	} else {
		for _, msg := range forwardedMessages {
			if err := s.Save(msg); err != nil {
				return nil, err
			}
		}
	}
	return forwardedMessages, nil
}

// AcknowledgeMediaDownload mencatat bahwa client telah mengunduh media.
func (s *SQLMessageStore) AcknowledgeMediaDownload(msgID string) (string, string, bool, error) {
	if msgID == "" {
		return "", "", false, nil
	}

	var mediaURL, mediaStatus, roomID, convType sql.NullString
	var queryGet string
	if s.driverName == "postgres" {
		queryGet = `
			SELECT m.media_url, COALESCE(m.media_status, 'active'), COALESCE(m.room_id, ''), COALESCE(c.type, '')
			FROM messages m
			LEFT JOIN conversations c ON m.room_id = c.id
			WHERE m.id = $1`
	} else {
		queryGet = `
			SELECT m.media_url, COALESCE(m.media_status, 'active'), COALESCE(m.room_id, ''), COALESCE(c.type, '')
			FROM messages m
			LEFT JOIN conversations c ON m.room_id = c.id
			WHERE m.id = ?`
	}

	if err := s.db.QueryRow(queryGet, msgID).Scan(&mediaURL, &mediaStatus, &roomID, &convType); err != nil {
		if err == sql.ErrNoRows {
			return "", "", false, nil
		}
		return "", "", false, err
	}

	urlStr := ""
	if mediaURL.Valid {
		urlStr = mediaURL.String
	}
	statusStr := "active"
	if mediaStatus.Valid && mediaStatus.String != "" {
		statusStr = mediaStatus.String
	}

	if urlStr == "" {
		return "", statusStr, false, nil
	}

	roomIDStr := ""
	if roomID.Valid {
		roomIDStr = roomID.String
	}
	cTypeStr := ""
	if convType.Valid {
		cTypeStr = convType.String
	}

	// Cek apakah pesan berada di dalam grup atau subgrup/forum (Shared Media Hub)
	isGroup := cTypeStr == "group" || strings.HasPrefix(roomIDStr, "grp_") || strings.HasPrefix(roomIDStr, "sub_")
	if isGroup {
		// Pada grup dan subgrup/forum, ACK dari salah satu anggota tidak menghapus berkas fisik
		// dan tidak mengubah status pesan menjadi expired agar anggota lain tetap bisa mengunduh.
		return urlStr, statusStr, false, nil
	}

	// Untuk Direct Message (1-on-1), tandai sebagai 'downloaded' dan pertahankan file
	// selama masa retensi 24 jam agar device lain (multi-device) dapat mengunduhnya.
	var queryUpdate string
	if s.driverName == "postgres" {
		queryUpdate = `UPDATE messages SET media_status = 'downloaded' WHERE id = $1 AND COALESCE(media_status, 'active') = 'active'`
	} else {
		queryUpdate = `UPDATE messages SET media_status = 'downloaded' WHERE id = ? AND COALESCE(media_status, 'active') = 'active'`
	}
	_, err := s.db.Exec(queryUpdate, msgID)
	if err != nil {
		return urlStr, statusStr, false, err
	}

	return urlStr, "downloaded", false, nil
}

// GetExpiredMediaMessages mengambil daftar pesan dengan media aktif yang sudah melewati batas retensi hari.
func (s *SQLMessageStore) GetExpiredMediaMessages(retentionDays int) ([]StoredMessage, error) {
	if retentionDays <= 0 {
		return []StoredMessage{}, nil
	}

	var query string
	if s.driverName == "postgres" {
		query = `
		SELECT id, room_id, from_id, from_nickname, to_id, content, 
		       COALESCE(status, 'sent'), COALESCE(reply_to_id, ''), COALESCE(reply_to_nickname, ''), COALESCE(reply_to_content, ''), COALESCE(reactions, '[]'),
		       COALESCE(media_url, ''), COALESCE(media_type, ''), COALESCE(file_name, ''), COALESCE(file_size, 0), COALESCE(media_status, 'active'), created_at
		FROM messages
		WHERE media_url IS NOT NULL AND media_url != '' 
		  AND COALESCE(media_status, 'active') IN ('active', 'downloaded')
		  AND created_at < NOW() - ($1 || ' days')::INTERVAL
		ORDER BY created_at ASC
		LIMIT 100`
	} else {
		query = `
		SELECT id, room_id, from_id, from_nickname, to_id, content, 
		       COALESCE(status, 'sent'), COALESCE(reply_to_id, ''), COALESCE(reply_to_nickname, ''), COALESCE(reply_to_content, ''), COALESCE(reactions, '[]'),
		       COALESCE(media_url, ''), COALESCE(media_type, ''), COALESCE(file_name, ''), COALESCE(file_size, 0), COALESCE(media_status, 'active'), created_at
		FROM messages
		WHERE media_url IS NOT NULL AND media_url != '' 
		  AND COALESCE(media_status, 'active') IN ('active', 'downloaded')
		  AND created_at < datetime('now', '-' || ? || ' days')
		ORDER BY created_at ASC
		LIMIT 100`
	}

	rows, err := s.db.Query(query, retentionDays)
	if err != nil {
		return nil, fmt.Errorf("gagal query expired media: %w", err)
	}
	defer rows.Close()

	var expired []StoredMessage
	for rows.Next() {
		var m StoredMessage
		var createdAt time.Time
		var status, replyToID, replyToNickname, replyToContent, reactions string
		var mediaURL, mediaType, fileName, mediaStatus string
		var fileSize int64
		if err := rows.Scan(
			&m.ID,
			&m.RoomID,
			&m.FromID,
			&m.Nickname,
			&m.ToID,
			&m.Content,
			&status,
			&replyToID,
			&replyToNickname,
			&replyToContent,
			&reactions,
			&mediaURL,
			&mediaType,
			&fileName,
			&fileSize,
			&mediaStatus,
			&createdAt,
		); err != nil {
			return nil, fmt.Errorf("gagal scan expired media: %w", err)
		}
		m.Status = status
		m.ReplyToID = replyToID
		m.ReplyToNickname = replyToNickname
		m.ReplyToContent = replyToContent
		m.Reactions = reactions
		m.MediaURL = mediaURL
		m.MediaType = mediaType
		m.FileName = fileName
		m.FileSize = fileSize
		m.MediaStatus = mediaStatus
		m.Timestamp = createdAt.UTC()
		expired = append(expired, m)
	}

	if expired == nil {
		expired = []StoredMessage{}
	}
	return expired, nil
}

// MarkMediaExpired menandai status media pesan menjadi 'expired'.
func (s *SQLMessageStore) MarkMediaExpired(msgID string) error {
	var query string
	if s.driverName == "postgres" {
		query = `UPDATE messages SET media_status = 'expired' WHERE id = $1`
	} else {
		query = `UPDATE messages SET media_status = 'expired' WHERE id = ?`
	}
	_, err := s.db.Exec(query, msgID)
	return err
}

// PinMessage menyematkan pesan dalam percakapan (maksimal 3 pesan per percakapan).
func (s *SQLMessageStore) PinMessage(convID, msgID, userID string, durationHours int) (*PinnedMessage, error) {
	msg, err := s.GetMessageByID(msgID)
	if err != nil || msg == nil {
		return nil, fmt.Errorf("pesan tidak ditemukan")
	}
	if msg.RoomID != convID {
		return nil, fmt.Errorf("pesan bukan milik percakapan ini")
	}
	if msg.IsDeleted {
		return nil, fmt.Errorf("pesan yang telah dihapus tidak dapat disematkan")
	}

	// Cek apakah pesan sudah ter-pin
	var existingID string
	var checkQuery string
	if s.driverName == "postgres" {
		checkQuery = `SELECT id FROM pinned_messages WHERE conversation_id = $1 AND message_id = $2;`
	} else {
		checkQuery = `SELECT id FROM pinned_messages WHERE conversation_id = ? AND message_id = ?;`
	}
	err = s.db.QueryRow(checkQuery, convID, msgID).Scan(&existingID)
	isAlreadyPinned := (err == nil && existingID != "")

	now := time.Now().UTC()
	var expiresAt *time.Time
	if durationHours > 0 {
		exp := now.Add(time.Duration(durationHours) * time.Hour)
		expiresAt = &exp
	}

	if isAlreadyPinned {
		var updateQuery string
		if s.driverName == "postgres" {
			updateQuery = `UPDATE pinned_messages SET pinned_by = $1, pinned_at = $2, expires_at = $3 WHERE id = $4;`
		} else {
			updateQuery = `UPDATE pinned_messages SET pinned_by = ?, pinned_at = ?, expires_at = ? WHERE id = ?;`
		}
		if _, err := s.db.Exec(updateQuery, userID, now, expiresAt, existingID); err != nil {
			return nil, fmt.Errorf("gagal memperbarui pesan tersemat: %w", err)
		}
		return &PinnedMessage{
			ID:             existingID,
			ConversationID: convID,
			MessageID:      msgID,
			PinnedBy:       userID,
			PinnedAt:       now,
			ExpiresAt:      expiresAt,
			Message:        msg,
		}, nil
	}

	// Enforce max 3 pinned messages: jika sudah 3 atau lebih, unpin yang tertua (FIFO)
	var count int
	var countQuery string
	if s.driverName == "postgres" {
		countQuery = `SELECT COUNT(*) FROM pinned_messages WHERE conversation_id = $1;`
	} else {
		countQuery = `SELECT COUNT(*) FROM pinned_messages WHERE conversation_id = ?;`
	}
	_ = s.db.QueryRow(countQuery, convID).Scan(&count)

	if count >= 3 {
		if s.driverName == "postgres" {
			_, _ = s.db.Exec(`DELETE FROM pinned_messages WHERE id IN (
				SELECT id FROM pinned_messages WHERE conversation_id = $1 ORDER BY pinned_at ASC LIMIT 1
			);`, convID)
		} else {
			_, _ = s.db.Exec(`DELETE FROM pinned_messages WHERE id IN (
				SELECT id FROM pinned_messages WHERE conversation_id = ? ORDER BY pinned_at ASC LIMIT 1
			);`, convID)
		}
	}

	pinID := uuid.New().String()
	var insertQuery string
	if s.driverName == "postgres" {
		insertQuery = `INSERT INTO pinned_messages (id, conversation_id, message_id, pinned_by, pinned_at, expires_at)
		               VALUES ($1, $2, $3, $4, $5, $6);`
	} else {
		insertQuery = `INSERT INTO pinned_messages (id, conversation_id, message_id, pinned_by, pinned_at, expires_at)
		               VALUES (?, ?, ?, ?, ?, ?);`
	}

	if _, err := s.db.Exec(insertQuery, pinID, convID, msgID, userID, now, expiresAt); err != nil {
		return nil, fmt.Errorf("gagal menyematkan pesan: %w", err)
	}

	return &PinnedMessage{
		ID:             pinID,
		ConversationID: convID,
		MessageID:      msgID,
		PinnedBy:       userID,
		PinnedAt:       now,
		ExpiresAt:      expiresAt,
		Message:        msg,
	}, nil
}

// UnpinMessage melepas sematan pesan dalam percakapan.
func (s *SQLMessageStore) UnpinMessage(convID, msgID string) error {
	if s.driverName == "postgres" {
		_, err := s.db.Exec(`DELETE FROM pinned_messages WHERE conversation_id = $1 AND (message_id = $2 OR id = $2);`, convID, msgID)
		return err
	}
	_, err := s.db.Exec(`DELETE FROM pinned_messages WHERE conversation_id = ? AND (message_id = ? OR id = ?);`, convID, msgID, msgID)
	return err
}

// GetPinnedMessages mengambil semua pesan yang disematkan dalam percakapan yang belum kadaluarsa.
func (s *SQLMessageStore) GetPinnedMessages(convID string) ([]PinnedMessage, error) {
	now := time.Now().UTC()
	var query string
	var rows *sql.Rows
	var err error

	if s.driverName == "postgres" {
		query = `SELECT id, conversation_id, message_id, pinned_by, pinned_at, expires_at
		         FROM pinned_messages
		         WHERE conversation_id = $1 AND (expires_at IS NULL OR expires_at > $2)
		         ORDER BY pinned_at DESC
		         LIMIT 3;`
		rows, err = s.db.Query(query, convID, now)
	} else {
		query = `SELECT id, conversation_id, message_id, pinned_by, pinned_at, expires_at
		         FROM pinned_messages
		         WHERE conversation_id = ? AND (expires_at IS NULL OR expires_at > ?)
		         ORDER BY pinned_at DESC
		         LIMIT 3;`
		rows, err = s.db.Query(query, convID, now)
	}

	if err != nil {
		return nil, fmt.Errorf("gagal query pinned messages: %w", err)
	}
	defer rows.Close()

	var pins []PinnedMessage
	for rows.Next() {
		var p PinnedMessage
		var pinnedAt time.Time
		var exp sql.NullTime
		if err := rows.Scan(&p.ID, &p.ConversationID, &p.MessageID, &p.PinnedBy, &pinnedAt, &exp); err != nil {
			continue
		}
		p.PinnedAt = pinnedAt.UTC()
		if exp.Valid {
			t := exp.Time.UTC()
			p.ExpiresAt = &t
		}

		// Ambil data pesan lengkap untuk rendering UI
		if msg, err := s.GetMessageByID(p.MessageID); err == nil && msg != nil {
			if msg.IsDeleted {
				continue
			}
			p.Message = msg
		}

		pins = append(pins, p)
	}

	if pins == nil {
		pins = []PinnedMessage{}
	}
	return pins, nil
}

// escapeLikePattern melakukan escape karakter wildcard LIKE/ILIKE (\, %, _) untuk pencarian literal aman.
func escapeLikePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(q)
}

// SearchMessages mencari riwayat pesan teks dalam suatu room/percakapan.
func (s *SQLMessageStore) SearchMessages(roomID, userID, query string, limit int) ([]StoredMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	searchPattern := "%" + escapeLikePattern(strings.TrimSpace(query)) + "%"

	var sqlQuery string
	var rows *sql.Rows
	var err error

	if userID != "" {
		if s.driverName == "postgres" {
			sqlQuery = `
			SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, 
			       COALESCE(m.status, 'sent'), COALESCE(m.reply_to_id, ''), COALESCE(m.reply_to_nickname, ''), COALESCE(m.reply_to_content, ''), COALESCE(m.reactions, '[]'),
			       COALESCE(m.media_url, ''), COALESCE(m.media_type, ''), COALESCE(m.file_name, ''), COALESCE(m.file_size, 0), COALESCE(m.media_status, 'active'),
			       COALESCE(m.is_deleted, FALSE), COALESCE(m.deleted_for_users, '[]'), COALESCE(m.mentions, '[]'),
			       COALESCE(m.is_edited, FALSE), m.edited_at, COALESCE(m.is_forwarded, FALSE), m.created_at
			FROM messages m
			LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = $1
			WHERE m.room_id = $2
			  AND m.is_deleted = FALSE
			  AND STRPOS(COALESCE(m.deleted_for_users, '[]'), '"' || $1 || '"') = 0
			  AND m.content ILIKE $3 ESCAPE '\'
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			ORDER BY m.created_at DESC
			LIMIT $4;`
			rows, err = s.db.Query(sqlQuery, userID, roomID, searchPattern, limit)
		} else {
			sqlQuery = `
			SELECT m.id, m.room_id, m.from_id, m.from_nickname, m.to_id, m.content, 
			       COALESCE(m.status, 'sent'), COALESCE(m.reply_to_id, ''), COALESCE(m.reply_to_nickname, ''), COALESCE(m.reply_to_content, ''), COALESCE(m.reactions, '[]'),
			       COALESCE(m.media_url, ''), COALESCE(m.media_type, ''), COALESCE(m.file_name, ''), COALESCE(m.file_size, 0), COALESCE(m.media_status, 'active'),
			       COALESCE(m.is_deleted, FALSE), COALESCE(m.deleted_for_users, '[]'), COALESCE(m.mentions, '[]'),
			       COALESCE(m.is_edited, FALSE), m.edited_at, COALESCE(m.is_forwarded, FALSE), m.created_at
			FROM messages m
			LEFT JOIN conversation_members cm ON m.room_id = cm.conversation_id AND cm.user_id = ?
			WHERE m.room_id = ?
			  AND m.is_deleted = FALSE
			  AND INSTR(COALESCE(m.deleted_for_users, '[]'), '"' || ? || '"') = 0
			  AND m.content LIKE ? ESCAPE '\'
			  AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)
			ORDER BY m.created_at DESC
			LIMIT ?;`
			rows, err = s.db.Query(sqlQuery, userID, roomID, userID, searchPattern, limit)
		}
	} else {
		if s.driverName == "postgres" {
			sqlQuery = `
			SELECT id, room_id, from_id, from_nickname, to_id, content, 
			       COALESCE(status, 'sent'), COALESCE(reply_to_id, ''), COALESCE(reply_to_nickname, ''), COALESCE(reply_to_content, ''), COALESCE(reactions, '[]'),
			       COALESCE(media_url, ''), COALESCE(media_type, ''), COALESCE(file_name, ''), COALESCE(file_size, 0), COALESCE(media_status, 'active'),
			       COALESCE(is_deleted, FALSE), COALESCE(deleted_for_users, '[]'), COALESCE(mentions, '[]'),
			       COALESCE(is_edited, FALSE), edited_at, COALESCE(is_forwarded, FALSE), created_at
			FROM messages
			WHERE room_id = $1
			  AND is_deleted = FALSE
			  AND content ILIKE $2 ESCAPE '\'
			ORDER BY created_at DESC
			LIMIT $3;`
			rows, err = s.db.Query(sqlQuery, roomID, searchPattern, limit)
		} else {
			sqlQuery = `
			SELECT id, room_id, from_id, from_nickname, to_id, content, 
			       COALESCE(status, 'sent'), COALESCE(reply_to_id, ''), COALESCE(reply_to_nickname, ''), COALESCE(reply_to_content, ''), COALESCE(reactions, '[]'),
			       COALESCE(media_url, ''), COALESCE(media_type, ''), COALESCE(file_name, ''), COALESCE(file_size, 0), COALESCE(media_status, 'active'),
			       COALESCE(is_deleted, FALSE), COALESCE(deleted_for_users, '[]'), COALESCE(mentions, '[]'),
			       COALESCE(is_edited, FALSE), edited_at, COALESCE(is_forwarded, FALSE), created_at
			FROM messages
			WHERE room_id = ?
			  AND is_deleted = FALSE
			  AND content LIKE ? ESCAPE '\'
			ORDER BY created_at DESC
			LIMIT ?;`
			rows, err = s.db.Query(sqlQuery, roomID, searchPattern, limit)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("gagal mencari pesan: %w", err)
	}
	defer rows.Close()

	var results []StoredMessage
	for rows.Next() {
		var m StoredMessage
		var createdAt time.Time
		var status, replyToID, replyToNickname, replyToContent, reactions string
		var mediaURL, mediaType, fileName, mediaStatus string
		var fileSize int64
		var isDeleted bool
		var deletedForUsers, mentions string

		if err := rows.Scan(
			&m.ID,
			&m.RoomID,
			&m.FromID,
			&m.Nickname,
			&m.ToID,
			&m.Content,
			&status,
			&replyToID,
			&replyToNickname,
			&replyToContent,
			&reactions,
			&mediaURL,
			&mediaType,
			&fileName,
			&fileSize,
			&mediaStatus,
			&isDeleted,
			&deletedForUsers,
			&mentions,
			&m.IsEdited,
			&m.EditedAt,
			&m.IsForwarded,
			&createdAt,
		); err != nil {
			return nil, fmt.Errorf("gagal scan search message: %w", err)
		}

		m.Status = status
		m.ReplyToID = replyToID
		m.ReplyToNickname = replyToNickname
		m.ReplyToContent = replyToContent
		m.Reactions = reactions
		m.MediaURL = mediaURL
		m.MediaType = mediaType
		m.FileName = fileName
		m.FileSize = fileSize
		m.MediaStatus = mediaStatus
		m.IsDeleted = isDeleted
		m.DeletedForUsers = deletedForUsers
		m.Mentions = mentions
		m.Timestamp = createdAt.UTC()

		results = append(results, m)
	}

	if results == nil {
		results = []StoredMessage{}
	}
	return results, nil
}

// Close menutup koneksi pool database.
func (s *SQLMessageStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

var _ MessageStore = (*SQLMessageStore)(nil)
