# Changelog

## [0.2.1](https://github.com/TrogonStack/provider-upjet-scylladb/compare/v0.2.0...v0.2.1) (2026-12-28)


### Bug Fixes

* **deps:** update kubernetes dependencies to v0.37.4 ([#33](https://github.com/TrogonStack/provider-upjet-scylladb/issues/33)) ([69916f6](https://github.com/TrogonStack/provider-upjet-scylladb/commit/69916f60d4b96c92aa1bf048032472d0f2c9431a))
* **deps:** update module dario.cat/mergo to v1.1.0 ([#47](https://github.com/TrogonStack/provider-upjet-scylladb/issues/47)) ([7caa9e6](https://github.com/TrogonStack/provider-upjet-scylladb/commit/7caa9e6d4608cad6019a8cb0240603fbfc6edb92))
* **deps:** update module github.com/crossplane/crossplane-runtime/v2 to v2.5.1 ([#43](https://github.com/TrogonStack/provider-upjet-scylladb/issues/43)) ([0556e80](https://github.com/TrogonStack/provider-upjet-scylladb/commit/0556e809f8830007e6498e2dd6985bfb885e76ce))
* **deps:** update module github.com/hashicorp/hcl/v2 to v2.26.0 ([#40](https://github.com/TrogonStack/provider-upjet-scylladb/issues/40)) ([4249a05](https://github.com/TrogonStack/provider-upjet-scylladb/commit/4249a05d4be59103bed4bc830ab755a66cc5c632))
* **deps:** update module google.golang.org/grpc to v1.86.0 ([#34](https://github.com/TrogonStack/provider-upjet-scylladb/issues/34)) ([d2b278d](https://github.com/TrogonStack/provider-upjet-scylladb/commit/d2b278d55c5c095029d45137edf8ab6b7677af0e))

## [0.2.0](https://github.com/TrogonStack/provider-upjet-scylladb/compare/v0.1.1...v0.2.0) (2026-12-02)


### Features

* provision keyspaces and rotate managed role credentials ([#21](https://github.com/TrogonStack/provider-upjet-scylladb/issues/21)) ([d19bec0](https://github.com/TrogonStack/provider-upjet-scylladb/commit/d19bec0df6161875dab3bdb59310e3ea224ad5c4))


### Bug Fixes

* **deps:** update module github.com/hashicorp/hcl/v2 to v2.25.0 ([#22](https://github.com/TrogonStack/provider-upjet-scylladb/issues/22)) ([d753589](https://github.com/TrogonStack/provider-upjet-scylladb/commit/d753589422985404605f4957bb6bf453398ddb71))

## [0.1.1](https://github.com/TrogonStack/provider-upjet-scylladb/compare/v0.1.0...v0.1.1) (2026-11-30)


### Bug Fixes

* **release:** classify failed operations without exposing diagnostics ([#18](https://github.com/TrogonStack/provider-upjet-scylladb/issues/18)) ([449eeb4](https://github.com/TrogonStack/provider-upjet-scylladb/commit/449eeb47af8c5011ce514038a5829eb203dbdc5a))

## 0.1.0 (2026-11-30)


### Features

* manage CQL access through Crossplane ([a964f18](https://github.com/TrogonStack/provider-upjet-scylladb/commit/a964f184533e29810cb20f0e8955f9dc5bf7ced5))
* reconcile database access with the TrogonStack Terraform provider ([41e3f66](https://github.com/TrogonStack/provider-upjet-scylladb/commit/41e3f668849c1a54ae8b47d2144364520d8bb33e))
* **release:** publish verifiable Crossplane packages ([#12](https://github.com/TrogonStack/provider-upjet-scylladb/issues/12)) ([4d74007](https://github.com/TrogonStack/provider-upjet-scylladb/commit/4d74007ac54d84fb4ff702824f7effcdea73b8d3))
* support Secret-based password authentication ([b1ac321](https://github.com/TrogonStack/provider-upjet-scylladb/commit/b1ac32132454020a0a5e737368717467557c1de7))
* use the TrogonStack Terraform provider for database access ([081daab](https://github.com/TrogonStack/provider-upjet-scylladb/commit/081daab6ddae5f5f9dd4560f65fe498964a39fc2))


### Bug Fixes

* **deps:** keep provider dependencies current ([c7eceda](https://github.com/TrogonStack/provider-upjet-scylladb/commit/c7ecedabcd89e5903baad9ae8c2f6ca42435f0ab))
* reconcile authoritative permissions on Cassandra ([e606993](https://github.com/TrogonStack/provider-upjet-scylladb/commit/e6069938b259efd766457b4f85fe4a19b6fe2b4c))
