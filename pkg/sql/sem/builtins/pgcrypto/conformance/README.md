<!-- Copyright 2026 Future Gadget Laboratories.

Licensed under the Apache License, Version 2.0. See licenses/APL.txt. -->

# pgcrypto cipher conformance vectors

**Status: RECORDED and APPROVED (D41, Vincent, 2026-11-18 8:43 PM MT); default stays OFF.**

`vectors.tsv` records deterministic AES-CBC known-answer inputs and outputs for
this implementation. Regenerate it from this directory with
`./gen-vectors.sh`; the script uses fixed inputs and the OpenSSL CLI only for
cipher operations. Recorded oracle version: OpenSSL 3.0.13 30 Jan 2024
(`OpenSSL 3.0.13 30 Jan 2024 (Library: OpenSSL 3.0.13 30 Jan 2024)`).

| Source | Version | Date | Use / regeneration |
| --- | --- | --- | --- |
| NIST SP 800-38A, F.2 | SP 800-38A | 2001 | Existing NIST known-answer tests in `cipher_test.go`; AES-CBC behavior reference. |
| OpenSSL CLI | 3.0.13 | 2024-01-30 | Independent AES-CBC cipher oracle; `./gen-vectors.sh` regenerates `vectors.tsv`. |
| PostgreSQL pgcrypto documentation | Current online docs | accessed 2026-11-18 | Semantics reference: [Raw Encryption Functions](https://www.postgresql.org/docs/current/pgcrypto.html#PGCRYPTO-RAW-ENCRYPTION-FUNCTIONS). |
| PostgreSQL 16.15 pgcrypto | 16.15 (`Debian 16.15-1.pgdg13+2`) | 2026-12-09 | AES success hex in `pg16-oracle-aes-success.tsv`, unchanged `short_iv` and `key17` hex in `pg16-oracle-success.tsv`, and error rows in `pg16-oracle.tsv`. Behavior reference: [PostgreSQL 16 raw encryption functions](https://www.postgresql.org/docs/16/pgcrypto.html#PGCRYPTO-RAW-ENCRYPTION-FUNCTIONS) and [pgcrypto.c](https://git.postgresql.org/gitweb/?p=postgresql.git;a=blob;f=contrib/pgcrypto/pgcrypto.c). |
| Vincent D41 decision | approval | 2026-11-18 8:43 PM MT | Vector set approved; default remains off. |

The TSV covers AES-128/192/256 with PKCS padding and `pad:none`, supported type
spellings, PKCS plaintext lengths 0/1/15/16/17/32, aligned unpadded lengths
16/32, encrypt/decrypt round trips, normalized 5/20/30-byte keys, short/exact/
long IVs, zero-IV equivalence, invalid type, a key longer than 32 bytes, and
unaligned `pad:none` failure. The `bad_type` and `unaligned_error` rows use the
PostgreSQL 16.15 messages captured on 2026-12-09. Success rows are OpenSSL
vectors. `long_key_trunc` keeps the first 32 bytes and records the AES-256
ciphertext.

PostgreSQL documents IV clipping/zero-padding, the type grammar with default
CBC/PKCS behavior, and zero IV for calls without an IV. The 2026-12-09
PostgreSQL 16.15 capture also accepts an empty key, keys longer than 32 bytes,
case-insensitive type names, the `rijndael` alias, and AES-ECB. Those rows are
in `pg16-oracle-aes-success.tsv`. `pg16-oracle-success.tsv` holds the two
ciphertexts whose bytes did not change: an 8-byte zero IV (`short_iv`) and a
17-byte key (`key17`).

Unknown-type and encrypt/decrypt failure SQLSTATE and messages were captured
from PostgreSQL 16.15 on 2026-12-09. See `pg16-oracle.tsv` and the feature doc.
Enabling the setting by default remains **Proposed, pending**. The setting
remains `false` by default.
