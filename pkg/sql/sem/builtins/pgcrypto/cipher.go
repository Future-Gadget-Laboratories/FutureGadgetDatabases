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
// include key, plaintext, or ciphertext bytes.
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

	cipherAlgoAES      = "aes"
	cipherAlgoRijndael = "rijndael"
	cipherModeCBC      = "cbc"
	cipherModeECB      = "ecb"
	cipherPadPKCS      = "pad:pkcs"
	cipherPadNone      = "pad:none"

	// aesKey192 and aesKey256 are the AES key sizes above one block.
	aesKey192 = 24
	aesKey256 = 32
)

// cipherSpec is the parsed form of a cipher type string of the form
// <algorithm>[-<mode>][/pad:<padding>]. aes and the rijndael alias are
// accepted. The mode defaults to cbc; ecb is the other accepted mode.
// Names are matched case-insensitively. Errors echo the original text.
type cipherSpec struct {
	// pkcs is true when PKCS#7 padding is applied; false means pad:none.
	pkcs bool
	// ecb selects AES-ECB. False selects AES-CBC. ECB ignores the IV.
	ecb bool
}

// parseCipherType parses a cipher type string. "aes" alone means aes-cbc with
// PKCS#7 padding.
func parseCipherType(cipherType string) (cipherSpec, error) {
	folded := asciiLower(cipherType)
	base, padding, hasPadding := strings.Cut(folded, "/")
	algorithm, mode, hasMode := strings.Cut(base, "-")
	if !acceptedAlgorithm(algorithm) || !acceptedMode(mode, hasMode) || !acceptedPadding(padding, hasPadding) {
		return cipherSpec{}, unsupportedCipherTypeError(cipherType)
	}
	return cipherSpec{
		pkcs: padding != cipherPadNone,
		ecb:  mode == cipherModeECB,
	}, nil
}

func acceptedAlgorithm(algorithm string) bool {
	return algorithm == cipherAlgoAES || algorithm == cipherAlgoRijndael
}

func acceptedMode(mode string, hasMode bool) bool {
	if !hasMode {
		return true
	}
	return mode == cipherModeCBC || mode == cipherModeECB
}

func acceptedPadding(padding string, hasPadding bool) bool {
	if !hasPadding {
		return true
	}
	return padding == cipherPadPKCS || padding == cipherPadNone
}

// normalizeAESKey maps a key onto 16, 24, or 32 bytes. An empty key becomes
// 16 zero bytes. Lengths 1–16, 17–24, and 25–32 are zero-padded to 16, 24,
// and 32. A longer key keeps only its first 32 bytes. This matches the
// PostgreSQL 16.15 capture. See docs/fgdb/features/pgcrypto.md.
func normalizeAESKey(key []byte) []byte {
	sized := key
	size := aes.BlockSize
	switch {
	case len(key) > aesKey256:
		sized = key[:aesKey256]
		size = aesKey256
	case len(key) > aesKey192:
		size = aesKey256
	case len(key) > aes.BlockSize:
		size = aesKey192
	}
	padded := make([]byte, size)
	copy(padded, sized)
	return padded
}

// normalizeIV clips or zero-pads an IV to one AES block. A nil or empty IV
// becomes the all-zero IV used by encrypt and decrypt.
func normalizeIV(iv []byte) ([]byte, error) {
	padded := make([]byte, aes.BlockSize)
	copy(padded, iv)
	return padded, nil
}

// newAESBlock returns the AES block cipher for a normalized key.
func newAESBlock(key []byte) (cipher.Block, error) {
	block, err := aes.NewCipher(normalizeAESKey(key))
	if err != nil {
		return nil, err
	}
	return block, nil
}

// cryptECB encrypts or decrypts block-aligned input. Callers pass a multiple
// of the AES block size. ECB does not use an IV.
func cryptECB(block cipher.Block, dst, src []byte, decrypt bool) {
	for offset := 0; offset < len(src); offset += aes.BlockSize {
		end := offset + aes.BlockSize
		if decrypt {
			block.Decrypt(dst[offset:end], src[offset:end])
			continue
		}
		block.Encrypt(dst[offset:end], src[offset:end])
	}
}

// cryptCBC encrypts or decrypts with CBC. The IV is normalized first.
func cryptCBC(block cipher.Block, iv, dst, src []byte, decrypt bool) error {
	normIV, err := normalizeIV(iv)
	if err != nil {
		return err
	}
	var mode cipher.BlockMode
	if decrypt {
		mode = cipher.NewCBCDecrypter(block, normIV)
	} else {
		mode = cipher.NewCBCEncrypter(block, normIV)
	}
	mode.CryptBlocks(dst, src)
	return nil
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

// encryptData encrypts data. A nil iv is the all-zero IV for CBC. ECB ignores iv.
func encryptData(data, key, iv []byte, cipherType string) ([]byte, error) {
	return encryptNamed(fnEncrypt, data, key, iv, cipherType)
}

// encryptNamed encrypts data. builtin selects the SQLSTATE 39000 message when
// pad:none cannot cover the input. See docs/fgdb/features/pgcrypto.md.
func encryptNamed(builtin string, data, key, iv []byte, cipherType string) ([]byte, error) {
	spec, err := parseCipherType(cipherType)
	if err != nil {
		return nil, err
	}
	plaintext, err := plainForEncrypt(data, spec.pkcs, builtin)
	if err != nil {
		return nil, err
	}
	return cryptBlocks(key, iv, spec.ecb, false /* decrypt */, plaintext)
}

// plainForEncrypt applies PKCS#7 when requested. pad:none requires a multiple
// of the AES block size.
func plainForEncrypt(data []byte, pkcs bool, builtin string) ([]byte, error) {
	if pkcs {
		return pkcs7Pad(data), nil
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, encryptionFailedError(builtin)
	}
	return data, nil
}

// cryptBlocks applies AES-ECB or AES-CBC. ecb true ignores iv.
func cryptBlocks(key, iv []byte, ecb bool, decrypt bool, input []byte) ([]byte, error) {
	block, err := newAESBlock(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(input))
	if ecb {
		cryptECB(block, out, input, decrypt)
		return out, nil
	}
	if err := cryptCBC(block, iv, out, input, decrypt); err != nil {
		return nil, err
	}
	return out, nil
}

// decryptData decrypts data. A nil iv is the all-zero IV for CBC. ECB ignores
// iv. CBC without a MAC is malleable; this matches the PostgreSQL raw cipher
// functions and does not authenticate the ciphertext.
func decryptData(data, key, iv []byte, cipherType string) ([]byte, error) {
	return decryptNamed(fnDecrypt, data, key, iv, cipherType)
}

// decryptNamed decrypts data. builtin selects the SQLSTATE 39000 message for
// alignment and PKCS#7 failures. See docs/fgdb/features/pgcrypto.md.
func decryptNamed(builtin string, data, key, iv []byte, cipherType string) ([]byte, error) {
	spec, err := parseCipherType(cipherType)
	if err != nil {
		return nil, err
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, decryptionFailedError(builtin)
	}
	out, err := cryptBlocks(key, iv, spec.ecb, true /* decrypt */, data)
	if err != nil {
		return nil, err
	}
	if !spec.pkcs {
		return out, nil
	}
	return pkcs7Unpad(out, builtin)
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

// asciiLower folds only A-Z. Unicode folding would also map the Kelvin sign
// to k, which the PostgreSQL name match does not do.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}
