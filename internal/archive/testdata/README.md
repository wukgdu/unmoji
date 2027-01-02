# Committed archive fixtures

Small fixtures that run on every `go test ./...`, including CI where the
generated `testdata/` directory is not available.

- `rar*.rar`: from [markokr/rarfile](https://github.com/markokr/rarfile) test
  files, ISC license (`LICENSE.rarfile`). Password is `password`.
  `rar3-readonly-unix.rar` is RAR4, the `rar5-*` files are RAR5;
  `rar5-symlink-unix.rar` has a symlink, `rar5-psw.rar` has encrypted content,
  `rar5-hpsw.rar` has an encrypted header, `rar5-crc.rar` is a normal archive
  used for CRC checks.
- `t0.7z`, `t2.7z`, `t4.7z`: from
  [bodgit/sevenzip](https://github.com/bodgit/sevenzip) test data, BSD-3-Clause
  license (`LICENSE.sevenzip`). Password is `password`; `t2.7z` has an
  encrypted header and `t4.7z` has encrypted files with a plain header.
