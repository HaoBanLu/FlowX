package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type User struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Name     string    `json:"name"`
	RoleCode string    `json:"role_code"`
}

type Menu struct {
	ID        uuid.UUID  `json:"id"`
	ParentID  *uuid.UUID `json:"parent_id"`
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	Icon      string     `json:"icon"`
	SortOrder int        `json:"sort_order"`
}

type AuditLog struct {
	ID           uuid.UUID  `json:"id"`
	ActorID      *uuid.UUID `json:"actor_id"`
	Action       string     `json:"action"`
	ResourceType string     `json:"resource_type"`
	ResourceID   string     `json:"resource_id"`
	CreatedAt    time.Time  `json:"created_at"`
}

func HashPassword(password string) ([]byte, []byte, error) {
	if len(password) < 12 {
		return nil, nil, errors.New("password must contain at least 12 characters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, err
	}
	return salt, argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32), nil
}

type Service struct {
	db      *pgxpool.Pool
	secret  []byte
	issuer  string
	expires time.Duration
}

func New(db *pgxpool.Pool, secret, issuer string, expires time.Duration) *Service {
	return &Service{db: db, secret: []byte(secret), issuer: issuer, expires: expires}
}

func (s *Service) Login(ctx context.Context, username, password string) (string, User, error) {
	var user User
	var salt, expected []byte
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.username, u.display_name, r.code, u.password_salt, u.password_hash
		FROM fx_users u JOIN fx_roles r ON r.id = u.role_id
		WHERE u.username = $1 AND u.status = 'enabled'`, username).
		Scan(&user.ID, &user.Username, &user.Name, &user.RoleCode, &salt, &expected)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", User{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", User{}, fmt.Errorf("query user: %w", err)
	}
	actual := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	if !equal(actual, expected) {
		return "", User{}, ErrInvalidCredentials
	}
	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"iss": s.issuer, "sub": user.ID.String(), "role": user.RoleCode,
		"iat": now.Unix(), "exp": now.Add(s.expires).Unix(), "jti": uuid.Must(uuid.NewV7()).String(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	return token, user, err
}

func (s *Service) Parse(tokenString string) (User, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return s.secret, nil
	}, jwt.WithIssuer(s.issuer), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return User{}, ErrInvalidCredentials
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return User{}, ErrInvalidCredentials
	}
	id, err := uuid.Parse(fmt.Sprint(claims["sub"]))
	if err != nil {
		return User{}, ErrInvalidCredentials
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var user User
	if s.db.QueryRow(ctx, `SELECT u.id,u.username,u.display_name,r.code FROM fx_users u JOIN fx_roles r ON r.id=u.role_id WHERE u.id=$1 AND u.status='enabled'`, id).Scan(&user.ID, &user.Username, &user.Name, &user.RoleCode) != nil || user.RoleCode != fmt.Sprint(claims["role"]) {
		return User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (s *Service) Menus(ctx context.Context, roleCode string) ([]Menu, error) {
	rows, err := s.db.Query(ctx, `
		SELECT m.id, m.parent_id, m.name, m.path, m.icon, m.sort_order
		FROM fx_menus m
		JOIN fx_role_menus rm ON rm.menu_id = m.id
		JOIN fx_roles r ON r.id = rm.role_id
		WHERE r.code = $1 AND m.enabled = true
		ORDER BY m.sort_order, m.id`, roleCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	menus := make([]Menu, 0)
	for rows.Next() {
		var menu Menu
		if err := rows.Scan(&menu.ID, &menu.ParentID, &menu.Name, &menu.Path, &menu.Icon, &menu.SortOrder); err != nil {
			return nil, err
		}
		menus = append(menus, menu)
	}
	return menus, rows.Err()
}

func (s *Service) WriteAudit(ctx context.Context, actorID *uuid.UUID, action, resourceType, resourceID string) error {
	_, err := s.db.Exec(ctx, `INSERT INTO fx_audit_logs(actor_id,action,resource_type,resource_id) VALUES($1,$2,$3,$4)`, actorID, action, resourceType, resourceID)
	return err
}

func (s *Service) AuditLogs(ctx context.Context, limit int) ([]AuditLog, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(ctx, `SELECT id,actor_id,action,resource_type,COALESCE(resource_id,''),created_at FROM fx_audit_logs ORDER BY created_at DESC,id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	logs := make([]AuditLog, 0, limit)
	for rows.Next() {
		var item AuditLog
		if err := rows.Scan(&item.ID, &item.ActorID, &item.Action, &item.ResourceType, &item.ResourceID, &item.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, item)
	}
	return logs, rows.Err()
}

func equal(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var result byte
	for i := range a {
		result |= a[i] ^ b[i]
	}
	return result == 0
}
