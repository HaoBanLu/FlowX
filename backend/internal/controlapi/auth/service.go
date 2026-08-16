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
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	RoleCode  string    `json:"role_code"`
	SessionID uuid.UUID `json:"-"`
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
	sessionID := uuid.Must(uuid.NewV7())
	claims := jwt.MapClaims{
		"iss": s.issuer, "sub": user.ID.String(), "role": user.RoleCode,
		"iat": now.Unix(), "exp": now.Add(s.expires).Unix(), "jti": sessionID.String(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err == nil {
		_, err = s.db.Exec(ctx, `INSERT INTO fx_auth_sessions(id,user_id,expires_at)VALUES($1,$2,$3)`, sessionID, user.ID, now.Add(s.expires))
	}
	user.SessionID = sessionID
	return token, user, err
}

func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName, currentPassword, newPassword string) error {
	if displayName == "" {
		return errors.New("display name required")
	}
	if newPassword == "" {
		_, err := s.db.Exec(ctx, `UPDATE fx_users SET display_name=$2,updated_at=now() WHERE id=$1`, userID, displayName)
		return err
	}
	var salt, expected []byte
	if err := s.db.QueryRow(ctx, `SELECT password_salt,password_hash FROM fx_users WHERE id=$1 AND status='enabled'`, userID).Scan(&salt, &expected); err != nil {
		return err
	}
	actual := argon2.IDKey([]byte(currentPassword), salt, 3, 64*1024, 2, 32)
	if !equal(actual, expected) {
		return ErrInvalidCredentials
	}
	newSalt, newHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `UPDATE fx_users SET display_name=$2,password_salt=$3,password_hash=$4,updated_at=now() WHERE id=$1`, userID, displayName, newSalt, newHash)
	return err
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
	sessionID, err := uuid.Parse(fmt.Sprint(claims["jti"]))
	if err != nil {
		return User{}, ErrInvalidCredentials
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var user User
	if s.db.QueryRow(ctx, `SELECT u.id,u.username,u.display_name,r.code FROM fx_users u JOIN fx_roles r ON r.id=u.role_id JOIN fx_auth_sessions s ON s.user_id=u.id WHERE u.id=$1 AND s.id=$2 AND s.revoked_at IS NULL AND s.expires_at>now() AND u.status='enabled'`, id, sessionID).Scan(&user.ID, &user.Username, &user.Name, &user.RoleCode) != nil || user.RoleCode != fmt.Sprint(claims["role"]) {
		return User{}, ErrInvalidCredentials
	}
	user.SessionID = sessionID
	return user, nil
}

type Session struct {
	ID        uuid.UUID `json:"id"`
	UserAgent string    `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

func (s *Service) SetSessionUserAgent(ctx context.Context, sessionID uuid.UUID, userAgent string) {
	if len(userAgent) > 500 {
		userAgent = userAgent[:500]
	}
	_, _ = s.db.Exec(ctx, `UPDATE fx_auth_sessions SET user_agent=$2 WHERE id=$1`, sessionID, userAgent)
}
func (s *Service) Sessions(ctx context.Context, user User) ([]Session, error) {
	rows, err := s.db.Query(ctx, `SELECT id,user_agent,created_at,expires_at FROM fx_auth_sessions WHERE user_id=$1 AND revoked_at IS NULL AND expires_at>now() ORDER BY created_at DESC`, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var v Session
		if rows.Scan(&v.ID, &v.UserAgent, &v.CreatedAt, &v.ExpiresAt) == nil {
			v.Current = v.ID == user.SessionID
			out = append(out, v)
		}
	}
	return out, rows.Err()
}
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) {
	_, _ = s.db.Exec(ctx, `UPDATE fx_auth_sessions SET revoked_at=now() WHERE id=$1 AND user_id=$2`, sessionID, userID)
}
func (s *Service) RevokeOtherSessions(ctx context.Context, user User) error {
	_, err := s.db.Exec(ctx, `UPDATE fx_auth_sessions SET revoked_at=now() WHERE user_id=$1 AND id<>$2 AND revoked_at IS NULL`, user.ID, user.SessionID)
	return err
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
