<!-- Copyright 2026 Future Gadget Laboratories.

Licensed under the Apache License, Version 2.0. See licenses/APL.txt. -->

> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.

# pgcrypto cipher functions

## Overview

FGDb adds opt-in AES-CBC support to the PostgreSQL-compatible raw cipher builtins `encrypt`, `encrypt_iv`, `decrypt`, and `decrypt_iv` on `cockroach-oss`. These functions take data and key as `BYTES`, an IV as `BYTES` for the `_iv` variants, and a cipher type as `STRING`. They return `BYTES`.

## Spec

[PAR-005 pgcrypto](../spec/PAR-005-pgcrypto.md#1-goal-acceptance-criteria-gate-decision) defines cipher conformance (CRYPT-001), the disabled error contract (CRYPT-002), regression coverage for existing pgcrypto builtins (CRYPT-003), and `CREATE EXTENSION pgcrypto` compatibility (CRYPT-004). It also calls for an oracle vector table and shared SQL logic coverage. The [D41 conformance record](../../../pkg/sql/sem/builtins/pgcrypto/conformance/README.md) records approval of the OpenSSL success vectors on 2026-11-18.

## How it works

1. `pgcryptoBuiltins` in [`pkg/sql/sem/builtins/pgcrypto_builtins.go`](../../../pkg/sql/sem/builtins/pgcrypto_builtins.go#L54) dispatches SQL calls to `Encrypt`, `EncryptIV`, `Decrypt`, and `DecryptIV` in [`pkg/sql/sem/builtins/pgcrypto/pgcrypto.go`](../../../pkg/sql/sem/builtins/pgcrypto/pgcrypto.go#L25). All four overloads are registered as `Immutable`. Identical inputs yield identical ciphertext when enabled. The non-`_iv` variants use an all-zero IV. ECB ignores any IV.
2. `parseCipherType` in [`pkg/sql/sem/builtins/pgcrypto/cipher.go`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L57) accepts `<algorithm>[-<mode>][/pad:<padding>]`. The algorithm is `aes` or the alias `rijndael`. The mode is `cbc` (the default) or `ecb`. Padding is `pkcs` (the default) or `none`. Matching is case-insensitive. `aes` alone means `aes-cbc` with PKCS#7. An unknown type still returns the original text, including its original case.
3. `newAESBlock` in `cipher.go` uses Go's `crypto/aes`. `cryptCBC` and `cryptECB` apply the mode. `normalizeAESKey` accepts every key length. An empty key becomes 16 zero bytes. Lengths 1–16, 17–24, and 25–32 are zero-padded to 16, 24, and 32. A longer key uses only its first 32 bytes. `normalizeIV` zero-pads short IVs and clips long IVs to the first 16 bytes. An omitted or empty IV becomes 16 zero bytes.
4. `encryptNamed` calls `pkcs7Pad` for `pad:pkcs`, adding a full block for already aligned input, including empty data. `decryptNamed` checks ciphertext alignment and calls `pkcs7Unpad` to validate and remove padding. With `pad:none`, both directions require a multiple of 16 bytes and apply no padding. An unknown type returns SQLSTATE `22023` (`pgcode.InvalidParameterValue`) and `Cannot use "<type>": No such cipher algorithm`, with the type text echoed verbatim. Unaligned `pad:none` encryption, including AES-ECB, returns SQLSTATE `39000` (`pgcode.ExternalRoutineInvocationException`) and either `encrypt error: Encryption failed` or `encrypt_iv error: Encryption failed`. Unaligned ciphertext, a wrong key that fails the PKCS#7 check, and bad PKCS#7 padding return SQLSTATE `39000` and either `decrypt error: Decryption failed` or `decrypt_iv error: Decryption failed`. The `39000` text does not include key, plaintext, or ciphertext bytes.
5. Cipher calls return raw bytes and create no database objects. `createExtensionNode.startExec` in [`pkg/sql/create_extension.go`](../../../pkg/sql/create_extension.go#L44) accepts `CREATE EXTENSION pgcrypto` and records telemetry. The functions are already built into the SQL catalog.

## External references

- PostgreSQL documents the SQL signatures, cipher type grammar, default padding and IV handling. [pgcrypto raw encryption functions](https://www.postgresql.org/docs/current/pgcrypto.html#PGCRYPTO-RAW-ENCRYPTION-FUNCTIONS). The same section for the captured server is [PostgreSQL 16 raw encryption functions](https://www.postgresql.org/docs/16/pgcrypto.html#PGCRYPTO-RAW-ENCRYPTION-FUNCTIONS).
- PostgreSQL 16 lists `22023` (`invalid_parameter_value`) and `39000` (`external_routine_invocation_exception`) in the [error codes appendix](https://www.postgresql.org/docs/16/errcodes-appendix.html).
- The pgcrypto implementation is a public behavior reference only. This tree does not copy it. [contrib/pgcrypto/pgcrypto.c](https://git.postgresql.org/gitweb/?p=postgresql.git;a=blob;f=contrib/pgcrypto/pgcrypto.c)
- CockroachDB v23.2 documents `encrypt`, `decrypt`, both `_iv` variants, and `gen_random_bytes` in its column encryption examples. [Column Level Encryption](https://www.cockroachlabs.com/docs/v23.2/column-level-encryption)
- CockroachDB v23.2 lists `gen_random_uuid` among ID generation functions. [Functions and Operators](https://www.cockroachlabs.com/docs/v23.2/functions-and-operators#id-generation-functions)
- NIST specifies ECB in §6.1 and CBC in §6.2, and provides AES-CBC known-answer examples in Appendix F.2. [NIST SP 800-38A](https://csrc.nist.gov/pubs/sp/800/38/a/final)
- CMS specifies the PKCS#7 padding convention used here, including the full block on aligned input. [RFC 5652 §6.3](https://www.rfc-editor.org/rfc/rfc5652.html#section-6.3)
- OpenSSL documents the `enc` options for supplying a key and IV and disabling padding. [OpenSSL 3.0 `enc`](https://docs.openssl.org/3.0/man1/openssl-enc/)

## Configuration and gating

`feature.pgcrypto_ciphers.enabled` defaults to **OFF** (`false`). `featurePgcryptoCiphersEnabled` registers it as a public `settings.ApplicationLevel` boolean in [`pkg/sql/sem/builtins/pgcrypto/settings.go`](../../../pkg/sql/sem/builtins/pgcrypto/settings.go#L16). `cipherEnabled` reads the current value from `eval.Context` on every hook call.

```sql
SET CLUSTER SETTING feature.pgcrypto_ciphers.enabled = true;
```

Use `RESET CLUSTER SETTING feature.pgcrypto_ciphers.enabled` to restore the default or set it explicitly to `false` to disable. No restart is needed. The registration has no FGDb release-admission check. The setting controls future evaluations. Existing ciphertext remains in the caller's data.

With the gate off, the hooks return SQLSTATE `XXC01` (`pgcode.CCLRequired`) before cipher processing. The message is `<function> can only be used with a CCL distribution` for each of the four function names. The other pgcrypto builtins and `CREATE EXTENSION pgcrypto` use their existing paths.

## Spec → code → test cross-reference

The SQL anchors below refer to [`pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins). The Go test links point into `pkg/sql/sem/builtins/pgcrypto/`.

| Spec requirement | Code | Test |
| --- | --- | --- |
| [CRYPT-001](../spec/PAR-005-pgcrypto.md#L31) · Type grammar, defaults and PKCS#7 | [`cipher.go` · `parseCipherType`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L57), [`pkcs7Pad` and `pkcs7Unpad`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L157) | [`TestParseCipherType`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L271), [`TestCipherPKCS7Padding`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L154), [`TestCipherRoundTrip`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L112), [`cipher_builtins` · round trips](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L331) |
| CRYPT-001 · Aligned `pad:none` in both directions | [`cipher.go` · `encryptNamed` and `decryptNamed`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L201) | [`TestCipherNISTVectors`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L41), [`TestCipherConformanceVectors`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_vectors_test.go#L22), [`cipher_builtins` · round trip](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L349) and [known ciphertext](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L397) |
| CRYPT-001 · Determinism and zero IV | [`pgcrypto_builtins.go` · `encrypt` and `encrypt_iv` registrations](../../../pkg/sql/sem/builtins/pgcrypto_builtins.go#L172), [`cipher.go` · `normalizeIV`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L111) | [`TestCipherZeroIVDefault`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L92), [`TestCipherRoundTrip`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L112), [`cipher_builtins` · zero-IV equivalence and repeated encryption](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L404) |
| CRYPT-001 · Unknown type, alignment and padding | [`cipher.go` · `unsupportedCipherTypeError`, `encryptionFailedError`, `decryptionFailedError`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L281) | [`TestPG16CipherSQLStateOracle`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_oracle_test.go#L66), [`TestCipherUnsupportedTypeAllFunctions`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_oracle_test.go#L212), [`TestCipherDecryptIVFailureSQLState`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_oracle_test.go#L250), [`TestCipherUnalignedNoPadding`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L203), [`TestCipherBadPadding`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L169), [`TestPG16UnalignedPadNoneSQLState`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_success_test.go#L188), [`cipher_builtins` · `22023` and `39000` statements](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L513) |
| CRYPT-001 · Key length, case, `rijndael`, and ECB | [`cipher.go` · `normalizeAESKey`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L92), [`parseCipherType`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L57), [`cryptECB`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L128) | [`TestCipherKeyLengthAccepted`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L219), [`TestPG16CipherSuccessOracle`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_success_test.go#L67), [`TestPG16ECBRoundTripIgnoresIV`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_success_test.go#L165), [`cipher_builtins` · success capture](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L415) |
| [CRYPT-002](../spec/PAR-005-pgcrypto.md#L32) · Gate-off parity for four hooks | [`pgcrypto.go` · four hooks](../../../pkg/sql/sem/builtins/pgcrypto/pgcrypto.go#L25), [`cipher.go` · `cipherCCLRequiredError`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L271) | [`TestCipherHooksGate`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L321) checks hook messages, SQLSTATE `XXC01`, and both settings. [`ccl_functions`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L593) checks all four messages and SQLSTATE `XXC01`. |
| [CRYPT-003](../spec/PAR-005-pgcrypto.md#L33) · Existing builtins | [`pgcrypto_builtins.go` · `pgcryptoBuiltins`](../../../pkg/sql/sem/builtins/pgcrypto_builtins.go#L54) | [`digest`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L1), [`hmac`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L37), [`gen_salt_invalid_algo`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L71), [`gen_salt_bf`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L152), [`crypt_invalid_algo`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L170), [`crypt_bf`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L216), and [`gen_random_bytes`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L292). [`gen_random_uuid`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L62) also has existing coverage. |
| [CRYPT-004](../spec/PAR-005-pgcrypto.md#L34) · Extension statement succeeds | [`pkg/sql/create_extension.go` · `createExtensionNode.startExec`](../../../pkg/sql/create_extension.go#L44) | [`cipher_builtins` · `statement ok` / `CREATE EXTENSION pgcrypto`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L319) |
| [Conformance](../spec/PAR-005-pgcrypto.md#L35) · Key and IV lengths against reference vectors | [`cipher.go` · `normalizeAESKey`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L92), [`normalizeIV`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L111), [`cryptCBC` and `cryptECB`](../../../pkg/sql/sem/builtins/pgcrypto/cipher.go#L128) | [`TestCipherNISTVectors`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L41), [`TestCipherConformanceVectors`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_vectors_test.go#L22), [`TestCipherLongIVIsClipped`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_test.go#L257), [`TestPG16UnchangedCBCCiphertexts`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_oracle_test.go#L278), [`TestPG16CipherSuccessOracle`](../../../pkg/sql/sem/builtins/pgcrypto/cipher_pg16_success_test.go#L67), [`cipher_builtins` · OpenSSL vectors](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L362) and [success capture](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L415) |
| [Claims and tests](../spec/PAR-005-pgcrypto.md#L36) · Shared SQL fixture enables and resets the gate | [`settings.go` · `featurePgcryptoCiphersEnabled` and `cipherEnabled`](../../../pkg/sql/sem/builtins/pgcrypto/settings.go#L16) | [`TestLogic_pgcrypto_builtins`](../../../pkg/sql/logictest/tests/local/generated_test.go#L1523) runs [`cipher_builtins` · `SET`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L317), [`RESET`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L588), and then [`ccl_functions`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L593). The `skipif config 3node-tenant-default-configs` directives skip the setting changes and enabled cipher assertions. |

## How the tests prove it

`TestPG16CipherSQLStateOracle` loads [`conformance/pg16-oracle.tsv`](../../../pkg/sql/sem/builtins/pgcrypto/conformance/pg16-oracle.tsv). The file is the 2026-12-09 PostgreSQL 16.15 (`Debian 16.15-1.pgdg13+2`) error capture: 14 rows of SQL, SQLSTATE, and message. With `feature.pgcrypto_ciphers.enabled` true, the test calls the hook named in the row. A row with a second key encrypts with the first key and decrypts with the second. The test requires the captured SQLSTATE and the full message, and it requires that message to omit the key, IV, plaintext, and ciphertext. It also requires the file to keep the capture date and server version.

`TestCipherUnsupportedTypeAllFunctions` sends `foo`, an empty type, and `aes/pad:zero` through all four hooks. Each call must return SQLSTATE `22023` and `Cannot use "<type>": No such cipher algorithm`. `TestCipherDecryptIVFailureSQLState` covers `decrypt_iv` for unaligned `pad:none`, unaligned PKCS, and a 16-byte zero ciphertext. Each must return SQLSTATE `39000` and `decrypt_iv error: Decryption failed`. `TestCipherBadPadding`, `TestCipherUnalignedNoPadding`, and `TestParseCipherType` lock the same messages on the helper path. `TestParseCipherType` also accepts `AES`, `Aes-Cbc/Pad:PKCS`, `aes/PAD:NONE`, `rijndael`, `rijndael-cbc`, `aes-ecb`, and `aes-ecb/pad:none`, and it requires `FOO` and `Aes/Pad:Zero` to echo the original type text.

`TestPG16CipherSuccessOracle` loads [`conformance/pg16-oracle-success.tsv`](../../../pkg/sql/sem/builtins/pgcrypto/conformance/pg16-oracle-success.tsv). The file is the 2026-12-09 PostgreSQL 16.15 success capture: 19 rows of ciphertext hex. The test requires the header, the capture date, the server version, and that row count. With the gate on, every row's hook output must equal that hex. The same test requires that lengths 32, 33, and 40, including a different byte 33, share one ciphertext; that `AES`, `Aes-Cbc/Pad:PKCS`, `rijndael`, `rijndael-cbc`, and an empty IV share the `aes` ciphertext; that `aes-ecb` matches `encrypt_iv` with an IV; and that the two-block ECB row is two identical blocks. `TestCipherKeyLengthAccepted` checks lengths 0, 1, 16, 17, 24, 25, 32, 33, and 40, including the zero-pad for 17 and 25 bytes. Lengths 20 and 30 stay in the OpenSSL TSV. `TestPG16ECBRoundTripIgnoresIV` decrypts `hello ecb` and decrypts with a different IV. `TestPG16UnalignedPadNoneSQLState` requires SQLSTATE `39000` for the 19-byte `pad:none` input on both `aes-ecb` and `aes-cbc`.

`TestPG16UnchangedCBCCiphertexts` keeps two captures whose rules did not change. An 8-byte zero IV and a 17-byte key of `0x41` still succeed, and the ciphertext must be `db5f149a7caf0cd275ca18c203a212c9` and `d39e26c48103528e0a5d9303c35820dc`.

`TestCipherHooksGate` reads the registered default, which is false, then checks that all four hooks return SQLSTATE `XXC01` and the existing CCL messages. One of those checks uses an unknown type, so a disabled gate does not fall through to the new `22023` text. The success round trip runs only while the setting is true.

In SQL, `cipher_builtins` from the statement at [line 415](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L415) checks the captured success hex, and [line 513](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L513) checks the `22023` and `39000` texts. After reset, [`ccl_functions`](../../../pkg/sql/logictest/testdata/logic_test/pgcrypto_builtins#L593) checks the four `XXC01` messages. NIST rows and the OpenSSL CBC success rows stay as they were. `vectors.tsv` keeps the `bad_type` and `unaligned_error` messages and records `long_key_trunc` as AES-256 over the first 32 key bytes.

## Test evidence

| Check | Command and result |
| --- | --- |
| Formatting | `gofmt -l pkg/sql/sem/builtins/pgcrypto` on 2026-12-09. No files were listed. |
| `go vet` and `go test` | Not run. `pkg/inspectz/inspectzpb` is present only as `inspectz.proto`; the generated Go package is not in this tree. |
| `bazel test //pkg/sql/sem/builtins/pgcrypto:pgcrypto_test` | [Target and fixture embedding](../../../pkg/sql/sem/builtins/pgcrypto/BUILD.bazel#L20). Not run in this worktree. The target covers NIST known answers, OpenSSL vectors, both PostgreSQL 16.15 fixtures, and both gate states. |
| `bazel test //pkg/sql/logictest/tests/local:local_test --test_filter=TestLogic_pgcrypto_builtins` | Not run in this worktree. The `pgcrypto_builtins` file covers enabled SQL results, the success capture, the `22023` and `39000` cipher errors, extension creation, the existing builtins, and the four `XXC01` messages. |

The error fixture is [`pg16-oracle.tsv`](../../../pkg/sql/sem/builtins/pgcrypto/conformance/pg16-oracle.tsv). The success fixture is [`pg16-oracle-success.tsv`](../../../pkg/sql/sem/builtins/pgcrypto/conformance/pg16-oracle-success.tsv). Both headers record 2026-12-09 and PostgreSQL 16.15 (`Debian 16.15-1.pgdg13+2`). `TestPG16CipherSQLStateOracle` and `TestPG16CipherSuccessOracle` are the checks that FGDb matches every data row.

An OpenSSL 3 `enc` run with PKCS#7, a zero IV, and the key rules above reproduced every success hex in the capture, including empty-key AES-128, 32-byte AES-256, ECB, and the clipped IV. The same run reproduced `\x976a995f94cf4c1e24b6e2fb067e7a69` for `encrypt('abc', '', 'aes')` and `\x3a5086e3da9079da541beab3f1a8b229` for a 33-byte `0x41` key. Those two `abc` results are in the SQL fixture. The Go tests require the TSV hex.

Stock v23.2.15 OSS baseline capture for this feature and the wider logic config run remain pending. The four claim rows appear as examples in the spec. Registration in `fgdb/test/claims.yaml` and the PAR-001 updates remain follow-up.

## Limitations and differences

- FGDb implements AES, and the `rijndael` alias, in CBC and ECB with `pad:pkcs` or `pad:none`. Blowfish, 3DES, CAST5, DES, and other modes remain outside this implementation.
- Raw CBC provides confidentiality without authentication. The zero-IV overload is deterministic and reveals repeated plaintext under a fixed key. Callers can supply an IV via `encrypt_iv` and must retain it for `decrypt_iv`. ECB ignores the IV, so identical plaintext blocks produce identical ciphertext blocks.
- Unknown cipher types and encrypt/decrypt failures use the PostgreSQL 16.15 SQLSTATE and message from the 2026-12-09 capture. See the error table in [PAR-005](../spec/PAR-005-pgcrypto.md#cipher-failure-sqlstate). The `39000` text does not include key, plaintext, or ciphertext bytes.
- **Proposed, pending** — enabling `feature.pgcrypto_ciphers.enabled` by default. The current default is `false`.

## Change log

- 2026-11-18 · D41 approved the OpenSSL success vector set and kept the gate off by default.
- 2026-11-22 · PR #58 records the D41 fixture, adds SQL known-answer cases, and documents the cipher behavior and verification.
- 2026-12-09 · Unknown-type and encrypt/decrypt failure SQLSTATE and messages match the PostgreSQL 16.15 capture. The gate default stays false.
- 2026-12-09 · AES success paths match the PostgreSQL 16.15 capture for every key length, case-insensitive type names, the `rijndael` alias, and ECB. The gate default stays false.
