package identity_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/config"
	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/platform/database"
)

// Test integrasi: membutuhkan TEST_DATABASE_URL (database terpisah dari dev).
func setup(t *testing.T) *identity.Service {
	t.Helper()
	config.LoadDotEnv()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tidak diset")
	}
	if err := database.Migrate(url, "../../../migrations", "up"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := database.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return identity.NewService(pool, auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", time.Minute))
}

func email(prefix string) string { return fmt.Sprintf("%s-%d@example.com", prefix, time.Now().UnixNano()) }

func register(t *testing.T, s *identity.Service, em, org string) *identity.Session {
	t.Helper()
	sess, err := s.Register(context.Background(), identity.RegisterInput{
		Email: em, Password: "password-panjang-1", FullName: "Tester", OrganizationName: org}, identity.Meta{IP: "127.0.0.1", UserAgent: "test"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return sess
}

func TestRegisterLoginAndDuplicateEmail(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	em := email("reg")
	register(t, s, em, "Acme Corp")

	_, err := s.Register(ctx, identity.RegisterInput{Email: em, Password: "password-panjang-1", FullName: "X", OrganizationName: "Lain"}, identity.Meta{})
	if !errors.Is(err, identity.ErrEmailTaken) {
		t.Fatalf("want ErrEmailTaken, got %v", err)
	}
	if _, err := s.Login(ctx, em, "salah-salah-salah", "", identity.Meta{}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("want ErrInvalidCredentials, got %v", err)
	}
	if _, err := s.Login(ctx, "tidak-ada@example.com", "apapun-apapun", "", identity.Meta{}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("want ErrInvalidCredentials, got %v", err)
	}
	if _, err := s.Login(ctx, em, "password-panjang-1", "", identity.Meta{}); err != nil {
		t.Fatalf("login: %v", err)
	}
	if _, err := s.Register(ctx, identity.RegisterInput{Email: "bukan-email", Password: "password-panjang-1", FullName: "X", OrganizationName: "Y"}, identity.Meta{}); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	first := register(t, s, email("rot"), "Rot Org")

	second, err := s.Refresh(ctx, first.RefreshToken, identity.Meta{})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	// token lama yang dipakai ulang = pencurian: ditolak dan seluruh sesi dicabut
	if _, err := s.Refresh(ctx, first.RefreshToken, identity.Meta{}); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("reuse harus ditolak, got %v", err)
	}
	if _, err := s.Refresh(ctx, second.RefreshToken, identity.Meta{}); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("token baru harus ikut dicabut, got %v", err)
	}
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	sess := register(t, s, email("out"), "Out Org")
	if err := s.Logout(ctx, sess.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, sess.RefreshToken, identity.Meta{}); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("want ErrInvalidToken, got %v", err)
	}
}

func TestInvitationFlowAndMultiOrgMembership(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	tokens := auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", time.Minute)

	ownerA := register(t, s, email("ownerA"), "Org A")
	pa, _ := tokens.Parse(ownerA.AccessToken)

	// user yang sudah punya organisasi sendiri
	existingEmail := email("exist")
	existing := register(t, s, existingEmail, "Org Existing")
	pe, _ := tokens.Parse(existing.AccessToken)

	inv, err := s.CreateInvitation(ctx, pa, existingEmail, "requester")
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if _, err := s.CreateInvitation(ctx, pa, existingEmail, "requester"); !errors.Is(err, identity.ErrConflict) {
		t.Fatalf("undangan ganda harus konflik, got %v", err)
	}
	if _, err := s.CreateInvitation(ctx, pa, email("x"), "owner"); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("undang role owner harus ditolak, got %v", err)
	}

	// tanpa login sebagai pemilik email -> ditolak
	if _, err := s.AcceptInvitation(ctx, identity.AcceptInput{Token: inv.Token}, identity.Meta{}); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("want ErrUnauthenticated, got %v", err)
	}
	// akun yang sama bergabung ke organisasi kedua tanpa akun duplikat (AC-02)
	sess, err := s.AcceptInvitation(ctx, identity.AcceptInput{Token: inv.Token, CallerUserID: pe.UserID}, identity.Meta{})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	prof, err := s.Me(ctx, auth.Principal{UserID: pe.UserID, OrgID: sess.OrganizationID})
	if err != nil || len(prof.Memberships) != 2 {
		t.Fatalf("want 2 memberships, got %v err %v", prof, err)
	}
	// undangan sekali pakai
	if _, err := s.AcceptInvitation(ctx, identity.AcceptInput{Token: inv.Token, CallerUserID: pe.UserID}, identity.Meta{}); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("want ErrInvalidToken, got %v", err)
	}

	// pindah organisasi aktif dengan refresh token (FR-AUTH-05)
	switched, err := s.SwitchOrg(ctx, sess.RefreshToken, pe.OrgID, identity.Meta{})
	if err != nil || switched.OrganizationID != pe.OrgID {
		t.Fatalf("switch: %v %+v", err, switched)
	}

	// akun baru lewat undangan
	newEmail := email("newbie")
	inv2, err := s.CreateInvitation(ctx, pa, newEmail, "finance")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcceptInvitation(ctx, identity.AcceptInput{Token: inv2.Token}, identity.Meta{}); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("akun baru butuh password, got %v", err)
	}
	if _, err := s.AcceptInvitation(ctx, identity.AcceptInput{Token: inv2.Token, Password: "password-panjang-1", FullName: "Baru"}, identity.Meta{}); err != nil {
		t.Fatalf("accept new: %v", err)
	}
}

func TestTenantIsolationOnSwitchAndInvite(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	tokens := auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", time.Minute)

	a := register(t, s, email("isoA"), "Iso A")
	b := register(t, s, email("isoB"), "Iso B")
	pb, _ := tokens.Parse(b.AccessToken)

	// user A tidak boleh pindah ke organisasi B (AC-03)
	if _, err := s.SwitchOrg(ctx, a.RefreshToken, pb.OrgID, identity.Meta{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
	// principal dengan membership milik org lain ditolak Authenticate
	pa, _ := tokens.Parse(a.AccessToken)
	forged := auth.Principal{UserID: pa.UserID, OrgID: pb.OrgID, MembershipID: pb.MembershipID}
	if err := s.Authenticate(ctx, forged); !errors.Is(err, identity.ErrUnauthenticated) {
		t.Fatalf("forged principal harus ditolak, got %v", err)
	}
	// non-admin tidak boleh mengundang
	inv, _ := s.CreateInvitation(ctx, pb, email("member"), "requester")
	member, err := s.AcceptInvitation(ctx, identity.AcceptInput{Token: inv.Token, Password: "password-panjang-1", FullName: "M"}, identity.Meta{})
	if err != nil {
		t.Fatal(err)
	}
	pm, _ := tokens.Parse(member.AccessToken)
	if _, err := s.CreateInvitation(ctx, pm, email("z"), "finance"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("requester tidak boleh mengundang, got %v", err)
	}
}
