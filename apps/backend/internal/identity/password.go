package identity

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

func verifyPassword(password, encoded, algorithm string) bool {
	switch algorithm {
	case "bcrypt":
		return bcrypt.CompareHashAndPassword([]byte(encoded), []byte(password)) == nil
	case "argon2id":
		return verifyArgon2ID(password, encoded)
	default:
		return false
	}
}

func verifyArgon2ID(password, encoded string) bool {
	parameters, salt, expected, err := parseArgon2ID(encoded)
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, parameters.time, parameters.memory, parameters.threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

type argon2Parameters struct {
	memory  uint32
	time    uint32
	threads uint8
}

func parseArgon2ID(encoded string) (argon2Parameters, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return argon2Parameters{}, nil, nil, errors.New("invalid argon2id encoding")
	}
	parameters := argon2Parameters{}
	for _, pair := range strings.Split(parts[3], ",") {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			return argon2Parameters{}, nil, nil, errors.New("invalid argon2id parameters")
		}
		parsed, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return argon2Parameters{}, nil, nil, err
		}
		switch key {
		case "m":
			parameters.memory = uint32(parsed)
		case "t":
			parameters.time = uint32(parsed)
		case "p":
			if parsed > 255 {
				return argon2Parameters{}, nil, nil, errors.New("argon2id parallelism is too large")
			}
			parameters.threads = uint8(parsed)
		}
	}
	if parameters.memory < 8 || parameters.time < 1 || parameters.threads < 1 {
		return argon2Parameters{}, nil, nil, errors.New("argon2id parameters are incomplete")
	}
	decode := func(value string) ([]byte, error) {
		decoded, err := base64.RawStdEncoding.DecodeString(value)
		if err != nil {
			return nil, fmt.Errorf("decode argon2id value: %w", err)
		}
		return decoded, nil
	}
	salt, err := decode(parts[4])
	if err != nil || len(salt) < 8 {
		return argon2Parameters{}, nil, nil, errors.New("invalid argon2id salt")
	}
	hash, err := decode(parts[5])
	if err != nil || len(hash) < 16 {
		return argon2Parameters{}, nil, nil, errors.New("invalid argon2id hash")
	}
	return parameters, salt, hash, nil
}
