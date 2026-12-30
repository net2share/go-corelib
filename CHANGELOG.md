# Changelog

## [0.1.21](https://github.com/net2share/go-corelib/compare/v0.1.20...v0.1.21) (2026-12-30)


### Bug Fixes

* **tui:** keep the title on the screen when a text is too long ([#57](https://github.com/net2share/go-corelib/issues/57)) ([feb890d](https://github.com/net2share/go-corelib/commit/feb890d032c4aedacdf9028fb5795ac49cbbda6e))

## [0.1.20](https://github.com/net2share/go-corelib/compare/v0.1.19...v0.1.20) (2026-12-30)


### Features

* **tui:** page keys in menus, Ctrl-U and Ctrl-W in text fields ([#56](https://github.com/net2share/go-corelib/issues/56)) ([a7b3b39](https://github.com/net2share/go-corelib/commit/a7b3b390eb438d084a86bb035854adba341652f8))


### Bug Fixes

* **tui:** do not take a signal as an answer ([#52](https://github.com/net2share/go-corelib/issues/52)) ([ead9249](https://github.com/net2share/go-corelib/commit/ead92493566ff0b7a672a16f3779f23d98ae41ec))
* **tui:** use the room of small terminals ([#53](https://github.com/net2share/go-corelib/issues/53)) ([f1476b7](https://github.com/net2share/go-corelib/commit/f1476b7df62c3b5aeff6e5fc18f4220ddb611c34))

## [0.1.19](https://github.com/net2share/go-corelib/compare/v0.1.18...v0.1.19) (2026-12-28)


### Bug Fixes

* **tui:** accept Ctrl-H as Backspace ([#48](https://github.com/net2share/go-corelib/issues/48)) ([090e9bb](https://github.com/net2share/go-corelib/commit/090e9bbdb94c89713eb9c3cc4937b354aed376db))
* **tui:** close "Press Enter" with the keys that close other screens ([#49](https://github.com/net2share/go-corelib/issues/49)) ([d92c887](https://github.com/net2share/go-corelib/commit/d92c887ddfca3606c4e1edf408c3084d619acb8f))
* **tui:** fit the screens on small terminals ([#44](https://github.com/net2share/go-corelib/issues/44)) ([36b24b4](https://github.com/net2share/go-corelib/commit/36b24b4c9b0559d155a3b43da2435a583c4ef861))
* **tui:** fix the keys that scroll far ([#47](https://github.com/net2share/go-corelib/issues/47)) ([2fccd7c](https://github.com/net2share/go-corelib/commit/2fccd7ce5042fb8bec451c9432bb02468f756c11))
* **tui:** keep a menu's header when it fits ([#51](https://github.com/net2share/go-corelib/issues/51)) ([e9c7a14](https://github.com/net2share/go-corelib/commit/e9c7a14ec4c9b055d14d18ccfd507860b8ecdb1d))
* **tui:** keep the hint gray after copying ([#45](https://github.com/net2share/go-corelib/issues/45)) ([606e3c5](https://github.com/net2share/go-corelib/commit/606e3c5723c87901f54df4682d4e2349fad32dce))
* **tui:** show both answers to a question on small screens ([#50](https://github.com/net2share/go-corelib/issues/50)) ([d6a5153](https://github.com/net2share/go-corelib/commit/d6a51538347006f3346176046430697390d79253))


### Documentation

* add the MIT license ([#41](https://github.com/net2share/go-corelib/issues/41)) ([a6a701b](https://github.com/net2share/go-corelib/commit/a6a701bf9d8ab4994d70ad892b4b43a8024cdc91))

## [0.1.18](https://github.com/net2share/go-corelib/compare/v0.1.17...v0.1.18) (2026-12-23)


### Features

* **binman:** check downloads against built-in hashes ([#39](https://github.com/net2share/go-corelib/issues/39)) ([1188501](https://github.com/net2share/go-corelib/commit/118850187e11d0225c63341b32a3b8811e1fc3e5))

## [0.1.17](https://github.com/net2share/go-corelib/compare/v0.1.16...v0.1.17) (2026-12-23)


### Bug Fixes

* **tui:** wrap long words instead of cutting them off ([#37](https://github.com/net2share/go-corelib/issues/37)) ([9908491](https://github.com/net2share/go-corelib/commit/990849172d73d59e2d43ea98d9e5e1378a6aab49))

## [0.1.16](https://github.com/net2share/go-corelib/compare/v0.1.15...v0.1.16) (2026-12-23)


### Bug Fixes

* scroll long menus and save the version manifest atomically ([#35](https://github.com/net2share/go-corelib/issues/35)) ([183c81e](https://github.com/net2share/go-corelib/commit/183c81eb97b006d0abeb1e530c42a84c3aed873a))

## [0.1.15](https://github.com/net2share/go-corelib/compare/v0.1.14...v0.1.15) (2026-12-23)


### Features

* **binman:** look up the latest release of a major version ([#33](https://github.com/net2share/go-corelib/issues/33)) ([6fe8be1](https://github.com/net2share/go-corelib/commit/6fe8be1e64cca1c9e22dc3767b2c0b2eedf31080))

## [0.1.14](https://github.com/net2share/go-corelib/compare/v0.1.13...v0.1.14) (2026-12-22)


### Bug Fixes

* **binman:** install atomically and bound downloads ([#29](https://github.com/net2share/go-corelib/issues/29)) ([fabb500](https://github.com/net2share/go-corelib/commit/fabb500bd0c16ba9c5a7ab935151f03e6e04dba3))
* **binman:** rank pre-releases below their release; test CI on go.mod's Go ([#32](https://github.com/net2share/go-corelib/issues/32)) ([a123718](https://github.com/net2share/go-corelib/commit/a1237181f7e82fb71f3c9d93cfc8d46ef64efc19))
* **tui:** edit input by character and mask passwords correctly ([#31](https://github.com/net2share/go-corelib/issues/31)) ([84f6ca3](https://github.com/net2share/go-corelib/commit/84f6ca3ac2856a0b921e868c416d8d607ba8f7e4))

## [0.1.13](https://github.com/net2share/go-corelib/compare/v0.1.12...v0.1.13) (2026-03-09)


### Features

* **binman:** add zip archive and dgst checksum support ([ba87b9a](https://github.com/net2share/go-corelib/commit/ba87b9a63496607a6ed29d505f724b7d2bfd4c1d))

## [0.1.12](https://github.com/net2share/go-corelib/compare/v0.1.11...v0.1.12) (2026-03-02)


### Features

* **tui:** add clipboard copy support to info view via OSC52 ([947bc47](https://github.com/net2share/go-corelib/commit/947bc476adb7ec6aeab8ee56219969669db086bc))

## [0.1.11](https://github.com/net2share/go-corelib/compare/v0.1.10...v0.1.11) (2026-02-24)


### Features

* add binman package for shared binary management ([2df227f](https://github.com/net2share/go-corelib/commit/2df227fedfe95db2e424544075538779c59db991))


### Documentation

* update README with binman package and missing tui APIs ([b4f958a](https://github.com/net2share/go-corelib/commit/b4f958afe2f845568e54ba3a7bba3eb70635f4ca))

## [0.1.10](https://github.com/net2share/go-corelib/compare/v0.1.9...v0.1.10) (2026-02-16)


### Bug Fixes

* **tui:** add paste support to fullscreen input ([3fa2a2b](https://github.com/net2share/go-corelib/commit/3fa2a2b3263cae2175a2a2c5efb8b6492f1341bf))

## [0.1.9](https://github.com/net2share/go-corelib/compare/v0.1.8...v0.1.9) (2026-02-14)


### Bug Fixes

* **tui:** widen box layout, add text wrapping, and fix progress auto-scroll ([ca4f11f](https://github.com/net2share/go-corelib/commit/ca4f11f3272a40f2095a749529a1dfaeaa74720c))

## [0.1.8](https://github.com/net2share/go-corelib/compare/v0.1.7...v0.1.8) (2026-02-11)


### Features

* **tui:** add separator support to menu options ([d498723](https://github.com/net2share/go-corelib/commit/d49872377caedd6acdc02086edf82b03e9b82226))

## [0.1.7](https://github.com/net2share/go-corelib/compare/v0.1.6...v0.1.7) (2026-02-07)


### Features

* **tui:** add session lifecycle to eliminate alt screen flickering ([e0a82dd](https://github.com/net2share/go-corelib/commit/e0a82ddb5eacb8829c49052780716354f3096320))

## [0.1.6](https://github.com/net2share/go-corelib/compare/v0.1.5...v0.1.6) (2026-02-05)


### Features

* **tui:** add Dismiss method to ProgressView ([a9cabd0](https://github.com/net2share/go-corelib/commit/a9cabd05de16fe6542493d37881058808e425c1e))

## [0.1.5](https://github.com/net2share/go-corelib/compare/v0.1.4...v0.1.5) (2026-02-01)


### Features

* **tui:** add text wrapping to ProgressView component ([272ff6e](https://github.com/net2share/go-corelib/commit/272ff6e2c3f0d948f88d2675dcd11814b553eb59))

## [0.1.4](https://github.com/net2share/go-corelib/compare/v0.1.3...v0.1.4) (2026-02-01)


### Features

* **tui:** add ShowInfo and ProgressView components ([b17f1d7](https://github.com/net2share/go-corelib/commit/b17f1d7bb8005cc9add4e4b1fe4fac5d745e9225))

## [0.1.3](https://github.com/net2share/go-corelib/compare/v0.1.2...v0.1.3) (2026-01-29)


### Features

* **tui:** add AppInfo footer and ShowList component ([#17](https://github.com/net2share/go-corelib/issues/17)) ([0877bbc](https://github.com/net2share/go-corelib/commit/0877bbc64e4fe62d849793e6bab836feeccc5692))

## [0.1.2](https://github.com/net2share/go-corelib/compare/v0.1.1...v0.1.2) (2026-01-29)


### Features

* **tui:** add fullscreen interactive components ([#15](https://github.com/net2share/go-corelib/issues/15)) ([bcae69f](https://github.com/net2share/go-corelib/commit/bcae69ff6f53721f544c53a0231d64dee39c1170))

## [0.1.1](https://github.com/net2share/go-corelib/compare/v0.1.0...v0.1.1) (2026-01-24)


### Features

* **tui:** migrate to lipgloss and add RequireRoot ([#13](https://github.com/net2share/go-corelib/issues/13)) ([128d76e](https://github.com/net2share/go-corelib/commit/128d76e0bb905d61140a749a19fb33456c5502df))


### Documentation

* remove license from readme ([080d97c](https://github.com/net2share/go-corelib/commit/080d97c5990348028f08c357a5eb29e2d47fbd73))

## 0.1.0 (2026-01-23)


### Features

* initial go-corelib with tui and osdetect packages ([#10](https://github.com/net2share/go-corelib/issues/10)) ([4946019](https://github.com/net2share/go-corelib/commit/49460190949fbcd6f28f364d1dec9b85cbe249bd))
