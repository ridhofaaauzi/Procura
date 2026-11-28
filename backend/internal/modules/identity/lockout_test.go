package identity_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/procura/procura/backend/internal/modules/identity"
	"github.com/procura/procura/backend/internal/platform/auth"
	"github.com/procura/procura/backend/internal/testutil"
)

const goodPassword = "password-panjang-1"

func lockoutSvc(t *testing.T, max int) (*identity.Service, *testutil.Env) {
	t.Helper()
	e := testutil.New(t, "../../../migrations")
	s := identity.NewService(e.Pool, auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", time.Minute)).WithLockout(max, time.Hour)
	return s, e
}

func login(s *identity.Service, em, pw string) error {
	_, err := s.Login(context.Background(), em, pw, "", identity.Meta{})
	return err
}

type lockState struct {
	count  int
	locked bool
}

func state(t *testing.T, e *testutil.Env, em string) lockState {
	t.Helper()
	var st lockState
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT failed_login_count, (locked_until IS NOT NULL AND locked_until > now()) FROM users WHERE email=$1`, em).Scan(&st.count, &st.locked); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAccountLocksAfterConsecutiveFailures(t *testing.T) {
	s, e := lockoutSvc(t, 3)
	em := email("lock")
	register(t, s, em, "Lock Org")

	// keberhasilan mereset hitungan: 2 gagal + sukses + 2 gagal belum mengunci
	for i := 0; i < 2; i++ {
		if err := login(s, em, "salah-salah-salah"); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatalf("want ErrInvalidCredentials, got %v", err)
		}
	}
	if st := state(t, e, em); st.count != 2 || st.locked {
		t.Fatalf("setelah 2 gagal: %+v", st)
	}
	if err := login(s, em, goodPassword); err != nil {
		t.Fatalf("login sah: %v", err)
	}
	if st := state(t, e, em); st.count != 0 || st.locked {
		t.Fatalf("sukses harus mereset: %+v", st)
	}
	login(s, em, "salah-salah-salah")
	login(s, em, "salah-salah-salah")
	if err := login(s, em, goodPassword); err != nil {
		t.Fatalf("2 gagal setelah reset belum boleh mengunci: %v", err)
	}

	// tiga gagal berturut-turut -> terkunci; password benar pun ditolak dengan pesan yang sama
	for i := 0; i < 3; i++ {
		login(s, em, "salah-salah-salah")
	}
	if st := state(t, e, em); !st.locked || st.count != 3 {
		t.Fatalf("harus terkunci: %+v", st)
	}
	err := login(s, em, goodPassword)
	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("akun terkunci harus ditolak sama seperti kredensial salah, got %v", err)
	}
	var n int
	_ = e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE action='auth.account_locked' AND actor_user_id=(SELECT id FROM users WHERE email=$1)`, em).Scan(&n)
	if n != 1 {
		t.Fatalf("auth.account_locked harus tercatat tepat sekali, got %d", n)
	}

	// kunci kedaluwarsa: login sah berhasil dan hitungan bersih
	if _, err := e.Pool.Exec(context.Background(), `UPDATE users SET locked_until=now()-interval '1 second' WHERE email=$1`, em); err != nil {
		t.Fatal(err)
	}
	if err := login(s, em, goodPassword); err != nil {
		t.Fatalf("setelah kunci berakhir: %v", err)
	}
	if st := state(t, e, em); st.count != 0 || st.locked {
		t.Fatalf("setelah login sah: %+v", st)
	}

	// kunci kedaluwarsa lalu gagal sekali: hitungan mulai dari 1, tidak langsung terkunci lagi
	if _, err := e.Pool.Exec(context.Background(), `UPDATE users SET failed_login_count=3, locked_until=now()-interval '1 second' WHERE email=$1`, em); err != nil {
		t.Fatal(err)
	}
	login(s, em, "salah-salah-salah")
	if st := state(t, e, em); st.count != 1 || st.locked {
		t.Fatalf("hitungan harus dimulai ulang setelah kunci berakhir: %+v", st)
	}
}

func TestLockoutIsAtomicUnderConcurrentAttempts(t *testing.T) {
	s, e := lockoutSvc(t, 5)
	em := email("race")
	register(t, s, em, "Race Org")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = login(s, em, "salah-salah-salah")
		}()
	}
	wg.Wait()
	st := state(t, e, em)
	if !st.locked || st.count < 5 {
		t.Fatalf("20 percobaan paralel harus mengunci akun: %+v", st)
	}
	if err := login(s, em, goodPassword); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("akun harus tetap terkunci: %v", err)
	}
}

func TestLockoutDisabledByDefaultAndUnknownEmailHasNoState(t *testing.T) {
	e := testutil.New(t, "../../../migrations")
	s := identity.NewService(e.Pool, auth.NewTokenIssuer("test-secret-test-secret-test-secret-1", time.Minute)) // tanpa WithLockout
	em := email("off")
	register(t, s, em, "Off Org")
	for i := 0; i < 10; i++ {
		login(s, em, "salah-salah-salah")
	}
	if st := state(t, e, em); st.locked || st.count != 0 {
		t.Fatalf("tanpa lockout tidak boleh ada state: %+v", st)
	}
	if err := login(s, em, goodPassword); err != nil {
		t.Fatalf("login sah harus tetap berhasil: %v", err)
	}
	if err := login(s, "tidak-ada-"+em, "apapun-apapun"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("email tidak dikenal: %v", err)
	}
}

func TestPasswordLengthBounds(t *testing.T) {
	s, _ := lockoutSvc(t, 0)
	em := email("len")
	register(t, s, em, "Len Org")
	long := strings.Repeat("a", identity.MaxPasswordLen+1)
	_, err := s.Register(context.Background(), identity.RegisterInput{Email: email("len2"), Password: long, FullName: "X", OrganizationName: "Y"}, identity.Meta{})
	if !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("password terlalu panjang harus ditolak saat registrasi: %v", err)
	}
	if err := login(s, em, long); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("password terlalu panjang harus ditolak saat login: %v", err)
	}
	ok := strings.Repeat("b", identity.MaxPasswordLen)
	if _, err := s.Register(context.Background(), identity.RegisterInput{Email: email("len3"), Password: ok, FullName: "X", OrganizationName: "Y"}, identity.Meta{}); err != nil {
		t.Fatalf("password tepat di batas harus diterima: %v", err)
	}
}
