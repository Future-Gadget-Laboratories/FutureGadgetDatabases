// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package pgcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"strings"

	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgcode"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgerror"
)

// SQL function names and failure text. Unknown cipher types stay SQLSTATE
// 22023. Encrypt and decrypt failures use SQLSTATE 39000. The text does not
// include key, plaintext, or ciphertext bytes. Key-length errors are unchanged.
// See docs/fgdb/features/pgcrypto.md.
const (
	fnEncrypt   = "encrypt"
	fnEncryptIV = "encrypt_iv"
	fnDecrypt   = "decrypt"
	fnDecryptIV = "decrypt_iv"

	// noSuchCipherFmt echoes the type verbatim, matching the PostgreSQL 16.15 capture.
	noSuchCipherFmt = "Cannot use \"%s\": No such cipher algorithm"
	// encryptFailedFmt and decryptFailedFmt are the PostgreSQL 16.15 SQLSTATE 39000 texts.
	encryptFailedFmt = "%s error: Encryption failed"
	decryptFailedFmt = "%s error: Decryption failed"
	// invalidKeyLenFmt stays the FGDb key-length text. PostgreSQL accepts other lengths.
	invalidKeyLenFmt = "invalid AES key length %d: key must be 1 to 32 bytes"
)

// cipherSpec is the parsed form of a cipher type string of the form
// <algorithm>[-<mode>][/pad:<padding>]. Only aes-cbc is implemented.
type cipherSpec struct {
	// pkcs is true when PKCS#7 padding is applied; false means pad:none.
	pkcs bool
}

// parseCipherType parses a cipher type string. "aes" alone means aes-cbc with
// PKCS#7 padding.
func parseCipherType(cipherType string) (cipherSpec, error) {
	base, padding, hasPadding := strings.Cut(cipherType, "/")
	algorithm, mode, hasMode := strings.Cut(base, "-")
	if algorithm != "aes" || (hasMode && mode != "cbc") {
		return cipherSpec{}, unsupportedCipherTypeError(cipherType)
	}
	spec := cipherSpec{pkcs: true}
	if hasPadding {
		switch padding {
		case "pad:pkcs":
			spec.pkcs = true
		case "pad:none":
			spec.pkcs = false
		default:
			return cipherSpec{}, unsupportedCipherTypeError(cipherType)
		}
	}
	return spec, nil
}

// normalizeAESKey zero-pads a key of 1 to 32 bytes up to the next AES key
// size (16, 24 or 32 bytes). Keys that are empty or longer than 32 bytes are
// rejected.
func normalizeAESKey(key []byte) ([]byte, error) {
	var size int
	switch {
	case len(key) == 0 || len(key) > 32:
		return nil, pgerror.Newf(pgcode.InvalidParameterValue, invalidKeyLenFmt, len(key))
	case len(key) <= 16:
		size = 16
	case len(key) <= 24:
		size = 24
	default:
		size = 32
	}
	padded := make([]byte, size)
	copy(padded, key)
	return padded, nil
}

// normalizeIV clips or zero-pads an IV to one AES block. A nil or empty IV
// becomes the all-zero IV used by encrypt and decrypt.
func normalizeIV(iv []byte) ([]byte, error) {
	padded := make([]byte, aes.BlockSize)
	copy(padded, iv)
	return padded, nil
}

// newAESCBC returns the block mode for the given key and IV. The key and IV
// are normalized first, so the only remaining failure is an internal bug.
func newAESCBC(key []byte, iv []byte, decrypt bool) (cipher.BlockMode, error) {
	normKey, err := normalizeAESKey(key)
	if err != nil {
		return nil, err
	}
	normIV, err := normalizeIV(iv)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(normKey)
	if err != nil {
		return nil, err
	}
	if decrypt {
		return cipher.NewCBCDecrypter(block, normIV), nil
	}
	return cipher.NewCBCEncrypter(block, normIV), nil
}

// pkcs7Pad appends PKCS#7 padding. A full block of padding is added when the
// input is already block-aligned.
func pkcs7Pad(data []byte) []byte {
	n := aes.BlockSize - len(data)%aes.BlockSize
	padded := make([]byte, len(data)+n)
	copy(padded, data)
	for i := len(data); i < len(padded); i++ {
		padded[i] = byte(n)
	}
	return padded
}

// pkcs7Unpad removes PKCS#7 padding. The padding check does not short-circuit
// on the first mismatched byte.
func pkcs7Unpad(data []byte, builtin string) ([]byte, error) {
	if invalidPKCS7Padding(data) {
		return nil, decryptionFailedError(builtin)
	}
	n := int(data[len(data)-1])
	return data[:len(data)-n], nil
}

// invalidPKCS7Padding reports whether data lacks a well-formed PKCS#7 trailer.
// The byte scan does not return on the first mismatch.
func invalidPKCS7Padding(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	n := int(data[len(data)-1])
	if n == 0 || n > aes.BlockSize || n > len(data) {
		return true
	}
	var diff byte
	for _, b := range data[len(data)-n:] {
		diff |= b ^ byte(n)
	}
	return diff != 0
}

// encryptData encrypts data with AES-CBC. A nil iv means the all-zero IV.
func encryptData(data, key, iv []byte, cipherType string) ([]byte, error) {
	return encryptNamed(fnEncrypt, data, key, iv, cipherType)
}

// encryptNamed encrypts data with AES-CBC. builtin selects the SQLSTATE 39000
// message when pad:none cannot cover the input. See docs/fgdb/features/pgcrypto.md.
func encryptNamed(builtin string, data, key, iv []byte, cipherType string) ([]byte, error) {
	spec, err := parseCipherType(cipherType)
	if err != nil {
		return nil, err
	}
	plaintext := data
	if spec.pkcs {
		plaintext = pkcs7Pad(data)
	} else if len(data)%aes.BlockSize != 0 {
		return nil, encryptionFailedError(builtin)
	}
	mode, err := newAESCBC(key, iv, false /* decrypt */)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(plaintext))
	mode.CryptBlocks(out, plaintext)
	return out, nil
}

// decryptData decrypts data with AES-CBC. A nil iv means the all-zero IV.
// Note that CBC without a MAC is malleable; this matches the PostgreSQL raw
// cipher functions and does not authenticate the ciphertext.
func decryptData(data, key, iv []byte, cipherType string) ([]byte, error) {
	return decryptNamed(fnDecrypt, data, key, iv, cipherType)
}

// decryptNamed decrypts data with AES-CBC. builtin selects the SQLSTATE 39000
// message for alignment and PKCS#7 failures. See docs/fgdb/features/pgcrypto.md.
func decryptNamed(builtin string, data, key, iv []byte, cipherType string) ([]byte, error) {
	spec, err := parseCipherType(cipherType)
	if err != nil {
		return nil, err
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, decryptionFailedError(builtin)
	}
	mode, err := newAESCBC(key, iv, true /* decrypt */)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data))
	mode.CryptBlocks(out, data)
	if spec.pkcs {
		return pkcs7Unpad(out, builtin)
	}
	return out, nil
}

// cipherCCLRequiredError is the error returned by the cipher builtins when
// feature.pgcrypto_ciphers.enabled is false.
func cipherCCLRequiredError(builtin string) error {
	return pgerror.Newf(
		pgcode.CCLRequired,
		"%s can only be used with a CCL distribution",
		builtin,
	)
}

// unsupportedCipherTypeError is returned for any cipher type outside the
// supported grammar. SQLSTATE 22023. The type is echoed verbatim.
func unsupportedCipherTypeError(cipherType string) error {
	return pgerror.Newf(pgcode.InvalidParameterValue, noSuchCipherFmt, cipherType)
}

// encryptionFailedError is the SQLSTATE 39000 encrypt or encrypt_iv failure.
func encryptionFailedError(builtin string) error {
	return pgerror.Newf(pgcode.ExternalRoutineInvocationException, encryptFailedFmt, builtin)
}

// decryptionFailedError is the SQLSTATE 39000 decrypt or decrypt_iv failure.
func decryptionFailedError(builtin string) error {
	return pgerror.Newf(pgcode.ExternalRoutineInvocationException, decryptFailedFmt, builtin)
}
