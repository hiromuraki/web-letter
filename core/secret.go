package core

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id 参数取通用规范默认值：19 MiB 内存、2 轮、1 并行度。
const (
	argonMemoryKiB  = 19 * 1024
	argonIterations = 2
	argonParallel   = 1
	argonSaltLen    = 16
	argonKeyLen     = 32
)

// HashSecret 把口令散成 PHC 字符串；进程里只保留这份摘要。
func HashSecret(secret string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(secret), salt, argonIterations, argonMemoryKiB, argonParallel, argonKeyLen)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemoryKiB,
		argonIterations,
		argonParallel,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifySecret 用摘要里记录的参数重算一遍，再恒定时间比较。
// 摘要本身不合规返回错误，调用方按「不匹配」处理。
func VerifySecret(secret, encoded string) (bool, error) {
	params, salt, expected, err := parsePHC(encoded)
	if err != nil {
		return false, err
	}

	actual := argon2.IDKey([]byte(secret), salt, params.iterations, params.memoryKiB, params.parallel, uint32(len(expected)))

	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

type argonParams struct {
	memoryKiB  uint32
	iterations uint32
	parallel   uint8
}

// parsePHC 只接受本包写出的那种 PHC 串：$argon2id$v=19$m=…,t=…,p=…$salt$hash。
func parsePHC(encoded string) (argonParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return argonParams{}, nil, nil, errors.New("malformed argon2id hash")
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return argonParams{}, nil, nil, errors.New("unsupported argon2 version")
	}

	params, err := parseArgonParams(parts[3])
	if err != nil {
		return argonParams{}, nil, nil, err
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return argonParams{}, nil, nil, errors.New("malformed argon2 salt")
	}

	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) == 0 {
		return argonParams{}, nil, nil, errors.New("malformed argon2 digest")
	}

	return params, salt, expected, nil
}

func parseArgonParams(raw string) (argonParams, error) {
	var params argonParams
	seen := 0

	for item := range strings.SplitSeq(raw, ",") {
		name, value, found := strings.Cut(item, "=")
		if !found {
			return argonParams{}, errors.New("malformed argon2 parameters")
		}

		number, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
		if err != nil {
			return argonParams{}, fmt.Errorf("malformed argon2 parameter %q: %w", name, err)
		}

		switch name {
		case "m":
			params.memoryKiB = uint32(number)
		case "t":
			params.iterations = uint32(number)
		case "p":
			params.parallel = uint8(number)
		default:
			return argonParams{}, fmt.Errorf("unknown argon2 parameter %q", name)
		}

		seen++
	}

	// 上限防止被一份恶意摘要骗出一次巨量分配；本项目只会写出一组固定参数。
	if seen != 3 || params.memoryKiB == 0 || params.memoryKiB > 1<<20 ||
		params.iterations == 0 || params.iterations > 64 ||
		params.parallel == 0 || params.parallel > 64 {
		return argonParams{}, errors.New("argon2 parameters out of range")
	}

	return params, nil
}
