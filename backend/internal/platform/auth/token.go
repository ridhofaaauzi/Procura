package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Principal adalah identitas yang sudah terautentikasi pada konteks organisasi aktif.
type Principal struct {
	UserID       string
	OrgID        string
	MembershipID string
}

type claims struct {
	OrgID        string `json:"org"`
	MembershipID string `json:"mem"`
	jwt.RegisteredClaims
}

var ErrInvalidToken = errors.New("token tidak valid")

type TokenIssuer struct {
	secret []byte
	TTL    time.Duration
}

func NewTokenIssuer(secret string, ttl time.Duration) *TokenIssuer {
	return &TokenIssuer{secret: []byte(secret), TTL: ttl}
}

func (t *TokenIssuer) Issue(p Principal, now time.Time) (string, time.Time, error) {
	exp := now.Add(t.TTL)
	c := claims{
		OrgID:        p.OrgID,
		MembershipID: p.MembershipID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.UserID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign token: %w", err)
	}
	return s, exp, nil
}

func (t *TokenIssuer) Parse(token string) (Principal, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || c.Subject == "" || c.OrgID == "" || c.MembershipID == "" {
		return Principal{}, ErrInvalidToken
	}
	for _, aud := range c.Audience {
		if aud == PlatformAdminAudience {
			return Principal{}, ErrInvalidToken
		}
	}
	return Principal{UserID: c.Subject, OrgID: c.OrgID, MembershipID: c.MembershipID}, nil
}

const PlatformAdminAudience = "procura-platform-admin"

// PlatformPrincipal adalah identitas operator platform (superadmin) lintas organisasi.
type PlatformPrincipal struct {
	AdminID string
	Email   string
}

type platformClaims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

type PlatformTokenIssuer struct {
	secret []byte
	TTL    time.Duration
}

func NewPlatformTokenIssuer(secret string, ttl time.Duration) *PlatformTokenIssuer {
	return &PlatformTokenIssuer{secret: []byte(secret), TTL: ttl}
}

func (t *PlatformTokenIssuer) Issue(p PlatformPrincipal, now time.Time) (string, time.Time, error) {
	exp := now.Add(t.TTL)
	c := platformClaims{
		Email: p.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.AdminID,
			Audience:  jwt.ClaimStrings{PlatformAdminAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign platform token: %w", err)
	}
	return s, exp, nil
}

func (t *PlatformTokenIssuer) Parse(token string) (PlatformPrincipal, error) {
	var c platformClaims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithAudience(PlatformAdminAudience),
		jwt.WithExpirationRequired())
	if err != nil || c.Subject == "" {
		return PlatformPrincipal{}, ErrInvalidToken
	}
	return PlatformPrincipal{AdminID: c.Subject, Email: c.Email}, nil
}
