package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestPostgresUserMetadataColumn(t *testing.T) {
	for _, columnType := range []string{"jsonb", "text"} {
		t.Run(columnType, func(t *testing.T) {
			dsn, ok := pgtest.NewDSN(t)
			if !ok {
				t.Skip("PG_TEST_ADMIN_DSN is not set")
			}
			ms, err := NewSQLMessageStore("postgres", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer ms.Close()

			if columnType == "text" {
				if _, err := ms.db.Exec(`ALTER TABLE users ALTER COLUMN metadata TYPE TEXT USING metadata::text`); err != nil {
					t.Fatal(err)
				}
			}
			var gotType string
			err = ms.db.QueryRow(`SELECT data_type FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'users' AND column_name = 'metadata'`).Scan(&gotType)
			if err != nil {
				t.Fatal(err)
			}
			if gotType != columnType {
				t.Fatalf("metadata type = %q, want %q", gotType, columnType)
			}

			users := NewSQLUserStore(ms.db, "postgres")
			ctx := context.Background()
			user, err := users.Register("meta-user", "Metadata Test Profile", "fixture-test-password")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := users.Authenticate(user.Username, "fixture-test-password"); err != nil {
				t.Fatalf("authenticate: %v", err)
			}
			const externalID = "metadata-test-external-id"
			if _, err := ms.db.Exec(`UPDATE users SET external_user_id = $1, metadata = NULL WHERE id = $2`, externalID, user.ID); err != nil {
				t.Fatal(err)
			}
			withoutMetadata, err := users.GetUserByID(user.ID)
			if err != nil || string(withoutMetadata.Metadata) != "{}" {
				t.Fatalf("load profile with NULL metadata: %v, %v", withoutMetadata, err)
			}

			metadata := json.RawMessage(`{"privacy":{"allow_calls":"friends"},"website":"https://example.test"}`)
			if _, err := users.UpdateProfileExtended(user.ID, "", "", "", "", "", metadata); err != nil {
				t.Fatalf("update metadata: %v", err)
			}

			check := func(lookup string, got *User, err error) {
				t.Helper()
				if err != nil || got == nil {
					t.Fatalf("%s: could not load user: %v", lookup, err)
				}
				var stored struct {
					Privacy struct {
						AllowCalls string `json:"allow_calls"`
					} `json:"privacy"`
					Website string `json:"website"`
				}
				if err := json.Unmarshal(got.Metadata, &stored); err != nil || stored.Privacy.AllowCalls != "friends" || stored.Website != "https://example.test" {
					t.Fatalf("%s: metadata did not round-trip: %s, %v", lookup, got.Metadata, err)
				}
			}
			got, err := users.GetUserByID(user.ID)
			check("ID", got, err)
			got, err = users.GetUserByUsernameWithContext(ctx, user.Username)
			check("username", got, err)
			got, err = users.GetUserByUsernameOrDisplayNameWithContext(ctx, user.DisplayName)
			check("display name", got, err)
			got, err = users.GetByExternalIDWithContext(ctx, externalID)
			check("external ID", got, err)
			matches, err := users.SearchUsersWithContext(ctx, user.Username, "")
			if err != nil || len(matches) != 1 {
				t.Fatalf("search: %d results, %v", len(matches), err)
			}
			check("search", &matches[0], nil)
		})
	}
}
