# Changelog

## [0.3.0](https://github.com/open-platform-model/opm-portal/compare/v0.2.0...v0.3.0) (2027-01-02)


### Features

* **health:** explain the reasons of undoing and waiting, and note a missing right ([#98](https://github.com/open-platform-model/opm-portal/issues/98)) ([fa39198](https://github.com/open-platform-model/opm-portal/commit/fa391986e138a0a66c3ab03edfa075153803d965))

## [0.2.0](https://github.com/open-platform-model/opm-portal/compare/v0.1.0...v0.2.0) (2027-01-01)


### Features

* **ui:** show on packages and instances which prune value counts, and what decided it ([#96](https://github.com/open-platform-model/opm-portal/issues/96)) ([73c6e79](https://github.com/open-platform-model/opm-portal/commit/73c6e7940978680af99ac850685ffd17679e6f69))


### Bug Fixes

* **deps:** bump go to 1.27.4 ([#83](https://github.com/open-platform-model/opm-portal/issues/83)) ([0930ab2](https://github.com/open-platform-model/opm-portal/commit/0930ab256e0e947e41c35e04c0b412da867c3793))
* **deps:** patch GO-2026-7052 in x/net and the Go toolchain ([#88](https://github.com/open-platform-model/opm-portal/issues/88)) ([b8ab91c](https://github.com/open-platform-model/opm-portal/commit/b8ab91c5f7e44bf48a1523c0a6ad2aefe54e9eb8))
* **deps:** require Go 1.27.3 and bump fluxcd/cli-utils to 1.4.0 ([#69](https://github.com/open-platform-model/opm-portal/issues/69)) ([d2c9afa](https://github.com/open-platform-model/opm-portal/commit/d2c9afae0b17d2e97d1520bd008c47c6046b326a))
* **health:** explain the CoreMajorMismatch platform reason ([#93](https://github.com/open-platform-model/opm-portal/issues/93)) ([a3087af](https://github.com/open-platform-model/opm-portal/commit/a3087afb27d435abddd4bd7c4e2b7a39b34f2bdf))

## 0.1.0 (2026-10-21)


### ⚠ BREAKING CHANGES

* **api:** follow the controller rename ([#68](https://github.com/open-platform-model/opm-portal/issues/68))

### Features

* **api:** follow the controller rename ([#68](https://github.com/open-platform-model/opm-portal/issues/68)) ([cdc403f](https://github.com/open-platform-model/opm-portal/commit/cdc403f904a9e6e2b8b41e9695fba7b69080cbe3))
* **api:** serve the read API ([#17](https://github.com/open-platform-model/opm-portal/issues/17)) ([6abcd90](https://github.com/open-platform-model/opm-portal/commit/6abcd903dc614572359fd34a3c632cc6d6174ffe))
* **deploy:** run local mode in a Pod as a test tool ([#36](https://github.com/open-platform-model/opm-portal/issues/36)) ([5417c66](https://github.com/open-platform-model/opm-portal/commit/5417c66ba517c39392617c3e82922217050758ad))
* **local:** run the portal locally against a kubeconfig ([#20](https://github.com/open-platform-model/opm-portal/issues/20)) ([f1fb7be](https://github.com/open-platform-model/opm-portal/commit/f1fb7bef09ea0f7bd2e59e251a4d4b5044394e83))
* **ui:** align the instance and package pages with the canvas ([#48](https://github.com/open-platform-model/opm-portal/issues/48)) ([3eee72c](https://github.com/open-platform-model/opm-portal/commit/3eee72c6e3c7df3ee0189bd456263d75f8233f92))
* **ui:** align the Platform, Installed and Catalog pages with the canvas ([#47](https://github.com/open-platform-model/opm-portal/issues/47)) ([de8418c](https://github.com/open-platform-model/opm-portal/commit/de8418c4026c83a72d6a950561b0d4d546e45f08))
* **ui:** draw and explore the graph as the canvas does ([#49](https://github.com/open-platform-model/opm-portal/issues/49)) ([360382a](https://github.com/open-platform-model/opm-portal/commit/360382a3eb5512a1b0b97dd87cd6fe098cf2d257))
* **ui:** follow the canvas's flat look, tokens, tabs and state block ([#44](https://github.com/open-platform-model/opm-portal/issues/44)) ([5e34fc8](https://github.com/open-platform-model/opm-portal/commit/5e34fc8fc85fdccb12bbc26725d9331226f964a1))
* **ui:** redesign the web UI around Installed, providers and catalogs ([#39](https://github.com/open-platform-model/opm-portal/issues/39)) ([ad8b218](https://github.com/open-platform-model/opm-portal/commit/ad8b21811122551ba7114c82dbbda00b8a4314f0))
* **ui:** serve the portal UI ([#22](https://github.com/open-platform-model/opm-portal/issues/22)) ([9753874](https://github.com/open-platform-model/opm-portal/commit/9753874cd36654e2156b0cb51bd5593600cf0fe8))
* **ui:** show stale and loading states and the cluster entry name ([#51](https://github.com/open-platform-model/opm-portal/issues/51)) ([888edd4](https://github.com/open-platform-model/opm-portal/commit/888edd491b39b9754d461b3991ec4e35e0f52a63))
* **ui:** show the inventory and its revision on the root panel ([#50](https://github.com/open-platform-model/opm-portal/issues/50)) ([f681785](https://github.com/open-platform-model/opm-portal/commit/f6817856f90da943353ba410693cdabd025e55d6))
* **ui:** show the ready endpoints of a Service ([#53](https://github.com/open-platform-model/opm-portal/issues/53)) ([b36079b](https://github.com/open-platform-model/opm-portal/commit/b36079b72c059c41934bc26955e4068a551eb93b))


### Bug Fixes

* **deps:** bump Go modules, CI pins and digest-pin base images ([#41](https://github.com/open-platform-model/opm-portal/issues/41)) ([fd2084e](https://github.com/open-platform-model/opm-portal/commit/fd2084e7f0ee62c2c751cd910f6bc4c4288d139c))
* **deps:** bump golang.org/x/net past reachable advisories ([#63](https://github.com/open-platform-model/opm-portal/issues/63)) ([2804c86](https://github.com/open-platform-model/opm-portal/commit/2804c86e1494757d5e791733ee9c75564bcfc6f6))
* **deps:** require Go 1.26.10 ([#67](https://github.com/open-platform-model/opm-portal/issues/67)) ([7a15eee](https://github.com/open-platform-model/opm-portal/commit/7a15eeed5d5002c3bcc2b4471da9a1e7ffd996d3))
* **deps:** require Go 1.26.9 and build the image on it ([#64](https://github.com/open-platform-model/opm-portal/issues/64)) ([da66df9](https://github.com/open-platform-model/opm-portal/commit/da66df90524d0bfee70d601bb471af91a30dab0e))
* **stream:** bound revalidation by time and end streams at session expiry ([#26](https://github.com/open-platform-model/opm-portal/issues/26)) ([ade4e86](https://github.com/open-platform-model/opm-portal/commit/ade4e860494df05eeb2f9bd5695c69d7f994eca6))
* **stream:** send a change to a subscriber only when its rendered document changed ([88cf98a](https://github.com/open-platform-model/opm-portal/commit/88cf98a381344d2dc6e9b6c3f4ec55e0b7e6bf7c))
* **ui:** raise muted text and field border contrast and test the 360 px width ([#43](https://github.com/open-platform-model/opm-portal/issues/43)) ([c4ec564](https://github.com/open-platform-model/opm-portal/commit/c4ec564531e8b727e1601dbd888e4d5d044ccfe8))
