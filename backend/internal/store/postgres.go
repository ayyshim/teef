package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ayyshim/teef/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

const systemUserID = "00000000-0000-0000-0000-000000000001"

type PostgresPersistence struct {
	pool *pgxpool.Pool
}

func NewPostgresPersistence(ctx context.Context, databaseURL string) (*PostgresPersistence, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	var pingErr error
	for attempt := 0; attempt < 10; attempt++ {
		if pingErr = pool.Ping(ctx); pingErr == nil {
			break
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, fmt.Errorf("ping postgres: %w", ctx.Err())
		case <-time.After(350 * time.Millisecond):
		}
	}
	if pingErr != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", pingErr)
	}
	if _, err := pool.Exec(ctx, migrations.InitSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	// Ensure anchor user exists for hub snapshot storage
	_, err = pool.Exec(ctx, `
		INSERT INTO users (id, email, display_name)
		VALUES ($1, 'system@teef.local', 'Teef System')
		ON CONFLICT (id) DO NOTHING
	`, systemUserID)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure system user: %w", err)
	}
	return &PostgresPersistence{pool: pool}, nil
}

func (p *PostgresPersistence) Load(ctx context.Context) (*persistedState, error) {
	var raw []byte
	err := p.pool.QueryRow(ctx, `SELECT state FROM hub_state_snapshots WHERE user_id = $1`, systemUserID).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var st persistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (p *PostgresPersistence) Save(ctx context.Context, st *persistedState) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Persist full atomic snapshot
	_, err = tx.Exec(ctx, `
		INSERT INTO hub_state_snapshots (user_id, state, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE SET state = EXCLUDED.state, updated_at = now()
	`, systemUserID, raw)
	if err != nil {
		return err
	}

	emailRaw, _ := json.Marshal(st.Settings.Email)
	discordRaw, _ := json.Marshal(st.Settings.Discord)
	_, err = tx.Exec(ctx, `
		INSERT INTO hub_settings (id, initialized, instance_title, public_url, admin_email, email_config, discord_config, updated_at)
		VALUES (1, $1, $2, $3, $4, $5, $6, now())
		ON CONFLICT (id) DO UPDATE SET
			initialized = EXCLUDED.initialized,
			instance_title = EXCLUDED.instance_title,
			public_url = EXCLUDED.public_url,
			admin_email = EXCLUDED.admin_email,
			email_config = EXCLUDED.email_config,
			discord_config = EXCLUDED.discord_config,
			updated_at = now()
	`, st.Settings.Initialized, st.Settings.InstanceTitle, st.Settings.PublicURL, st.Settings.AdminEmail, emailRaw, discordRaw)
	if err != nil {
		return err
	}

	// Sync relational users & auth tables for direct SQL inspection
	for _, u := range st.Users {
		_, err = tx.Exec(ctx, `
			INSERT INTO users (id, email, display_name, totp_secret, totp_enabled, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET
				display_name = EXCLUDED.display_name,
				totp_secret = EXCLUDED.totp_secret,
				totp_enabled = EXCLUDED.totp_enabled
		`, u.ID, u.Email, u.DisplayName, u.TOTPSecret, u.TOTPEnabled, u.CreatedAt)
		if err != nil {
			return err
		}
	}

	now := time.Now().UTC()
	for _, sess := range st.Sessions {
		if now.After(sess.ExpiresAt) {
			continue
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO user_sessions (token_hash, user_id, totp_verified, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (token_hash) DO UPDATE SET totp_verified = EXCLUDED.totp_verified
		`, sess.TokenHash, sess.UserID, sess.TOTPVerified, sess.ExpiresAt, sess.CreatedAt)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (p *PostgresPersistence) Close() {
	if p.pool != nil {
		p.pool.Close()
	}
}
