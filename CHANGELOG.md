# Changelog

## 1.7.0 (2026-12-06)

### 🎯 Core

- ✨ **Multi-address binding**: Add `tcplisten.Addresses`, `ValidateAddresses`, `UnixSocketOptions.ValidateAddresses`, `CreateListeners`, and `CreateListenersWithOptions` to decode and bind multiple TCP and UNIX socket listen addresses with rollback on bind failure. See [PR #82](https://github.com/roadrunner-server/tcplisten/pull/82) and [roadrunner#2448](https://github.com/roadrunner-server/roadrunner/issues/2448).
