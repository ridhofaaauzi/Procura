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
	if err != nil || c.Subject == "" {
		return Principal{}, ErrInvalidToken
	}
	return Principal{UserID: c.Subject, OrgID: c.OrgID, MembershipID: c.MembershipID}, nil
}
