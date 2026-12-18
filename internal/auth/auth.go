package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"myopenbase/internal/secrets"
	"myopenbase/internal/store"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

const (
	sessionTTL     = 14 * 24 * time.Hour
	sessionHard    = 30 * 24 * time.Hour
	loginWindow    = 15 * time.Minute
	loginMaxFails  = 8
	minPasswordLen = 12
)

// Service handles the single admin account.
type Service struct {
	store *store.Store
	box   *secrets.Box
}

func New(st *store.Store, box *secrets.Box) *Service {
	return &Service{store: st, box: box}
}

type Status struct {
	NeedsSetup bool
	Email      string
	TOTP       bool
}

func (s *Service) Status() (Status, error) {
	ok, err := s.store.HasAdmin()
	if err != nil {
		return Status{}, err
	}
	if !ok {
		return Status{NeedsSetup: true}, nil
	}
	admin, err := s.store.GetAdmin()
	if err != nil {
		return Status{}, err
	}
	return Status{Email: admin.Email, TOTP: admin.TOTPEnabled}, nil
}

func (s *Service) IssueSetupToken() (string, error) {
	raw, err := randomToken(32)
	if err != nil {
		return "", err
	}
	if err := s.store.SaveSetupToken(raw); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) SetupTokenValid(raw string) (bool, error) {
	return s.store.SetupTokenMatches(strings.TrimSpace(raw))
}

func (s *Service) Setup(token, email, password string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !strings.Contains(email, "@") || len(email) > 200 {
		return "", errors.New("enter a valid email")
	}
	if len(password) < minPasswordLen {
		return "", fmt.Errorf("password must be at least %d characters", minPasswordLen)
	}
	has, err := s.store.HasAdmin()
	if err != nil {
		return "", err
	}
	if has {
		return "", errors.New("studio is already set up")
	}
	if err := s.store.ConsumeSetupToken(strings.TrimSpace(token)); err != nil {
		return "", err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	if err := s.store.CreateAdmin(email, hash); err != nil {
		return "", err
	}
	return s.StartSession("")
}

func (s *Service) Login(ip, email, password, code string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if n, err := s.store.LoginFailureCount(ip, loginWindow); err != nil || n >= loginMaxFails {
		if err != nil {
			return "", err
		}
		return "", errors.New("too many attempts. wait 15 minutes and try again")
	}
	if n, err := s.store.LoginFailureCount("acct:"+email, loginWindow); err != nil || n >= loginMaxFails {
		if err != nil {
			return "", err
		}
		return "", errors.New("too many attempts. wait 15 minutes and try again")
	}
	admin, err := s.store.GetAdmin()
	if err != nil {
		_ = s.store.RecordLoginFailure(ip)
		_ = s.store.RecordLoginFailure("acct:" + email)
		return "", errors.New("email or password is wrong")
	}
	emailOK := subtle.ConstantTimeCompare([]byte(email), []byte(strings.ToLower(admin.Email))) == 1
	passOK := false
	if emailOK {
		release, busy := acquirePasswordCheck()
		if busy != nil {
			return "", busy
		}
		passOK = VerifyPassword(password, admin.PasswordHash)
		release()
	}
	if !emailOK || !passOK {
		_ = s.store.RecordLoginFailure(ip)
		_ = s.store.RecordLoginFailure("acct:" + email)
		return "", errors.New("email or password is wrong")
	}
	if admin.TOTPEnabled {
		if strings.TrimSpace(code) == "" {
			return "", errTOTPRequired
		}
		secret, err := s.openSecret(admin.TOTPSecret)
		if err != nil {
			return "", err
		}
		code = strings.TrimSpace(code)
		if !totp.Validate(code, secret) {
			_ = s.store.RecordLoginFailure(ip)
			_ = s.store.RecordLoginFailure("acct:" + email)
			return "", errors.New("that authenticator code is wrong")
		}
		last, _ := s.store.TOTPLast()
		if last != "" && subtle.ConstantTimeCompare([]byte(last), []byte(code)) == 1 {
			return "", errors.New("that authenticator code was already used")
		}
		_ = s.store.SetTOTPLast(code)
	}
	_ = s.store.ClearLoginFailures(ip)
	_ = s.store.ClearLoginFailures("acct:" + email)
	return s.StartSession(ip)
}

var errTOTPRequired = errors.New("totp required")

func IsTOTPRequired(err error) bool {
	return errors.Is(err, errTOTPRequired)
}

func (s *Service) StartSession(ip string) (string, error) {
	raw, err := randomToken(32)
	if err != nil {
		return "", err
	}
	now := time.Now()
	if err := s.store.CreateSession(raw, ip, now.Add(sessionTTL), now.Add(sessionHard)); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) ChangePassword(current, next string) error {
	if len(next) < minPasswordLen {
		return fmt.Errorf("password must be at least %d characters", minPasswordLen)
	}
	admin, err := s.store.GetAdmin()
	if err != nil {
		return err
	}
	if !VerifyPassword(current, admin.PasswordHash) {
		return errors.New("password is wrong")
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	if err := s.store.UpdateAdminPassword(hash); err != nil {
		return err
	}
	return s.store.DeleteAllSessions()
}

func (s *Service) LogoutEverywhere() error {
	return s.store.DeleteAllSessions()
}

func (s *Service) SessionOK(raw string) (bool, error) {
	if raw == "" {
		return false, nil
	}
	return s.store.SessionValid(raw)
}

func (s *Service) Logout(raw string) error {
	return s.store.DeleteSession(raw)
}

func (s *Service) BeginTOTP(issuer string) (secret, url string, err error) {
	admin, err := s.store.GetAdmin()
	if err != nil {
		return "", "", err
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: admin.Email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return "", "", err
	}
	sealed, err := s.seal(key.Secret())
	if err != nil {
		return "", "", err
	}
	kept, err := s.seal(admin.TOTPSecret)
	if err != nil {
		return "", "", err
	}
	if strings.HasPrefix(admin.TOTPSecret, "enc1:") {
		kept = admin.TOTPSecret
	}
	if err := s.store.UpdateAdminTOTP(kept, sealed, admin.TOTPEnabled); err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

func (s *Service) EnableTOTP(code string) error {
	admin, err := s.store.GetAdmin()
	if err != nil {
		return err
	}
	pending, err := s.openSecret(admin.TOTPPending)
	if err != nil {
		return err
	}
	if pending == "" {
		return errors.New("start authenticator setup first")
	}
	code = strings.TrimSpace(code)
	if !totp.Validate(code, pending) {
		return errors.New("that authenticator code is wrong")
	}
	sealed, err := s.seal(pending)
	if err != nil {
		return err
	}
	if err := s.store.UpdateAdminTOTP(sealed, "", true); err != nil {
		return err
	}
	_ = s.store.SetTOTPLast(code)
	return s.store.DeleteAllSessions()
}

func (s *Service) DisableTOTP(password, code string) error {
	admin, err := s.store.GetAdmin()
	if err != nil {
		return err
	}
	if !VerifyPassword(password, admin.PasswordHash) {
		return errors.New("password is wrong")
	}
	secret, err := s.openSecret(admin.TOTPSecret)
	if err != nil {
		return err
	}
	if admin.TOTPEnabled && !totp.Validate(strings.TrimSpace(code), secret) {
		return errors.New("that authenticator code is wrong")
	}
	if err := s.store.UpdateAdminTOTP("", "", false); err != nil {
		return err
	}
	return s.store.DeleteAllSessions()
}

func (s *Service) ResetAdmin() (string, error) {
	if err := s.store.DeleteAdmin(); err != nil {
		return "", err
	}
	return s.IssueSetupToken()
}

// passwordSlots caps concurrent password hashes. Each one uses 64 MB.
var passwordSlots = make(chan struct{}, 2)

func acquirePasswordCheck() (func(), error) {
	select {
	case passwordSlots <- struct{}{}:
		return func() { <-passwordSlots }, nil
	default:
		return nil, errors.New("the panel is busy. try again in a moment")
	}
}

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=2$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum)), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	sum := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(sum, want) == 1
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Service) seal(plain string) (string, error) {
	if plain == "" || s.box == nil || strings.HasPrefix(plain, "enc1:") {
		return plain, nil
	}
	blob, err := s.box.Encrypt(plain)
	if err != nil {
		return "", err
	}
	return "enc1:" + base64.RawStdEncoding.EncodeToString(blob), nil
}

func (s *Service) openSecret(stored string) (string, error) {
	if !strings.HasPrefix(stored, "enc1:") {
		return stored, nil
	}
	if s.box == nil {
		return "", errors.New("authenticator secret cannot be read")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(stored, "enc1:"))
	if err != nil {
		return "", err
	}
	return s.box.Decrypt(raw)
}
