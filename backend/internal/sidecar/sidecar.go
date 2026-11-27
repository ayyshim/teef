package sidecar

import (
	"context"
	"fmt"
	"log"
	"net"
	"os/exec"
	"strings"
	"time"
)

type Config struct {
	EnablePostgres bool
	EnableRedis    bool
	PostgresPort   int
	RedisPort      int
	PostgresUser   string
	PostgresPass   string
	PostgresDB     string
}

type Manager struct {
	cfg Config
}

type Endpoints struct {
	DatabaseURL string
	RedisAddr   string
}

func DefaultConfig() Config {
	return Config{
		EnablePostgres: true,
		EnableRedis:    true,
		PostgresPort:   5439,
		RedisPort:      6389,
		PostgresUser:   "teef",
		PostgresPass:   "teef",
		PostgresDB:     "teef",
	}
}

func NewManager(cfg Config) *Manager {
	return &Manager{cfg: cfg}
}

// Ensure starts local Docker sidecars (Postgres and optional Redis) if requested.
func (m *Manager) Ensure(ctx context.Context) (Endpoints, error) {
	var ep Endpoints
	if !m.cfg.EnablePostgres && !m.cfg.EnableRedis {
		return ep, nil
	}

	if _, err := exec.LookPath("docker"); err != nil {
		return ep, fmt.Errorf("docker not installed: %w", err)
	}
	if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
		return ep, fmt.Errorf("docker daemon not running: %w", err)
	}

	if m.cfg.EnablePostgres {
		if err := m.ensurePostgres(ctx); err != nil {
			return ep, err
		}
		ep.DatabaseURL = fmt.Sprintf(
			"postgres://%s:%s@127.0.0.1:%d/%s?sslmode=disable",
			m.cfg.PostgresUser, m.cfg.PostgresPass, m.cfg.PostgresPort, m.cfg.PostgresDB,
		)
	}

	if m.cfg.EnableRedis {
		if err := m.ensureRedis(ctx); err != nil {
			return ep, err
		}
		ep.RedisAddr = fmt.Sprintf("127.0.0.1:%d", m.cfg.RedisPort)
	}

	return ep, nil
}

func (m *Manager) ensurePostgres(ctx context.Context) error {
	const name = "teef-postgres"
	state := containerState(ctx, name)
	switch state {
	case "running":
		log.Printf("[sidecar] postgres container %s already running on 127.0.0.1:%d", name, m.cfg.PostgresPort)
	case "":
		log.Printf("[sidecar] starting postgres sidecar %s on 127.0.0.1:%d...", name, m.cfg.PostgresPort)
		args := []string{
			"run", "-d",
			"--name", name,
			"-e", "POSTGRES_USER=" + m.cfg.PostgresUser,
			"-e", "POSTGRES_PASSWORD=" + m.cfg.PostgresPass,
			"-e", "POSTGRES_DB=" + m.cfg.PostgresDB,
			"-p", fmt.Sprintf("127.0.0.1:%d:5432", m.cfg.PostgresPort),
			"-v", "teef_pgdata:/var/lib/postgresql/data",
			"postgres:16-alpine",
		}
		if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("start postgres sidecar: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	default:
		log.Printf("[sidecar] starting existing postgres container %s...", name)
		if out, err := exec.CommandContext(ctx, "docker", "start", name).CombinedOutput(); err != nil {
			return fmt.Errorf("restart postgres sidecar: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	}
	return waitForPostgres(ctx, name, m.cfg.PostgresUser, m.cfg.PostgresDB, 30*time.Second)
}

func (m *Manager) ensureRedis(ctx context.Context) error {
	const name = "teef-redis"
	state := containerState(ctx, name)
	switch state {
	case "running":
		log.Printf("[sidecar] redis container %s already running on 127.0.0.1:%d", name, m.cfg.RedisPort)
	case "":
		log.Printf("[sidecar] starting redis sidecar %s on 127.0.0.1:%d...", name, m.cfg.RedisPort)
		args := []string{
			"run", "-d",
			"--name", name,
			"-p", fmt.Sprintf("127.0.0.1:%d:6379", m.cfg.RedisPort),
			"redis:7-alpine",
		}
		if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("start redis sidecar: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	default:
		if out, err := exec.CommandContext(ctx, "docker", "start", name).CombinedOutput(); err != nil {
			return fmt.Errorf("restart redis sidecar: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	}
	return waitForTCP(ctx, fmt.Sprintf("127.0.0.1:%d", m.cfg.RedisPort), 15*time.Second)
}

func containerState(ctx context.Context, name string) string {
	out, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Status}}", name).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func waitForPostgres(ctx context.Context, container, user, db string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		cmd := exec.CommandContext(ctx, "docker", "exec", container, "pg_isready", "-h", "127.0.0.1", "-U", user, "-d", db)
		if cmd.Run() == nil {
			return nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for postgres container %s to accept connections", container)
}

func waitForTCP(ctx context.Context, addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(350 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s", addr)
}
