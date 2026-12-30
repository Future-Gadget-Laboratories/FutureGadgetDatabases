// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package pgcrypto

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/cockroachdb/cockroach/pkg/settings/cluster"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgcode"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgerror"
	"github.com/cockroachdb/cockroach/pkg/sql/sem/eval"
	"github.com/stretchr/testify/require"
)

//go:embed conformance/pg16-oracle.tsv
var pg16OracleTSV string

//go:embed conformance/pg16-oracle-success.tsv
var pg16OracleSuccessTSV string

const (
	pg16OracleHeader             = "id\tfunc\ttype\tkey\talt_key\tiv_hex\tdata\tsqlstate\tmessage\tsql"
	pg16OracleColumnCount        = 10
	pg16OracleErrorRows          = 14
	pg16OracleSuccessHeader      = "case-name\tdescription\texpected-hex"
	pg16OracleSuccessColumnCount = 3
	pg16OracleSuccessCases       = 2
	pg16CaptureDate              = "2026-12-09"
	pg16ServerVersion            = "PostgreSQL 16.15"
	pg16HexPrefix                = "hex:"
	pg16SamplePlain              = "abc"
	pg16SampleKey                = "key"
	pg16SampleAES                = "aes"
	pg16Absent                   = "-"
	// Case names in conformance/pg16-oracle-success.tsv. Ciphertexts were
	// captured 2026-12-09 from PostgreSQL 16.15 for inputs FGDb already accepts.
	pg16SuccessShortIV = "short_iv"
	pg16SuccessKey17   = "key17"
)

// pg16OracleCase is one error row from the PostgreSQL 16.15 capture.
type pg16OracleCase struct {
	id         string
	fn         string
	cipherType string
	key        string
	altKey     string
	ivHex      string
	data       string
	sqlstate   string
	message    string
	sql        string
}

type pg16Call struct {
	fn         string
	cipherType string
	data       []byte
	key        []byte
	iv         []byte
}

// TestPG16CipherSQLStateOracle checks each captured error row with the gate on.
// See docs/fgdb/features/pgcrypto.md.
func TestPG16CipherSQLStateOracle(t *testing.T) {
	require.Contains(t, pg16OracleTSV, pg16CaptureDate)
	require.Contains(t, pg16OracleTSV, pg16ServerVersion)

	ctx := context.Background()
	st := cluster.MakeTestingClusterSettings()
	evalCtx := eval.MakeTestingEvalContext(st)
	require.False(t, featurePgcryptoCiphersEnabled.Get(&st.SV))
	featurePgcryptoCiphersEnabled.Override(ctx, &st.SV, true)

	cases := loadPG16OracleCases(t)
	require.Len(t, cases, pg16OracleErrorRows)
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			err := runPG16OracleCase(t, ctx, &evalCtx, tc)
			require.Equal(t, pgcode.MakeCode(tc.sqlstate), pgerror.GetPGCode(err))
			require.EqualError(t, err, tc.message)
			assertPG16MessageHidesInputs(t, err, tc)
		})
	}
}

func loadPG16OracleCases(t *testing.T) []pg16OracleCase {
	t.Helper()
	var headerSeen bool
	var cases []pg16OracleCase
	for _, line := range strings.Split(pg16OracleTSV, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !headerSeen {
			require.Equal(t, pg16OracleHeader, line)
			headerSeen = true
			continue
		}
		tc, err := parsePG16OracleLine(line)
		require.NoError(t, err)
		cases = append(cases, tc)
	}
	require.True(t, headerSeen)
	return cases
}

// loadPG16OracleSuccess reads the captured success ciphertexts. Expected hex
// lives in conformance/pg16-oracle-success.tsv (captured 2026-12-09 from
// PostgreSQL 16.15), not in Go source.
func loadPG16OracleSuccess(t *testing.T) map[string]string {
	t.Helper()
	require.Contains(t, pg16OracleSuccessTSV, pg16CaptureDate)
	require.Contains(t, pg16OracleSuccessTSV, pg16ServerVersion)
	var headerSeen bool
	rows := make(map[string]string)
	for _, line := range strings.Split(pg16OracleSuccessTSV, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !headerSeen {
			require.Equal(t, pg16OracleSuccessHeader, line)
			headerSeen = true
			continue
		}
		fields := strings.Split(line, "\t")
		require.Lenf(t, fields, pg16OracleSuccessColumnCount, "pg16 oracle success row %q", line)
		name, description, expected := fields[0], fields[1], fields[2]
		require.NotEmpty(t, name, "pg16 oracle success case-name is empty")
		require.NotEmptyf(t, description, "pg16 oracle success description for %q is empty", name)
		require.NotEmptyf(t, expected, "pg16 oracle success expected-hex for %q is empty", name)
		decoded, err := hex.DecodeString(expected)
		require.NoErrorf(t, err, "pg16 oracle success expected-hex for %q", name)
		require.Lenf(t, decoded, 16, "pg16 oracle success expected-hex for %q", name)
		_, dup := rows[name]
		require.Falsef(t, dup, "duplicate pg16 oracle success case %q", name)
		rows[name] = expected
	}
	require.True(t, headerSeen, "pg16 oracle success header is missing")
	for _, name := range []string{pg16SuccessShortIV, pg16SuccessKey17} {
		_, ok := rows[name]
		require.Truef(t, ok, "missing pg16 oracle success row %q in conformance/pg16-oracle-success.tsv", name)
	}
	require.Len(t, rows, pg16OracleSuccessCases)
	return rows
}

// pg16OracleSuccessHex returns the captured ciphertext for a success case.
// A missing row fails the test; it is not skipped.
func pg16OracleSuccessHex(t *testing.T, name string) string {
	t.Helper()
	rows := loadPG16OracleSuccess(t)
	expected, ok := rows[name]
	require.Truef(t, ok, "missing pg16 oracle success row %q in conformance/pg16-oracle-success.tsv", name)
	return expected
}

func parsePG16OracleLine(line string) (pg16OracleCase, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != pg16OracleColumnCount {
		return pg16OracleCase{}, fmt.Errorf("pg16 oracle row %q has %d fields", line, len(fields))
	}
	call := fields[1] + "("
	if !strings.Contains(fields[9], call) {
		return pg16OracleCase{}, fmt.Errorf("pg16 oracle sql for %s does not call %s", fields[0], fields[1])
	}
	return pg16OracleCase{
		id: fields[0], fn: fields[1], cipherType: fields[2], key: fields[3],
		altKey: fields[4], ivHex: fields[5], data: fields[6],
		sqlstate: fields[7], message: fields[8], sql: fields[9],
	}, nil
}

func runPG16OracleCase(
	t *testing.T, ctx context.Context, evalCtx *eval.Context, tc pg16OracleCase,
) error {
	t.Helper()
	data, err := decodePG16Data(tc.data)
	require.NoError(t, err)
	iv, err := decodePG16IV(tc.ivHex)
	require.NoError(t, err)
	if tc.altKey == pg16Absent {
		_, err = callPG16(ctx, evalCtx, pg16Call{
			fn: tc.fn, cipherType: tc.cipherType, data: data, key: []byte(tc.key), iv: iv,
		})
		return err
	}
	require.True(t, tc.fn == fnDecrypt || tc.fn == fnDecryptIV, tc.id)
	ct, err := callPG16(ctx, evalCtx, pg16Call{
		fn: preludePG16Fn(tc.fn), cipherType: tc.cipherType, data: data, key: []byte(tc.key), iv: iv,
	})
	require.NoError(t, err)
	_, err = callPG16(ctx, evalCtx, pg16Call{
		fn: tc.fn, cipherType: tc.cipherType, data: ct, key: []byte(tc.altKey), iv: iv,
	})
	if err != nil {
		require.NotContains(t, err.Error(), hex.EncodeToString(ct))
	}
	return err
}

func preludePG16Fn(fn string) string {
	if fn == fnDecryptIV {
		return fnEncryptIV
	}
	return fnEncrypt
}

func callPG16(ctx context.Context, evalCtx *eval.Context, c pg16Call) ([]byte, error) {
	switch c.fn {
	case fnEncrypt:
		return Encrypt(ctx, evalCtx, c.data, c.key, c.cipherType)
	case fnEncryptIV:
		return EncryptIV(ctx, evalCtx, c.data, c.key, c.iv, c.cipherType)
	case fnDecrypt:
		return Decrypt(ctx, evalCtx, c.data, c.key, c.cipherType)
	case fnDecryptIV:
		return DecryptIV(ctx, evalCtx, c.data, c.key, c.iv, c.cipherType)
	default:
		return nil, fmt.Errorf("unknown pgcrypto function %q", c.fn)
	}
}

func decodePG16Data(value string) ([]byte, error) {
	if strings.HasPrefix(value, pg16HexPrefix) {
		return hex.DecodeString(strings.TrimPrefix(value, pg16HexPrefix))
	}
	return []byte(value), nil
}

func decodePG16IV(value string) ([]byte, error) {
	if value == pg16Absent {
		return nil, nil
	}
	return hex.DecodeString(value)
}

func assertPG16MessageHidesInputs(t *testing.T, err error, tc pg16OracleCase) {
	t.Helper()
	msg := err.Error()
	requireMessageOmits(t, msg, tc.key)
	requireMessageOmits(t, msg, tc.altKey)
	requireMessageOmits(t, msg, tc.ivHex)
	if strings.HasPrefix(tc.data, pg16HexPrefix) {
		requireMessageOmits(t, msg, strings.TrimPrefix(tc.data, pg16HexPrefix))
		return
	}
	requireMessageOmits(t, msg, tc.data)
}

func requireMessageOmits(t *testing.T, msg, secret string) {
	t.Helper()
	if secret == "" || secret == pg16Absent {
		return
	}
	require.NotContains(t, msg, secret)
}

// TestCipherUnsupportedTypeAllFunctions checks the three captured type strings
// on every cipher builtin.
func TestCipherUnsupportedTypeAllFunctions(t *testing.T) {
	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	iv := bytes.Repeat([]byte{0}, 16)
	data := []byte(pg16SamplePlain)
	key := []byte(pg16SampleKey)
	types := []struct {
		name       string
		cipherType string
	}{
		{name: "foo", cipherType: "foo"},
		{name: "empty", cipherType: ""},
		{name: "pad-zero", cipherType: "aes/pad:zero"},
	}
	for _, typ := range types {
		t.Run(typ.name, func(t *testing.T) {
			want := fmt.Sprintf(noSuchCipherFmt, typ.cipherType)
			check := func(err error) {
				t.Helper()
				require.Equal(t, pgcode.InvalidParameterValue, pgerror.GetPGCode(err))
				require.EqualError(t, err, want)
				require.NotContains(t, err.Error(), pg16SamplePlain)
				require.NotContains(t, err.Error(), pg16SampleKey)
			}
			_, err := Encrypt(ctx, evalCtx, data, key, typ.cipherType)
			check(err)
			_, err = Decrypt(ctx, evalCtx, data, key, typ.cipherType)
			check(err)
			_, err = EncryptIV(ctx, evalCtx, data, key, iv, typ.cipherType)
			check(err)
			_, err = DecryptIV(ctx, evalCtx, data, key, iv, typ.cipherType)
			check(err)
		})
	}
}

// TestCipherDecryptIVFailureSQLState covers decrypt_iv alignment and bad
// PKCS#7 padding. The captured fixture has the pad:none and wrong-key rows.
func TestCipherDecryptIVFailureSQLState(t *testing.T) {
	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	iv := bytes.Repeat([]byte{0}, 16)
	key := []byte(pg16SampleKey)
	want := fmt.Sprintf(decryptFailedFmt, fnDecryptIV)
	cases := []struct {
		name string
		data []byte
		typ  string
	}{
		{name: "unaligned-none", data: []byte(pg16SamplePlain), typ: "aes/pad:none"},
		{name: "unaligned-pkcs", data: []byte(pg16SamplePlain), typ: pg16SampleAES},
		{name: "bad-padding", data: bytes.Repeat([]byte{0}, 16), typ: pg16SampleAES},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecryptIV(ctx, evalCtx, tc.data, key, iv, tc.typ)
			require.Equal(t, pgcode.ExternalRoutineInvocationException, pgerror.GetPGCode(err))
			require.EqualError(t, err, want)
			require.NotContains(t, err.Error(), pg16SamplePlain)
			require.NotContains(t, err.Error(), pg16SampleKey)
		})
	}
}

// TestPG16SuccessPathsStayStrict locks the differences this change does not fix.
func TestPG16SuccessPathsStayStrict(t *testing.T) {
	ctx := context.Background()
	evalCtx := enabledPG16Eval(t, ctx)
	plain := []byte(pg16SamplePlain)
	key := []byte(pg16SampleKey)
	_, err := Encrypt(ctx, evalCtx, plain, nil, pg16SampleAES)
	require.Equal(t, pgcode.InvalidParameterValue, pgerror.GetPGCode(err))
	require.EqualError(t, err, fmt.Sprintf(invalidKeyLenFmt, 0))

	_, err = Encrypt(ctx, evalCtx, plain, bytes.Repeat([]byte{0x41}, 33), pg16SampleAES)
	require.Equal(t, pgcode.InvalidParameterValue, pgerror.GetPGCode(err))
	require.EqualError(t, err, fmt.Sprintf(invalidKeyLenFmt, 33))

	_, err = Encrypt(ctx, evalCtx, plain, key, "AES")
	require.Equal(t, pgcode.InvalidParameterValue, pgerror.GetPGCode(err))
	require.EqualError(t, err, fmt.Sprintf(noSuchCipherFmt, "AES"))
	_, err = Encrypt(ctx, evalCtx, plain, key, "aes-ecb")
	require.Equal(t, pgcode.InvalidParameterValue, pgerror.GetPGCode(err))
	require.EqualError(t, err, fmt.Sprintf(noSuchCipherFmt, "aes-ecb"))

	shortIV, err := EncryptIV(ctx, evalCtx, plain, key, bytes.Repeat([]byte{0}, 8), pg16SampleAES)
	require.NoError(t, err)
	require.Equal(t, pg16OracleSuccessHex(t, pg16SuccessShortIV), hex.EncodeToString(shortIV))
	key17, err := Encrypt(ctx, evalCtx, plain, bytes.Repeat([]byte{0x41}, 17), pg16SampleAES)
	require.NoError(t, err)
	require.Equal(t, pg16OracleSuccessHex(t, pg16SuccessKey17), hex.EncodeToString(key17))
}

func enabledPG16Eval(t *testing.T, ctx context.Context) *eval.Context {
	t.Helper()
	st := cluster.MakeTestingClusterSettings()
	evalCtx := eval.MakeTestingEvalContext(st)
	featurePgcryptoCiphersEnabled.Override(ctx, &st.SV, true)
	return &evalCtx
}
