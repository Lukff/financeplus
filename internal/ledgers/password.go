package ledgers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"financeplus/internal/errs"
)

// The open password is an app lock, not encryption: the database file stays readable on disk.
// The hash is Argon2id, stored in the ledger's meta in the PHC string format so the parameters
// travel with it and can be raised later without breaking existing hashes:
//
//	$argon2id$v=19$m=65536,t=3,p=2$<salt>$<key>   (salt, key: unpadded standard base64)
const (
	// MinPasswordLength is the shortest accepted password, in characters.
	MinPasswordLength = 6
	// MaxPasswordLength bounds the input handed to Argon2 (characters).
	MaxPasswordLength = 256

	argonMemoryKiB = 64 * 1024
	argonTime      = 3
	argonThreads   = 2
	argonSaltLen   = 16
	argonKeyLen    = 32
)

// Password errors. ErrPasswordInvalid is deliberately the only code for every failed check
// (wrong, empty or missing password): it reveals nothing else.
var (
	ErrPasswordInvalid    = errs.New("ledger_password_invalid")
	ErrPasswordTooShort   = errs.New("ledger_password_too_short")
	ErrPasswordTooLong    = errs.New("ledger_password_too_long")
	ErrPasswordAlreadySet = errs.New("ledger_password_already_set")
	ErrPasswordNotSet     = errs.New("ledger_password_not_set")
)

func checkPasswordRules(p string) error {
	n := utf8.RuneCountInString(p)
	if n < MinPasswordLength {
		return ErrPasswordTooShort.With("min", MinPasswordLength)
	}
	if n > MaxPasswordLength {
		return ErrPasswordTooLong.With("max", MaxPasswordLength)
	}
	return nil
}

// hashPassword returns the encoded Argon2id hash of password with a fresh random salt.
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return encodeHash(argonMemoryKiB, argonTime, argonThreads, salt, key), nil
}

func encodeHash(memory uint32, time uint32, threads uint8, salt, key []byte) string {
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, time, threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// verifyPassword reports whether password matches the encoded hash, comparing in constant time.
// A malformed hash never matches.
func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, key
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return false
	}
	var m, t, p uint64
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return false
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return false
		}
		switch k {
		case "m":
			m = n
		case "t":
			t = n
		case "p":
			p = n
		default:
			return false
		}
	}
	// Refuse absurd parameters from a tampered file instead of allocating gigabytes.
	if m == 0 || t == 0 || p == 0 || p > 255 || m > 1024*1024 || t > 100 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, uint32(t), uint32(m), uint8(p), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
