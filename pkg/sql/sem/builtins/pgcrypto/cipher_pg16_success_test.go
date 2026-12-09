// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package pgcrypto

import (
	"bytes"
	"context"
	"crypto/aes"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgcode"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgerror"
	"github.com/cockroachdb/cockroach/pkg/sql/sem/eval"
	"github.com/stretchr/testify/require"
)

//go:embed conformance/pg16-oracle-aes-success.tsv
var pg16SuccessTSV string

const (
	pg16SuccessHeader   = "id\tfunc\ttype\tkey_hex\tiv_hex\tdata\texpected_hex"
	pg16SuccessColumns  = 7
	pg16SuccessRowCount = 19
	// pg16UnalignedPlain is the 19-byte input from the 2026-12-09 capture.
	// PostgreSQL returned SQLSTATE 39000 for both ECB and CBC pad:none.
	pg16UnalignedPlain = "hello world 0123456"
	pg16ECBPlain       = "hello ecb"
	pg16ECBType        = "aes-ecb"

	idKeyLen32     = "key_len_32"
	idKeyLen33     = "key_len_33"
	idKeyLen40     = "key_len_40"
	idKeyLen33Tail = "key_len_33_differs_in_last_byte"
	idNameAES      = "name_AES"
	idNameAes      = "name_aes"
	idNamePad      = "name_Aes_Cbc_PAD_PKCS"
	idRijndael     = "name_rijndael"
	idRijndaelCBC  = "name_rijndael_cbc"
	idNameECB      = "name_aes_ecb"
	idECBIV        = "ecb_iv_ignored"
	idIV0          = "iv_len_0"
	idIV16         = "iv_len_16"
	idIV20         = "iv_len_20"
	idIVClip       = "iv_len_16_first16_of_20_same"
	idIdentical    = "ecb_two_identical_blocks"
)

// pg16SuccessCase is one success row from the PostgreSQL 16.15 capture.
type pg16SuccessCase struct {
	id          string
	fn          string
	cipherType  string
	keyHex      string
	ivHex       string
	data        string
	expectedHex string
}

// TestPG16CipherSuccessOracle checks each captured success row with the gate on.
// See docs/fgdb/features/pgcrypto.md.
func TestPG16CipherSuccessOracle(t *testing.T) {
	require.Contains(t, pg16SuccessTSV, pg16CaptureDate)
	require.Contains(t, pg16SuccessTSV, pg16ServerVersion)

	cases := loadPG16SuccessCases(t)
	require.Len(t, cases, pg16SuccessRowCount)

	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	seen := make(map[string]string, len(cases))
	for _, tc := range cases {
		tc := tc
		_, dup := seen[tc.id]
		require.False(t, dup, tc.id)
		seen[tc.id] = tc.expectedHex
		t.Run(tc.id, func(t *testing.T) {
			got, err := runPG16SuccessCase(ctx, evalCtx, tc)
			require.NoError(t, err)
			require.Equal(t, tc.expectedHex, hex.EncodeToString(got))
			if tc.id == idIdentical {
				require.Len(t, got, aes.BlockSize*2)
				require.Equal(t, got[:aes.BlockSize], got[aes.BlockSize:])
			}
		})
	}
	requireSameHex(t, seen, idKeyLen32, idKeyLen33, idKeyLen40, idKeyLen33Tail)
	requireSameHex(t, seen, idNameAes, idNameAES, idNamePad, idRijndael, idRijndaelCBC, idIV0)
	requireSameHex(t, seen, idNameECB, idECBIV)
	requireSameHex(t, seen, idIV16, idIV20, idIVClip)
	require.NotEqual(t, seen[idNameAes], seen[idNameECB])
}

func loadPG16SuccessCases(t *testing.T) []pg16SuccessCase {
	t.Helper()
	var headerSeen bool
	var cases []pg16SuccessCase
	for _, line := range strings.Split(pg16SuccessTSV, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !headerSeen {
			require.Equal(t, pg16SuccessHeader, line)
			headerSeen = true
			continue
		}
		tc, err := parsePG16SuccessLine(line)
		require.NoError(t, err)
		cases = append(cases, tc)
	}
	require.True(t, headerSeen)
	return cases
}

func parsePG16SuccessLine(line string) (pg16SuccessCase, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != pg16SuccessColumns {
		return pg16SuccessCase{}, fmt.Errorf("pg16 success row %q has %d fields", line, len(fields))
	}
	if fields[0] == "" || fields[6] == "" {
		return pg16SuccessCase{}, fmt.Errorf("pg16 success row %q is missing id or ciphertext", line)
	}
	return pg16SuccessCase{
		id: fields[0], fn: fields[1], cipherType: fields[2], keyHex: fields[3],
		ivHex: fields[4], data: fields[5], expectedHex: fields[6],
	}, nil
}

func runPG16SuccessCase(ctx context.Context, evalCtx *eval.Context, tc pg16SuccessCase) ([]byte, error) {
	key, err := hex.DecodeString(tc.keyHex)
	if err != nil {
		return nil, err
	}
	data, err := decodePG16Data(tc.data)
	if err != nil {
		return nil, err
	}
	iv, err := decodePG16IV(tc.ivHex)
	if err != nil {
		return nil, err
	}
	return callPG16(ctx, evalCtx, pg16Call{
		fn: tc.fn, cipherType: tc.cipherType, data: data, key: key, iv: iv,
	})
}

func requireSameHex(t *testing.T, seen map[string]string, ids ...string) {
	t.Helper()
	require.GreaterOrEqual(t, len(ids), 2)
	base, ok := seen[ids[0]]
	require.True(t, ok, ids[0])
	require.NotEmpty(t, base)
	for _, id := range ids[1:] {
		got, found := seen[id]
		require.True(t, found, id)
		require.Equal(t, base, got, id)
	}
}

// TestPG16ECBRoundTripIgnoresIV checks the ECB round trip and that decrypt_iv
// accepts a different IV than encrypt_iv.
func TestPG16ECBRoundTripIgnoresIV(t *testing.T) {
	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	plain := []byte(pg16ECBPlain)
	key := []byte(pg16SampleKey)
	ct, err := Encrypt(ctx, evalCtx, plain, key, pg16ECBType)
	require.NoError(t, err)
	got, err := Decrypt(ctx, evalCtx, ct, key, pg16ECBType)
	require.NoError(t, err)
	require.Equal(t, plain, got)

	iv := bytes.Repeat([]byte{0x07}, aes.BlockSize)
	ctIV, err := EncryptIV(ctx, evalCtx, plain, key, iv, pg16ECBType)
	require.NoError(t, err)
	require.Equal(t, ct, ctIV)
	otherIV := bytes.Repeat([]byte{0x09}, aes.BlockSize)
	got, err = DecryptIV(ctx, evalCtx, ct, key, otherIV, pg16ECBType)
	require.NoError(t, err)
	require.Equal(t, plain, got)
}

func TestPG16PadNoneAndRijndaelRoundTrips(t *testing.T) {
	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	plain := []byte("0123456789abcdef")
	key := []byte(pg16SampleKey)
	for _, cipherType := range []string{"aes-ecb/pad:none", "rijndael"} {
		t.Run(cipherType, func(t *testing.T) {
			ct, err := Encrypt(ctx, evalCtx, plain, key, cipherType)
			require.NoError(t, err)
			got, err := Decrypt(ctx, evalCtx, ct, key, cipherType)
			require.NoError(t, err)
			require.Equal(t, plain, got)
		})
	}
}

// TestPG16UnalignedPadNoneSQLState checks the 19-byte pad:none rows from the
// 2026-12-09 capture. Both ECB and CBC return SQLSTATE 39000.
func TestPG16UnalignedPadNoneSQLState(t *testing.T) {
	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	data := []byte(pg16UnalignedPlain)
	key := []byte(pg16SampleKey)
	want := fmt.Sprintf(encryptFailedFmt, fnEncrypt)
	for _, typ := range []string{"aes-ecb/pad:none", "aes-cbc/pad:none"} {
		t.Run(typ, func(t *testing.T) {
			_, err := Encrypt(ctx, evalCtx, data, key, typ)
			require.Equal(t, pgcode.ExternalRoutineInvocationException, pgerror.GetPGCode(err))
			require.EqualError(t, err, want)
			require.NotContains(t, err.Error(), pg16SampleKey)
			require.NotContains(t, err.Error(), pg16UnalignedPlain)
		})
	}
}
