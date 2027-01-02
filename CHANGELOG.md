# Changelog

## [0.178.0](https://github.com/mctlhq/mctl-telegram/compare/0.177.1...0.178.0) (2027-01-02)


### Features

* **oauth:** catalogue-only grant for the portal admin CIMD client ([cdff02f](https://github.com/mctlhq/mctl-telegram/commit/cdff02fbc2eea195711c24b69026f799823e3530))
* **oauth:** catalogue-only grant for the portal admin CIMD client ([d8dc701](https://github.com/mctlhq/mctl-telegram/commit/d8dc701b93de0d53a9dff6e9a74f55b78ecd9276))


### Bug Fixes

* **glovo:** answer 503, not 401, when the JWKS cannot be read ([fb3ed3e](https://github.com/mctlhq/mctl-telegram/commit/fb3ed3ef3dbf919b7ad64eb1ff8963b8a2440903))
* **oauth:** recheck admin and isolate the rate bucket of catalogue grants ([facb6b1](https://github.com/mctlhq/mctl-telegram/commit/facb6b1f7eeb56309711ed2d48ec6f656e095798))
* **oauth:** refuse a grace replay that returns a wide catalogue successor ([90c072f](https://github.com/mctlhq/mctl-telegram/commit/90c072fd1a6c703d228a2d5d5e5b0f68068027bf))

## [0.177.1](https://github.com/mctlhq/mctl-telegram/compare/0.177.0...0.177.1) (2027-01-01)


### Bug Fixes

* **auth:** answer 503, not 401, when a credential cannot be verified ([c8a970a](https://github.com/mctlhq/mctl-telegram/commit/c8a970aab4b1a115faaf67641606f051d971321b))


### Reverts

* **glovo:** move the JWKS change to its own pull request ([d1d4810](https://github.com/mctlhq/mctl-telegram/commit/d1d481002b1b60ee08fd82f2471bf5b986577f71))

## [0.177.0](https://github.com/mctlhq/mctl-telegram/compare/0.176.0...0.177.0) (2027-01-01)


### Features

* **telegram:** page list_dialogs and report dialog_scan ([51b50af](https://github.com/mctlhq/mctl-telegram/commit/51b50af12059bfdd49b34a9f3272bceacf5894f7))


### Bug Fixes

* **telegram:** always ask for a full dialog page ([82f5eed](https://github.com/mctlhq/mctl-telegram/commit/82f5eedb5b1797e5f635af599288195ec318fcea))
* **telegram:** compare the count when confirming a paged listing ([a312032](https://github.com/mctlhq/mctl-telegram/commit/a31203275eb2e6b2e608455f7dbb841fe1f8790d))
* **telegram:** confirm a paged dialog listing and bound its calls ([c667475](https://github.com/mctlhq/mctl-telegram/commit/c667475b10dbddf9bdbf6beba05696f4fe6e3931))
* **telegram:** do not call a listing complete when a dialog was dropped ([6dc97f5](https://github.com/mctlhq/mctl-telegram/commit/6dc97f5b4f5017dd8bde4643e435fdc8573a87da))
* **telegram:** do not count unnamed dialogs and state the live-list limit ([3a791c3](https://github.com/mctlhq/mctl-telegram/commit/3a791c3f6094bafdaefe7dbfaec3fc6a3be740de))

## [0.176.0](https://github.com/mctlhq/mctl-telegram/compare/0.175.2...0.176.0) (2027-01-01)


### Features

* **web:** invite undecided users to choose bot notifications ([818e60a](https://github.com/mctlhq/mctl-telegram/commit/818e60acbafa01ff4ae36a4ddde2d803e7a2eef2))
* **web:** invite undecided users to choose bot notifications ([daf5b56](https://github.com/mctlhq/mctl-telegram/commit/daf5b5623b4d42211dbdc14e0f6ee7f3ecb7b396))


### Bug Fixes

* count each dialog once and mark a partial chat picker ([482267b](https://github.com/mctlhq/mctl-telegram/commit/482267b81071094bc53bd07678da273236a49ac6))
* **deps:** bump grpc-gateway to 2.30.0 in the Glovo PoC module ([6d242ef](https://github.com/mctlhq/mctl-telegram/commit/6d242efa507467ef8b5f2e7bf0e550a1c382f07f))
* **oauth:** keep a refresh token sent as client_id out of the log ([c5bcfab](https://github.com/mctlhq/mctl-telegram/commit/c5bcfab7686be5d068d37502fad3c7d378356fc7))
* **oauth:** log only client ids the server knows on a refused refresh ([2015cf4](https://github.com/mctlhq/mctl-telegram/commit/2015cf499138f34e825afcb5ac8c3280412d3db1))
* **oauth:** log only the host of a URL client_id on a refused refresh ([d72eda2](https://github.com/mctlhq/mctl-telegram/commit/d72eda2c2eeca382a5b057dfe22f9a714811597a))
* **oauth:** log why a refresh token grant is refused ([1d2f37f](https://github.com/mctlhq/mctl-telegram/commit/1d2f37fd0d0fcf32567bcdb523249b466794ac4c))
* **oauth:** log why a refresh token grant is refused ([1fdac45](https://github.com/mctlhq/mctl-telegram/commit/1fdac4519f9e681f2cddd747423583b2f32cc8fb))
* **oauth:** say unverified when a client registration cannot be read ([f332f50](https://github.com/mctlhq/mctl-telegram/commit/f332f503c44fa998c6e4a32a03a362519170dbb4))
* **oauth:** shorten URL client_id in the remaining refresh refusals ([239df38](https://github.com/mctlhq/mctl-telegram/commit/239df38e693bfbc0f2fcef51cff51271b4ab83af))
* **oauth:** shorten URL client_id in the remaining refresh refusals ([ece8639](https://github.com/mctlhq/mctl-telegram/commit/ece8639581c4064cd95d9cd4f6d01962058bbd00))
* **pa:** repin get_messages and list_dialogs after their descriptions changed ([d20091b](https://github.com/mctlhq/mctl-telegram/commit/d20091bbf4e1e02c2e4ad4ba8192e72bbafda55c))
* **telegram:** keep the dialog scan within its budget and honest ([532aa4a](https://github.com/mctlhq/mctl-telegram/commit/532aa4a1f9579fcae2e6527edd5a6c4e1cb9c392))
* **telegram:** let get_message_context try a peer without an access_hash ([5bb75b2](https://github.com/mctlhq/mctl-telegram/commit/5bb75b2603a481d4b733da4f3286eaaf49c2fee7))
* **telegram:** log a cut dialog listing and test search cache seeding ([d8574c9](https://github.com/mctlhq/mctl-telegram/commit/d8574c939c4e2204ebb77ca3f735423a0571a6ce))
* **telegram:** name every sender and read chats found by search ([89d020a](https://github.com/mctlhq/mctl-telegram/commit/89d020af3efb53de2e668d6577142664b9b25a97))
* **telegram:** name the sender from the history reply and return from_id ([3a89c1e](https://github.com/mctlhq/mctl-telegram/commit/3a89c1ed6a200472cb2080959e48f407b43107e6))
* **telegram:** reach chats beyond the first page of list_dialogs ([bd57bd6](https://github.com/mctlhq/mctl-telegram/commit/bd57bd6442fada06b6fe0ef25c7c3da7cdc80b20))
* **telegram:** stop the dialog scan on no progress, count only visible chats ([f4c08b1](https://github.com/mctlhq/mctl-telegram/commit/f4c08b1ef4d06d17d0011f4e46704a9fa3bf3cd7))
* **web:** show addresses as sent on the broadcast approval page ([ce19352](https://github.com/mctlhq/mctl-telegram/commit/ce193525136767dd7bb628d33b375024142689d8))
* **web:** show addresses as sent on the broadcast approval page ([a497fd7](https://github.com/mctlhq/mctl-telegram/commit/a497fd78bf8cf47885365c8ff11711e2bed7466a))

## [0.175.2](https://github.com/mctlhq/mctl-telegram/compare/0.175.1...0.175.2) (2026-12-26)


### Bug Fixes

* **oauth:** compare the CIMD callback host in its browser ASCII form ([72f401b](https://github.com/mctlhq/mctl-telegram/commit/72f401bc72014b17032c3a23c4dc7cf129399380))
* **oauth:** refuse a CIMD callback whose host is not ASCII ([dc55fd8](https://github.com/mctlhq/mctl-telegram/commit/dc55fd8a61b677e22d077dc8af554b1c92a42a23))
* **oauth:** refuse Cloudflare's shared callback for CIMD clients ([4980a26](https://github.com/mctlhq/mctl-telegram/commit/4980a267a4710099645015ea77467ab084ea549b))
* **oauth:** refuse Cloudflare's shared callback for CIMD clients ([2c586c0](https://github.com/mctlhq/mctl-telegram/commit/2c586c016b0adba9254caad03608e16762e62edd))

## [0.175.1](https://github.com/mctlhq/mctl-telegram/compare/0.175.0...0.175.1) (2026-12-26)


### Bug Fixes

* **mcp:** return flood_wait at once when the wait cannot be slept ([b407c0f](https://github.com/mctlhq/mctl-telegram/commit/b407c0f307d00b770fb7e22b20ac779c63c2bfc4))
* **mcp:** return flood_wait at once when the wait cannot be slept ([b423573](https://github.com/mctlhq/mctl-telegram/commit/b4235730bcb6187012069383b52a9ef1797bcb7d))
* **mcp:** stop bulk media fetch on any flood wait that was not slept ([6a42d1f](https://github.com/mctlhq/mctl-telegram/commit/6a42d1fb3301b43fb681aec892284ae8b1d75861))
* **mcp:** stop downloading media after a flood wait but keep the page ([5ccd76c](https://github.com/mctlhq/mctl-telegram/commit/5ccd76c26962b5eb14657552d2a051c48f67b04b))

## [0.175.0](https://github.com/mctlhq/mctl-telegram/compare/0.174.1...0.175.0) (2026-12-24)


### Features

* **web:** use the shared Apps menu and ink icons from kit 0.29.0 ([f258913](https://github.com/mctlhq/mctl-telegram/commit/f2589130111d0392298db4d5feb2271f72c2a0c8))


### Bug Fixes

* **ui:** take the final Apps menu from kit 0.29.0 ([35d8820](https://github.com/mctlhq/mctl-telegram/commit/35d882048e874104f4b0dd7d084e70b4309fe25e))

## [0.174.1](https://github.com/mctlhq/mctl-telegram/compare/0.174.0...0.174.1) (2026-12-24)


### Bug Fixes

* **pa:** name the real AI providers on /privacy and in the consent ([39bf221](https://github.com/mctlhq/mctl-telegram/commit/39bf221a8b82671a09bdd032e567f77a0393d796))
* **pa:** name the real AI providers on /privacy and in the consent ([8cac55a](https://github.com/mctlhq/mctl-telegram/commit/8cac55ae5dc56c08ad9a469e0ad96e3cfb8276e8))

## [0.174.0](https://github.com/mctlhq/mctl-telegram/compare/0.173.1...0.174.0) (2026-12-23)


### Features

* **web:** move public pages to the 0.28.0 styles without the accent hue ([6a19705](https://github.com/mctlhq/mctl-telegram/commit/6a19705b50b867caa86c16e9756b4ca3ff6ce24e))
* **web:** move public pages to the 0.28.0 styles without the accent hue ([2eba866](https://github.com/mctlhq/mctl-telegram/commit/2eba866d89680518440ecd0640dbf1f1118c5185))

## [0.173.1](https://github.com/mctlhq/mctl-telegram/compare/0.173.0...0.173.1) (2026-12-23)


### Bug Fixes

* **web:** apply preview policy to direct root handler ([989c9ff](https://github.com/mctlhq/mctl-telegram/commit/989c9ffe15a34398602dff0c8b1f9f93d5f10741))
* **web:** exclude Telegram preview pages from indexing ([78414b5](https://github.com/mctlhq/mctl-telegram/commit/78414b5b269fa1914d246d42bd1c017a2202d0a9))
* **web:** exclude Telegram preview pages from indexing ([982a75a](https://github.com/mctlhq/mctl-telegram/commit/982a75a64b134aa7ab68e889f2accbc435ac4108))

## [0.173.0](https://github.com/mctlhq/mctl-telegram/compare/0.172.0...0.173.0) (2026-12-22)


### Features

* **web:** serve llms.txt and Markdown copies of the public pages for agents ([ad0d33f](https://github.com/mctlhq/mctl-telegram/commit/ad0d33fb5adf9c458f5f9b30a6490c1dc46961d1))


### Bug Fixes

* **web:** accept only RFC 9110 qvalues as Accept weights ([25963d3](https://github.com/mctlhq/mctl-telegram/commit/25963d318d93ad7e0f38e99bea84c981cb785255))
* **web:** advertise the origin when MCP is mounted at "/" ([579b16e](https://github.com/mctlhq/mctl-telegram/commit/579b16ebc52d304eac30b7e166445da8b40ccbdd))
* **web:** compare a "*" parameter value literally in negotiation ([b78aea4](https://github.com/mctlhq/mctl-telegram/commit/b78aea4dc8b444c9392c436623df2daad23135d2))
* **web:** do not unquote the Accept weight ([172d2f4](https://github.com/mctlhq/mctl-telegram/commit/172d2f403905f513e83b1bf78a342f847c326799))
* **web:** parse Accept parameters to the RFC 9110 grammar ([622785b](https://github.com/mctlhq/mctl-telegram/commit/622785b76d5132f9aa3dd8fd7b8ae5eb722c0397))
* **web:** parse media ranges as RFC 9110 tokens ([8a11069](https://github.com/mctlhq/mctl-telegram/commit/8a11069715ebbc53b19c817a2cc8abbf8ab8393c))
* **web:** reject */subtype media ranges ([7287550](https://github.com/mctlhq/mctl-telegram/commit/72875502d55d2498a019aa8067952ecde22ee793))
* **web:** treat a repeated Accept parameter as a malformed range ([916f5f7](https://github.com/mctlhq/mctl-telegram/commit/916f5f7266864522efb8bbcbd6010e36b92e5f16))
* **web:** trim only SP and HTAB as Accept whitespace ([a972a09](https://github.com/mctlhq/mctl-telegram/commit/a972a09b49c1d14ce0883b57b65677ca86fa3fef))

## [0.172.0](https://github.com/mctlhq/mctl-telegram/compare/0.171.1...0.172.0) (2026-12-21)


### Features

* **ui:** use the shared document template on the content pages ([2d91587](https://github.com/mctlhq/mctl-telegram/commit/2d915876962daaf2b31a2e0e5e0d651cb957052e))
* **ui:** use the shared document template on the content pages ([7c84f39](https://github.com/mctlhq/mctl-telegram/commit/7c84f395e954117a9e88143c375289de9accddf0))


### Bug Fixes

* **ui:** refresh the shared sheet and drop the unused page kind ([751721f](https://github.com/mctlhq/mctl-telegram/commit/751721f03aa09d433cd9effa47dae3e121546adc))

## [0.171.1](https://github.com/mctlhq/mctl-telegram/compare/0.171.0...0.171.1) (2026-12-19)


### Bug Fixes

* **ui:** make the Support link work on the sign-in pages ([cf353cf](https://github.com/mctlhq/mctl-telegram/commit/cf353cfb5c4118fb82775c584b35ab4f72b73746))
* **ui:** make the Support link work on the sign-in pages ([f1401b6](https://github.com/mctlhq/mctl-telegram/commit/f1401b692f2252e54161876e41f4632239fa750c))

## [0.171.0](https://github.com/mctlhq/mctl-telegram/compare/0.170.0...0.171.0) (2026-12-19)


### Features

* **ui:** give the sign-in and manage pages the shared site look ([abcd25d](https://github.com/mctlhq/mctl-telegram/commit/abcd25dc9aa83193120e0002f25c333a604a3e0d))
* **ui:** give the sign-in and manage pages the shared site look ([0494cef](https://github.com/mctlhq/mctl-telegram/commit/0494cefe4fad61b40b61bd6a893d96b2a69b5b31))


### Bug Fixes

* **ui:** style the h3 inside the sign-in card ([03f72f1](https://github.com/mctlhq/mctl-telegram/commit/03f72f1ef07aa11460288d54c19d694ff5016cec))

## [0.170.0](https://github.com/mctlhq/mctl-telegram/compare/0.169.0...0.170.0) (2026-12-19)


### Features

* **ui:** use the shared first block and page parts ([7e39adc](https://github.com/mctlhq/mctl-telegram/commit/7e39adc8cb00520fb602c345238d3b65c8a8cc51))
* **ui:** use the shared first block and page parts ([5b846ed](https://github.com/mctlhq/mctl-telegram/commit/5b846ed4f54b2ebe2a15e6c92426739800ef9334))

## [0.169.0](https://github.com/mctlhq/mctl-telegram/compare/0.168.1...0.169.0) (2026-12-19)


### Features

* **ui:** use the shared service row, footer and fonts ([d102472](https://github.com/mctlhq/mctl-telegram/commit/d102472d2d03ba78df973600e9bd8fb221fe9ca9))
* **ui:** use the shared service row, footer and fonts ([18e8426](https://github.com/mctlhq/mctl-telegram/commit/18e842682862afb26ffd267a56d1da3ad9fb9314))

## [0.168.1](https://github.com/mctlhq/mctl-telegram/compare/0.168.0...0.168.1) (2026-12-18)


### Bug Fixes

* the Job Feed host is jf.mctl.ai, not jb.mctl.ai ([5369bc4](https://github.com/mctlhq/mctl-telegram/commit/5369bc4bf535cc16d6bcc6c86c234a88283f727e))
* **ui:** drop the Approach link from the MCTL menu ([5f1482e](https://github.com/mctlhq/mctl-telegram/commit/5f1482e586b8a0dcebdf9ca529c31ebdc38c8522))
* **ui:** drop the Approach link from the MCTL menu ([dc42618](https://github.com/mctlhq/mctl-telegram/commit/dc426186609fd83ca63217a71ea1aef480461e99))

## [0.168.0](https://github.com/mctlhq/mctl-telegram/compare/0.167.0...0.168.0) (2026-12-14)


### Features

* **ui:** follow the system theme and tidy the mobile landing ([7479edc](https://github.com/mctlhq/mctl-telegram/commit/7479edcc45e350a8445159c7107a6e782a091cd7))
* **ui:** follow the system theme and tidy the mobile landing ([7f0a97b](https://github.com/mctlhq/mctl-telegram/commit/7f0a97b7297fa8f8ecfb3d3600f68bed030367b5))

## [0.167.0](https://github.com/mctlhq/mctl-telegram/compare/0.166.0...0.167.0) (2026-12-14)


### Features

* pin Telegram styles to ui.mctl.ai 0.23.0 ([bdef2a4](https://github.com/mctlhq/mctl-telegram/commit/bdef2a4c14c605dd39258d7bc052f8ed1c6932be))
* pin Telegram styles to ui.mctl.ai 0.23.0 ([a8feb8b](https://github.com/mctlhq/mctl-telegram/commit/a8feb8b4cef2a045dd4f2fc9166a16d7efb1bad8))
* use one bar and the hub footer on Telegram ([f137944](https://github.com/mctlhq/mctl-telegram/commit/f137944f6842f55c27a4140536e8abab7324b94c))
* use one bar and the hub footer on Telegram ([746060f](https://github.com/mctlhq/mctl-telegram/commit/746060f722038d28a7ff30a18bb176ded2c68c37))

## [0.166.0](https://github.com/mctlhq/mctl-telegram/compare/0.165.1...0.166.0) (2026-12-13)


### Features

* align Telegram public navigation and simplify setup ([65c3ec6](https://github.com/mctlhq/mctl-telegram/commit/65c3ec65f8c3a130f958809dbd928061914b7405))
* align Telegram public navigation and simplify setup ([55326fd](https://github.com/mctlhq/mctl-telegram/commit/55326fde02801579db1abd287064641b2a092832))


### Bug Fixes

* dismiss the app directory when keyboard focus leaves ([6577e14](https://github.com/mctlhq/mctl-telegram/commit/6577e14a27f72fb79644b1b3b0d98bfa015001f2))
* dismiss the app directory when keyboard focus leaves ([39367dd](https://github.com/mctlhq/mctl-telegram/commit/39367dd413568444a6c8b734901a05ad8f42ff0f))
* preserve mobile focus order and support browsers without popovers ([25f093f](https://github.com/mctlhq/mctl-telegram/commit/25f093f73b058a47f163c1e78de3b049c4d6c4f5))
* restore directory focus across responsive layouts ([7dc1c69](https://github.com/mctlhq/mctl-telegram/commit/7dc1c69f6a6e963692a29524fa788cbccff29445))
* restore directory focus across responsive layouts ([32e56df](https://github.com/mctlhq/mctl-telegram/commit/32e56df5bfa91ffd46b1bf6b89388ac6411bd3c8))
* retain focus for nested mobile links in both browser event orders ([24abc9e](https://github.com/mctlhq/mctl-telegram/commit/24abc9e0385ecd3480bb535caae7ed39e758131c))
* retain keyboard focus when the closed directory switches layout ([c2b3f74](https://github.com/mctlhq/mctl-telegram/commit/c2b3f746778d90c49e4761c3897e86e3de270809))

## [0.165.1](https://github.com/mctlhq/mctl-telegram/compare/0.165.0...0.165.1) (2026-12-11)


### Bug Fixes

* address review on [#1710](https://github.com/mctlhq/mctl-telegram/issues/1710) (support page, single get_media audit row, stale docs) ([5bd75c7](https://github.com/mctlhq/mctl-telegram/commit/5bd75c7e1223b18cc26dcda9920dc58a04abd161))
* **mcp:** keep consent with the owner and drop model-answered confirm steps ([93b9409](https://github.com/mctlhq/mctl-telegram/commit/93b9409d7b4cfac23687d5bb875f684d31d58c12))
* **mcp:** keep consent with the owner and drop model-answered confirm steps ([4f98159](https://github.com/mctlhq/mctl-telegram/commit/4f98159b8b5bbe9526a30e2a0d2d1f25c0a96cfa))

## [0.165.0](https://github.com/mctlhq/mctl-telegram/compare/0.164.0...0.165.0) (2026-12-11)


### Features

* **agents:** issue-1589-spike-pa-portable-personal-dashboard-mcp ([9103863](https://github.com/mctlhq/mctl-telegram/commit/910386374e09295f0a503b425924e191e5304ae0))
* **mcpui:** redesign the Telegram Workspace app ([ab876ed](https://github.com/mctlhq/mctl-telegram/commit/ab876ed298b59419c14cd7124f4717ebba668032))
* **mcpui:** redesign the Telegram Workspace app ([d6d967f](https://github.com/mctlhq/mctl-telegram/commit/d6d967feca8877a60210484c27cfc838e4922b76))
* **tools:** say whether a chat offers reactions when a message has none ([bd88815](https://github.com/mctlhq/mctl-telegram/commit/bd888156885e0562b5039984613b47857ef5b046))
* **tools:** say whether a chat offers reactions when a message has none ([265f407](https://github.com/mctlhq/mctl-telegram/commit/265f4072b26b37448bdcfc9398c2b20469b6ac75))


### Bug Fixes

* **agentapi:** log the detail of a refused job binding ([cb5ab6c](https://github.com/mctlhq/mctl-telegram/commit/cb5ab6c57f5572a2c802db57311ef02b7873a325)), closes [#1271](https://github.com/mctlhq/mctl-telegram/issues/1271)
* **agent:** persist denial codes with transactional action audits ([f6e93a1](https://github.com/mctlhq/mctl-telegram/commit/f6e93a1eae2819f5a303ba34d40f979e8c980722))
* **deps:** bump Go to 1.26.12 for net/http vulnerabilities ([30f2929](https://github.com/mctlhq/mctl-telegram/commit/30f292958fe563a89c5b423bab7d335e4965dda4))
* **deps:** bump Go to 1.26.12 for net/http vulnerabilities ([c0106b7](https://github.com/mctlhq/mctl-telegram/commit/c0106b7954bd62a72dfecdd0715199f5284122c3))
* give Local Bridge results the sponsored notice too ([2e298a9](https://github.com/mctlhq/mctl-telegram/commit/2e298a99fad6d76bfe5eb420b681dd8c531af1a7))
* keep model directives out of tool descriptions ([b744121](https://github.com/mctlhq/mctl-telegram/commit/b7441212ea57de98f89acb0073b6e57dba92811f))
* keep model directives out of tool descriptions ([ecc9dfa](https://github.com/mctlhq/mctl-telegram/commit/ecc9dfa724483dcd39962311d3e8623f29691c03))
* **mcpui:** harden own-message detection and host style handling ([6d4b852](https://github.com/mctlhq/mctl-telegram/commit/6d4b852545b82253c0b718f52c07a50544fd3aeb))
* **mcp:** use upstream OpenTelemetry names for mcp.* span attributes ([fccbfa6](https://github.com/mctlhq/mctl-telegram/commit/fccbfa6c07f5db0f7ce688db694ff1fa19bb6c09))
* **mcp:** use upstream OpenTelemetry names for mcp.* span attributes ([f9cb5b7](https://github.com/mctlhq/mctl-telegram/commit/f9cb5b799bedb4a2720e593b40b7f365cfb1ab74)), closes [#658](https://github.com/mctlhq/mctl-telegram/issues/658)
* **pa:** span status for denied admission and approval_pending ([3aeb55e](https://github.com/mctlhq/mctl-telegram/commit/3aeb55e26c34167d9d65007d3d003417a0a83922))

## [0.164.0](https://github.com/mctlhq/mctl-telegram/compare/0.163.0...0.164.0) (2026-12-09)


### Features

* **agents:** issue-1680-s1a-declarative-mcp-runtime-local-fixtur ([d594435](https://github.com/mctlhq/mctl-telegram/commit/d59443524d14ab987518b3d16b17d5ea256a5e53))
* **agents:** issue-1680-s1a-declarative-mcp-runtime-local-fixtur ([18c0ba2](https://github.com/mctlhq/mctl-telegram/commit/18c0ba2925be5be6d4cbc5ca88e04bc2d9d8b46b))
* **portal:** enable get_message_context and set_dialog_state ([5e39c78](https://github.com/mctlhq/mctl-telegram/commit/5e39c7816611102c8e9e7e963f8db5858dde76cf))
* **portal:** enable get_message_context and set_dialog_state ([eb8d972](https://github.com/mctlhq/mctl-telegram/commit/eb8d972002fb5bfbc9b72532bfce698db73a426b))
* **tools:** archive and mute a chat ([89865a9](https://github.com/mctlhq/mctl-telegram/commit/89865a9ba3de2e66572bca7c23184244bace9af5))
* **tools:** archive and mute a chat ([bf2c19e](https://github.com/mctlhq/mctl-telegram/commit/bf2c19e50ac3841f0d5bd3680b6056fe33ed7fd7))
* **tools:** read one message with its context ([0d24216](https://github.com/mctlhq/mctl-telegram/commit/0d24216d39a70f16e94f5abac9ecf807d9f0bc90))
* **tools:** read one message with its context ([e50276a](https://github.com/mctlhq/mctl-telegram/commit/e50276a197b697b5520881d73c75aca6f19c07ee))
* **tools:** read reaction counts and list pinned messages ([c15b7e3](https://github.com/mctlhq/mctl-telegram/commit/c15b7e3dbbcd42ab4e9bb44429150042364d32ed))
* **tools:** read reaction counts and list pinned messages ([8b66bff](https://github.com/mctlhq/mctl-telegram/commit/8b66bff4276b267c77210d806e59488f352da286))
* **tools:** reply to a specific message in draft_reply ([1748548](https://github.com/mctlhq/mctl-telegram/commit/1748548733eb6262f6a12dba8b486d74f04a3579))
* **tools:** reply to a specific message in draft_reply ([2d58bca](https://github.com/mctlhq/mctl-telegram/commit/2d58bca03554de8da598217b32a07cbfff0fb6b2))


### Bug Fixes

* **mcpdecl:** bound callTimeout before scaling; refuse any second YAML doc ([969c4ec](https://github.com/mctlhq/mctl-telegram/commit/969c4ec223151d90be390aada1e5c241c6e8cf60))
* **mcpdecl:** refuse zero page size and unpaired surrogate escapes ([fb2ae96](https://github.com/mctlhq/mctl-telegram/commit/fb2ae96159161938635b1d419764494679b6006c))
* **mcpdecl:** require list inputs to accept their own cursors ([7363ac4](https://github.com/mctlhq/mctl-telegram/commit/7363ac49519efcf42f2e717404f74f1097ad5166))
* **mcpdecl:** require list outputs to accept their own cursors ([23c35ca](https://github.com/mctlhq/mctl-telegram/commit/23c35cad057f131067bb191129075ba836f15a94))
* **pa:** record claim-failure cancellations as claim_failed ([f488e3d](https://github.com/mctlhq/mctl-telegram/commit/f488e3d74c6f327009b742a2709c9a864d8a56ad))
* **pa:** record claim-failure cancellations as claim_failed ([d6f851b](https://github.com/mctlhq/mctl-telegram/commit/d6f851b670c7196e709ae8cbefa903e7e19883b3))
* **pa:** tell the model when a run offers no tools ([2efba14](https://github.com/mctlhq/mctl-telegram/commit/2efba14d809c40d11c4d01dc3017a17febbb30d6))
* **pa:** tell the model when a run offers no tools ([7c6dec2](https://github.com/mctlhq/mctl-telegram/commit/7c6dec2f89d03284c44f000cf2a98384ff68c729))
* **tools:** accept min reaction data, the counts are complete ([4d6bfae](https://github.com/mctlhq/mctl-telegram/commit/4d6bfae5ec0495a5ef9c8ccb50006fe4088d2e54))
* **tools:** do not flag the edge of history as incomplete context ([7a4e8de](https://github.com/mctlhq/mctl-telegram/commit/7a4e8de4f419d7160db0ed0ee6634f31795ba45a))
* **tools:** keep a chat's other notification settings when muting ([1595772](https://github.com/mctlhq/mctl-telegram/commit/1595772411432bfaa1ea8f72b120915642d21bee))
* **tools:** treat an empty link as absent ([1de75eb](https://github.com/mctlhq/mctl-telegram/commit/1de75eb57eede9c3e4f9741553f812dd548f58c7))

## [0.163.0](https://github.com/mctlhq/mctl-telegram/compare/0.162.8...0.163.0) (2026-12-06)


### Features

* **agents:** issue-1621-spike-mcp-telegram-news-feed-mtproto-api ([25c6fc7](https://github.com/mctlhq/mctl-telegram/commit/25c6fc714fd0f4f2625cd366f0f4bc737f823ba1))
* **agents:** issue-1622-spike-pa-telegram-dictator-personal-assi ([cbfcd35](https://github.com/mctlhq/mctl-telegram/commit/cbfcd357a818c3d7b5ac13b4ea06d5b773c31cb1))


### Bug Fixes

* trace Telegram Workspace metadata in discovery responses ([51d9809](https://github.com/mctlhq/mctl-telegram/commit/51d9809083c4b415a31a5fcfe85f79a9685e7584))

## [0.162.8](https://github.com/mctlhq/mctl-telegram/compare/0.162.7...0.162.8) (2026-12-06)


### Bug Fixes

* **oauth:** stale-if-error for CIMD documents, count client-host refusals ([d22cfc0](https://github.com/mctlhq/mctl-telegram/commit/d22cfc054dfefd7d674bd5101920578f4ee2ed24))
* **oauth:** stale-if-error for CIMD documents, count client-host refusals ([7cac000](https://github.com/mctlhq/mctl-telegram/commit/7cac0005e476d4e5b82e52e07d7c7415627bf9ee)), closes [#1675](https://github.com/mctlhq/mctl-telegram/issues/1675)

## [0.162.7](https://github.com/mctlhq/mctl-telegram/compare/0.162.6...0.162.7) (2026-12-05)


### Bug Fixes

* **agent:** never read an edited Saved Messages message as a command ([2ed98f5](https://github.com/mctlhq/mctl-telegram/commit/2ed98f54589250ea896f58e66a7de69d0ba78ecf))
* **agent:** never read an edited Saved Messages message as a command ([c6c900e](https://github.com/mctlhq/mctl-telegram/commit/c6c900e51ff3ddc12db73f858e49d3555c3723d6))

## [0.162.6](https://github.com/mctlhq/mctl-telegram/compare/0.162.5...0.162.6) (2026-12-05)


### Bug Fixes

* **agent:** accept only listed pool names on each claim route ([d370f52](https://github.com/mctlhq/mctl-telegram/commit/d370f52115896ce504b100302f5bf2ebcb3ca8a1))
* **agent:** accept only listed pool names on each claim route ([91abbd0](https://github.com/mctlhq/mctl-telegram/commit/91abbd09cd46d35f5ace2288a18a7c8e645b77f6)), closes [#1644](https://github.com/mctlhq/mctl-telegram/issues/1644)
* **agent:** do not act on replayed updates after enabling the listener ([64174da](https://github.com/mctlhq/mctl-telegram/commit/64174da04166423b1dbfd02b6da5964544a474f8))
* **agent:** do not act on replayed updates after enabling the listener ([e9ffeeb](https://github.com/mctlhq/mctl-telegram/commit/e9ffeebdebc7aaab83fa49d37bd1b61def899c39)), closes [#1647](https://github.com/mctlhq/mctl-telegram/issues/1647)
* **agent:** fold every white space in the unanswered-chat label ([8c523ec](https://github.com/mctlhq/mctl-telegram/commit/8c523ecb85f2ac7e6cce71e3fac04baae4f52a27)), closes [#1646](https://github.com/mctlhq/mctl-telegram/issues/1646)
* **agent:** keep the shared-key pool test meaningful ([ed1ab11](https://github.com/mctlhq/mctl-telegram/commit/ed1ab11f2ce850fc7b007d32f0aebfd9bb8f383f))
* **agent:** notify on unknown audience class, sanitize peer label ([008a022](https://github.com/mctlhq/mctl-telegram/commit/008a022480263223240c1138b4a790a5b7838388))
* **agent:** tell the owner which chat a job left without a reply ([406cc18](https://github.com/mctlhq/mctl-telegram/commit/406cc18c6a5f18dd87a0a7263832eb44243bfe2d))
* **agent:** tell the owner which chat a job left without a reply ([1903330](https://github.com/mctlhq/mctl-telegram/commit/1903330edfa1750e876b0308b2874a826dde9c59)), closes [#1646](https://github.com/mctlhq/mctl-telegram/issues/1646)
* **pa:** bind fragment after_seq into the sealed AAD ([3b4e3c0](https://github.com/mctlhq/mctl-telegram/commit/3b4e3c06d88edeba64dcbcf7b3b29e51964146e9))
* **pa:** bind fragment after_seq into the sealed AAD ([b3c5131](https://github.com/mctlhq/mctl-telegram/commit/b3c51310364ca9172bfe66747689775a157f8a9e)), closes [#1664](https://github.com/mctlhq/mctl-telegram/issues/1664)

## [0.162.5](https://github.com/mctlhq/mctl-telegram/compare/0.162.4...0.162.5) (2026-12-05)


### Bug Fixes

* **pa:** keep a message sent during a run after that run's answer ([ac5e98b](https://github.com/mctlhq/mctl-telegram/commit/ac5e98b051bc4f5b59ea0bb858432071fa1f0102))
* **pa:** keep a message sent during a run after that run's answer ([cfff514](https://github.com/mctlhq/mctl-telegram/commit/cfff514ba959c529fb01cb11f5b95421678f8286))

## [0.162.4](https://github.com/mctlhq/mctl-telegram/compare/0.162.3...0.162.4) (2026-12-05)


### Bug Fixes

* **connectfunnel:** judge connection attempts over one hour ([76182f7](https://github.com/mctlhq/mctl-telegram/commit/76182f78370a78beca2d74882e754af979904546))
* **connectfunnel:** judge connection attempts over one hour ([0749ee8](https://github.com/mctlhq/mctl-telegram/commit/0749ee80a28c9ef813e0eb058b724f1c48b5ffc9)), closes [#1657](https://github.com/mctlhq/mctl-telegram/issues/1657)

## [0.162.3](https://github.com/mctlhq/mctl-telegram/compare/0.162.2...0.162.3) (2026-12-05)


### Bug Fixes

* **deps:** upgrade go-jose to 4.1.6 and chi to 5.4.0 ([905b260](https://github.com/mctlhq/mctl-telegram/commit/905b26066ebe3ff10dc10b1a6f762e914ac03617))
* **deps:** upgrade go-jose to 4.1.6 and chi to 5.4.0 ([b3e28a5](https://github.com/mctlhq/mctl-telegram/commit/b3e28a5367e69f0d8541a1d193ef9479b918b46b))

## [0.162.2](https://github.com/mctlhq/mctl-telegram/compare/0.162.1...0.162.2) (2026-12-04)


### Bug Fixes

* **oauth:** accept localhost loopback redirects from CIMD documents ([daf959b](https://github.com/mctlhq/mctl-telegram/commit/daf959ba0bb3f40fa9f7922292f330d6e52756cb))
* **oauth:** accept localhost loopback redirects from CIMD documents ([dad3ea0](https://github.com/mctlhq/mctl-telegram/commit/dad3ea0d2ac3e63ca36ab569ea48ed3b32d77f59)), closes [#1651](https://github.com/mctlhq/mctl-telegram/issues/1651)

## [0.162.1](https://github.com/mctlhq/mctl-telegram/compare/0.162.0...0.162.1) (2026-12-04)


### Bug Fixes

* **agent:** let a job redraft a reply denied only for its text ([2a808a9](https://github.com/mctlhq/mctl-telegram/commit/2a808a97f8fdadd72d74e59392abfeaf7288c16a))
* **agent:** let a job redraft a reply denied only for its text ([8e98158](https://github.com/mctlhq/mctl-telegram/commit/8e981587b99b8cdff47a744b8ae925ddf529dbdf))
* **mcp:** count a missing peer or message as the caller's error ([a2c3092](https://github.com/mctlhq/mctl-telegram/commit/a2c309283ba010d98fdc5073963ab38398e11b3a))
* **mcp:** count a missing peer or message as the caller's error ([f54cf32](https://github.com/mctlhq/mctl-telegram/commit/f54cf322b9366cc42c9105aa4c51085262c8063d))

## [0.162.0](https://github.com/mctlhq/mctl-telegram/compare/0.161.0...0.162.0) (2026-12-03)


### Features

* **assistants:** hr-recruiter 0.1.2 autonomy pilot (admin visibility) ([c3c51c9](https://github.com/mctlhq/mctl-telegram/commit/c3c51c9c3b939be5fe4d663d58d568fff49b80e9))
* **assistants:** hr-recruiter 0.1.2 autonomy pilot, admin visibility ([ae09e1a](https://github.com/mctlhq/mctl-telegram/commit/ae09e1ab93f2cbedec688d6ee650860616817bb0))
* **assistants:** hr-recruiter 0.1.3, no reply intent waits for the owner ([3a5a419](https://github.com/mctlhq/mctl-telegram/commit/3a5a41988a4a321ced8e40e81cb0d8a9ac912952))
* **assistants:** hr-recruiter 0.1.3, no reply intent waits for the owner ([74209c3](https://github.com/mctlhq/mctl-telegram/commit/74209c398c06edc16013da1b800d452f4956cedc))
* **assistants:** hr-recruiter 0.1.4, tell the owner what waits for them ([ca919fc](https://github.com/mctlhq/mctl-telegram/commit/ca919fc56a20687fabd656fdd75ee5b4b8aa7ea4))
* **assistants:** hr-recruiter 0.1.4, tell the owner what waits for them ([d563424](https://github.com/mctlhq/mctl-telegram/commit/d56342452938d35bac614c0e9d6505681fea8982))
* **assistants:** let admin:users callers install admin-visibility versions ([06ec958](https://github.com/mctlhq/mctl-telegram/commit/06ec958021f75fc065caa9fbec9be8fb18c08e0a))
* **assistants:** let admin:users callers install admin-visibility versions ([ffa66da](https://github.com/mctlhq/mctl-telegram/commit/ffa66da84146b3370ab7c061a953eea02b2c6462))


### Bug Fixes

* **agent:** forget the skip reason of a disabled listener profile ([4e35a94](https://github.com/mctlhq/mctl-telegram/commit/4e35a946b225df496e8bc7941106cb0c98f49163))
* **agent:** report listener-enabled profiles that never listen ([9ba83bb](https://github.com/mctlhq/mctl-telegram/commit/9ba83bbb26f0329e566aa761c4265188f3ee5943))
* **agent:** report listener-enabled profiles that never listen ([758b79e](https://github.com/mctlhq/mctl-telegram/commit/758b79e2d75eb1d1801b5ecf1147dcec63f77bb5))
* **listener:** log what became of an ingested message ([eaa1430](https://github.com/mctlhq/mctl-telegram/commit/eaa1430aaf75d5d231303a014a6a5c20611b8ac0))
* **listener:** log what became of an ingested message ([2321118](https://github.com/mctlhq/mctl-telegram/commit/232111818522e54b0e490c2eaabf8e3dd4268811))
* **server:** apply LOG_LEVEL ([835101c](https://github.com/mctlhq/mctl-telegram/commit/835101cb809d59e11402b409dc604b3a1ca40bca))
* **server:** apply LOG_LEVEL ([862fc07](https://github.com/mctlhq/mctl-telegram/commit/862fc0796fa4118a861cedf0e2043842672f7f47))

## [0.161.0](https://github.com/mctlhq/mctl-telegram/compare/0.160.0...0.161.0) (2026-12-03)


### Features

* **pa:** extract the PA server half into internal/paserver and cmd/pa-server ([25ada51](https://github.com/mctlhq/mctl-telegram/commit/25ada51d2b4c568a6ce7bb3d48cff47045c4384a))
* **pa:** extract the PA server half into internal/paserver and cmd/pa-server ([568cdfc](https://github.com/mctlhq/mctl-telegram/commit/568cdfc6a1b307af715bd9ef2bd7885e327d6242))


### Bug Fixes

* **pa:** build the connection manager independent of PA_ENABLED ([3d6f737](https://github.com/mctlhq/mctl-telegram/commit/3d6f7373a94c18b2519db42766163f15c6c2e8bf))
* **pa:** build the connection manager independent of PA_ENABLED ([c94aaed](https://github.com/mctlhq/mctl-telegram/commit/c94aaed36e50d473cc04e119fb74339689816a1d))
* **pa:** clamp a huge Retry-After before it overflows Duration ([5258399](https://github.com/mctlhq/mctl-telegram/commit/5258399df5aa54eb92f26d190f1c437a34025907))
* **pa:** retry tools/list on 429 and 502/503/504 before failing the job ([208ddd8](https://github.com/mctlhq/mctl-telegram/commit/208ddd81c0d5acce9b5a4787fca86f785251e8e0))
* **pa:** retry tools/list on 429 and 502/503/504 before failing the job ([fe83d79](https://github.com/mctlhq/mctl-telegram/commit/fe83d7919c3e8aa759f960268bc3e830b7ade7f2)), closes [#1620](https://github.com/mctlhq/mctl-telegram/issues/1620)

## [0.160.0](https://github.com/mctlhq/mctl-telegram/compare/0.159.1...0.160.0) (2026-12-02)


### Features

* **agent-worker:** AGENT_OPENAI_EXTRA_BODY for the openai runner ([af85394](https://github.com/mctlhq/mctl-telegram/commit/af85394919c2c6ea8daee24f1671b5b0e138e742))
* **agent-worker:** AGENT_OPENAI_EXTRA_BODY for the openai runner ([a2e5957](https://github.com/mctlhq/mctl-telegram/commit/a2e5957a06725f242ab43d2bc0eebe3563809223))
* **agent-worker:** keep a response excerpt in provider errors ([7e6f2ca](https://github.com/mctlhq/mctl-telegram/commit/7e6f2ca925bbd218f03315b69123c3673525f541))


### Bug Fixes

* **pa:** keep the price-source check out of jobs.go ([c8b08ff](https://github.com/mctlhq/mctl-telegram/commit/c8b08ffff852e6316d3182f3b8aaf9f2d880e90d))
* **pa:** report an uncompared returned model as absent ([4dad68e](https://github.com/mctlhq/mctl-telegram/commit/4dad68e8e76765b2cc4192255b513c06d0640d53))
* **pa:** separate PA model metric slots and share the price-source check ([e8dd948](https://github.com/mctlhq/mctl-telegram/commit/e8dd948e35938ba0a44c1bc82818b6d906065e03))
* **pa:** separate PA model metric slots and share the price-source check ([1cbdf58](https://github.com/mctlhq/mctl-telegram/commit/1cbdf5830be1c790bd982ded93bc1f1035d0fb3f)), closes [#1577](https://github.com/mctlhq/mctl-telegram/issues/1577)

## [0.159.1](https://github.com/mctlhq/mctl-telegram/compare/0.159.0...0.159.1) (2026-12-01)


### Bug Fixes

* **pa:** let withdrawals through a spent rate window ([df5cbef](https://github.com/mctlhq/mctl-telegram/commit/df5cbef853533c1e2abfe3174d863fbadebb7642))
* **pa:** let withdrawals through a spent rate window ([9027b49](https://github.com/mctlhq/mctl-telegram/commit/9027b49eee967e7af330ac21e014427609733570)), closes [#1603](https://github.com/mctlhq/mctl-telegram/issues/1603)
* **pa:** mute /permissions answers past twice the rate limit ([ccf2ec6](https://github.com/mctlhq/mctl-telegram/commit/ccf2ec6740a02759d42c3df9e236ff76a0bcfef1)), closes [#1603](https://github.com/mctlhq/mctl-telegram/issues/1603)

## [0.159.0](https://github.com/mctlhq/mctl-telegram/compare/0.158.0...0.159.0) (2026-11-30)


### Features

* **agents:** issue-1582-feat-pa-complete-1566-phase-b-default-of ([be0492f](https://github.com/mctlhq/mctl-telegram/commit/be0492f1f80616648102fd0f1f5c9b5e63e3e5a5))


### Bug Fixes

* **pa:** name the conversation size when reading stops ([7c0cb24](https://github.com/mctlhq/mctl-telegram/commit/7c0cb24ddf4b8fa3b89e0a2c922652dd4d4c30df))
* **pa:** name the conversation size when reading stops ([d2c49d6](https://github.com/mctlhq/mctl-telegram/commit/d2c49d631767ea23b409e6c0325cfca278934802)), closes [#1591](https://github.com/mctlhq/mctl-telegram/issues/1591)
* **pa:** send a duplicated tool result to the model once ([4967783](https://github.com/mctlhq/mctl-telegram/commit/496778367db58981cb84691657d166da5fe392bd))
* **pa:** send a duplicated tool result to the model once ([fe4e069](https://github.com/mctlhq/mctl-telegram/commit/fe4e0697103d1f9fc535bb4dc9aa770db3e9b85f)), closes [#1594](https://github.com/mctlhq/mctl-telegram/issues/1594)

## [0.158.0](https://github.com/mctlhq/mctl-telegram/compare/0.157.0...0.158.0) (2026-11-30)


### Features

* **pa:** raise the context ceiling to 64000 tokens ([6e39eea](https://github.com/mctlhq/mctl-telegram/commit/6e39eeaf73c5679ce72bbef85f15f59f17cc0e18))
* **pa:** raise the context ceiling to 64000 tokens ([6b1f92b](https://github.com/mctlhq/mctl-telegram/commit/6b1f92b84bc575296b87a1c69f5d37450042b9ea)), closes [#1585](https://github.com/mctlhq/mctl-telegram/issues/1585)


### Bug Fixes

* **pa:** keep runs under the context ceiling instead of abandoning them ([9b8c194](https://github.com/mctlhq/mctl-telegram/commit/9b8c194c9f80e1e523ef04a4152ffb13e978b775))
* **pa:** keep runs under the context ceiling instead of abandoning them ([cea5062](https://github.com/mctlhq/mctl-telegram/commit/cea5062c140cae54053b717a78afda49fb9579be)), closes [#1585](https://github.com/mctlhq/mctl-telegram/issues/1585)
* **pa:** tell the model why a tool call got no approval card ([f0293c0](https://github.com/mctlhq/mctl-telegram/commit/f0293c0b0b0c45d19dc99b7369c55ef5b2c0caee))
* **pa:** tell the model why a tool call got no approval card ([5af720e](https://github.com/mctlhq/mctl-telegram/commit/5af720ed741c7f6bb01384d9f587f36af6219957)), closes [#1521](https://github.com/mctlhq/mctl-telegram/issues/1521)

## [0.157.0](https://github.com/mctlhq/mctl-telegram/compare/0.156.0...0.157.0) (2026-11-30)


### Features

* **agents:** issue-1446-feat-pa-provider-model-identity-token-us ([28b3e48](https://github.com/mctlhq/mctl-telegram/commit/28b3e48cd4825e96fdde6f3581131d3e07352008))
* **agents:** issue-1446-feat-pa-provider-model-identity-token-us ([bb89af1](https://github.com/mctlhq/mctl-telegram/commit/bb89af16a5a0f0997abab2f6471080fcd1caff56))
* **agents:** issue-1566-feat-pa-end-to-end-tracing-and-stage-lat ([c125d7f](https://github.com/mctlhq/mctl-telegram/commit/c125d7f3cc1cfbf86d03ad1be8c79cecab720c31))
* **agents:** issue-1566-feat-pa-end-to-end-tracing-and-stage-lat ([678435c](https://github.com/mctlhq/mctl-telegram/commit/678435c176e57dbbb9ff0a9c7313395fd7fc4564))
* **agents:** issue-1572-perf-test-make-internal-pa-tests-faster ([b8441f4](https://github.com/mctlhq/mctl-telegram/commit/b8441f4bc11332004e088ef8fe30cf5ef8fe6eb2))


### Bug Fixes

* **agents:** address P1/P2 codex findings on issue-1566-feat-pa-end-to-end-tracing-and-stage-lat ([6652b0d](https://github.com/mctlhq/mctl-telegram/commit/6652b0dcc89889a823e1aea3ba780d32428fbe33))

## [0.156.0](https://github.com/mctlhq/mctl-telegram/compare/0.155.1...0.156.0) (2026-11-29)


### Features

* **messages:** return text-URL links behind message words ([a09ee6b](https://github.com/mctlhq/mctl-telegram/commit/a09ee6bc30cdcc301dd8dee82db7117b259d1e30))


### Bug Fixes

* **messages:** refuse a link with a port-only authority ([addbc2d](https://github.com/mctlhq/mctl-telegram/commit/addbc2d90d10692ade2ab6665429224a7682f6ff))

## [0.155.1](https://github.com/mctlhq/mctl-telegram/compare/0.155.0...0.155.1) (2026-11-29)


### Bug Fixes

* **pa:** mount the pool token mint route when the PA is enabled ([0844d8d](https://github.com/mctlhq/mctl-telegram/commit/0844d8d8965cb6564f91f2a96790da05e83913b0))
* **pa:** mount the pool token mint route when the PA is enabled ([6696492](https://github.com/mctlhq/mctl-telegram/commit/66964923a24189facd09e793045acdda268f99c0))

## [0.155.0](https://github.com/mctlhq/mctl-telegram/compare/0.154.0...0.155.0) (2026-11-29)


### Features

* **mcp:** add the sign-in audience report and its view ([af6e318](https://github.com/mctlhq/mctl-telegram/commit/af6e318b854daeb0e2f91ef07d97317e062a4bef))
* **mcp:** add the sign-in audience report and its view ([6b2a9f0](https://github.com/mctlhq/mctl-telegram/commit/6b2a9f0923f22daa52dfd82e5bdc3568c933ba78))
* **pa:** Vault transit KEK with Kubernetes auth for production ([98c347b](https://github.com/mctlhq/mctl-telegram/commit/98c347b373f0ca04b0781a8ac40b4a78664e17b6))


### Bug Fixes

* **local:** give the bridge daemon a peer cache ([e1ad339](https://github.com/mctlhq/mctl-telegram/commit/e1ad33929b3fd144d1c45dd79fb86b1766fd287a))
* **local:** give the bridge daemon a peer cache ([c933fc5](https://github.com/mctlhq/mctl-telegram/commit/c933fc503289b6be3480a35e597d08f040253fc6))
* **mcp:** name the drawn range in the audience view ([ec3f26d](https://github.com/mctlhq/mctl-telegram/commit/ec3f26d61dff5b614a3d209bd6b172ab1660d3c0))
* **pa:** address review nits on the transit Kubernetes login ([25209b0](https://github.com/mctlhq/mctl-telegram/commit/25209b051cc8734241444219a99a294b601276b6)), closes [#1539](https://github.com/mctlhq/mctl-telegram/issues/1539)

## [0.154.0](https://github.com/mctlhq/mctl-telegram/compare/0.153.0...0.154.0) (2026-11-29)


### Features

* **pa:** tell the model to pass alice device ids, not names ([fea8995](https://github.com/mctlhq/mctl-telegram/commit/fea899566cf74463c76f67c75ea8bc0fda0f7434))


### Bug Fixes

* **telegram:** take a missing access hash from the dialog list ([a13d64d](https://github.com/mctlhq/mctl-telegram/commit/a13d64d1e5f45b813953d08d94efa0da3a409ac4))
* **telegram:** take a missing access hash from the dialog list ([78d1c92](https://github.com/mctlhq/mctl-telegram/commit/78d1c92c6be328e699dbab38e40ae88c9fcfaf95)), closes [#1536](https://github.com/mctlhq/mctl-telegram/issues/1536)

## [0.153.0](https://github.com/mctlhq/mctl-telegram/compare/0.152.1...0.153.0) (2026-11-29)


### Features

* **oauth:** count completed sign-ins by country and language ([6bd6c0d](https://github.com/mctlhq/mctl-telegram/commit/6bd6c0d2eac75a344b885fa490813c5313d7ee4b))
* **oauth:** count completed sign-ins by country and language ([bc265eb](https://github.com/mctlhq/mctl-telegram/commit/bc265eb707e54c0a49dcb6d9fbe6c29c3f7f73d2))

## [0.152.1](https://github.com/mctlhq/mctl-telegram/compare/0.152.0...0.152.1) (2026-11-29)


### Miscellaneous Chores

* release 0.152.1 ([7ef8ccd](https://github.com/mctlhq/mctl-telegram/commit/7ef8ccdeafcc4c7514e053e11f0ccd40cc89aed8))

## [0.152.0](https://github.com/mctlhq/mctl-telegram/compare/0.151.0...0.152.0) (2026-11-28)


### Features

* **agents:** issue-1430-spike-pa-postgresql-job-queue-polling-cl ([86f9451](https://github.com/mctlhq/mctl-telegram/commit/86f94517e949da55023cc2ba4dabbc3d2d2620a1))
* **pa:** let the light card switch a wall switch on and off ([d45e086](https://github.com/mctlhq/mctl-telegram/commit/d45e086ce4120f40142ecdd9b9647cd33fa73036))
* **pa:** let the light card switch a wall switch on and off ([879abe4](https://github.com/mctlhq/mctl-telegram/commit/879abe412392f46f15cb381e621ec5eb8510d1fa))


### Bug Fixes

* **oauth:** tell a re-submitted finished sign-in it already completed ([92c5c1e](https://github.com/mctlhq/mctl-telegram/commit/92c5c1ee9d5a3535c0dbbf34df2b8a6e86eecc32))
* **oauth:** tell a re-submitted finished sign-in it already completed ([d877311](https://github.com/mctlhq/mctl-telegram/commit/d877311d77e675779b74ccf1e5253ef7330f588d))
* **server:** serve /mcp when the URL carries invisible characters ([844e1de](https://github.com/mctlhq/mctl-telegram/commit/844e1de874a0150140f07db1ade12a6ef10760bd))
* **server:** serve /mcp when the URL carries invisible characters ([c343fca](https://github.com/mctlhq/mctl-telegram/commit/c343fca125ae7b9fc1ef4648e3b8cc6f116a3b7a))

## [0.151.0](https://github.com/mctlhq/mctl-telegram/compare/0.150.4...0.151.0) (2026-11-27)


### Features

* **pa:** alert on listing refusals and a stuck audit queue ([fed843b](https://github.com/mctlhq/mctl-telegram/commit/fed843b52d89106f6cefdd9a416fdd47067e8657))
* **pa:** alert on listing refusals and a stuck audit queue ([c05224c](https://github.com/mctlhq/mctl-telegram/commit/c05224c22eeb6d8dc681335ba9b0f8f28ce97a8e))
* **pa:** apply the S2 owner decisions ([5e34405](https://github.com/mctlhq/mctl-telegram/commit/5e344055a96849af4e03d5cec996d88ada9f8c23))
* **pa:** apply the S2 owner decisions ([317c9b3](https://github.com/mctlhq/mctl-telegram/commit/317c9b3d26a0fce41a2f82fe558a1b9332338715))
* **pa:** close the code-closable [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322) manifest gaps (P2-S15c) ([a67c2df](https://github.com/mctlhq/mctl-telegram/commit/a67c2df463cfead56f930f26cf61ad018ff699d5))
* **pa:** record permission and approval changes in the audit chain ([5302420](https://github.com/mctlhq/mctl-telegram/commit/5302420876a32ea6fb162e0f3801247660735db1))
* **pa:** support inbound photo/vision input ([#1501](https://github.com/mctlhq/mctl-telegram/issues/1501)) ([38fe5b4](https://github.com/mctlhq/mctl-telegram/commit/38fe5b41030758b539c6fa61b2bfc8bfdf9a0632))
* **pa:** tell a never-sent write from an unknown one in the ledger ([c74249b](https://github.com/mctlhq/mctl-telegram/commit/c74249b9cbd01c88a54e7f86e1431e0f4db116f2))


### Bug Fixes

* **audit:** hash created_at at the precision Postgres keeps ([08b2938](https://github.com/mctlhq/mctl-telegram/commit/08b293841a8e317eb3ee60cff9b833c87903b197))
* **audit:** hash created_at at the precision Postgres keeps ([8f54c4d](https://github.com/mctlhq/mctl-telegram/commit/8f54c4d9778a22524ac7e5f2d09ae83d660788d6))
* **audit:** verify Postgres rows hashed below a microsecond ([f116a5d](https://github.com/mctlhq/mctl-telegram/commit/f116a5d13bcd77a5eae30dafa8c1111de6ec0577))
* **audit:** verify Postgres rows hashed below a microsecond ([d3854d6](https://github.com/mctlhq/mctl-telegram/commit/d3854d6095610f5f138c51b7fcdced840909e4d1))
* **oauth:** keep membership scopes for loopback DCR clients ([5f90add](https://github.com/mctlhq/mctl-telegram/commit/5f90add6c285722843a31a66b56dc4a33204c445))
* **oauth:** keep membership scopes for loopback DCR clients ([8c15369](https://github.com/mctlhq/mctl-telegram/commit/8c1536978f4c2bfc3d97f12cd230412e22cc5104))
* **oauth:** strip membership scopes from dynamically registered clients ([806c04f](https://github.com/mctlhq/mctl-telegram/commit/806c04faf52f1696dacd67be716c5050c81adf33))
* **oauth:** strip membership scopes from dynamically registered clients ([5bda97e](https://github.com/mctlhq/mctl-telegram/commit/5bda97ee6051335749262667fc9f061a39ef72a8))
* **pa:** order approval creation and admin disable with their cancel ([94d7a7f](https://github.com/mctlhq/mctl-telegram/commit/94d7a7f06c82002967c3d388357ddf48ac8c1279))
* **pa:** report a mark refused by an expired lease as never sent ([b289ff5](https://github.com/mctlhq/mctl-telegram/commit/b289ff5a9ebb9efe1331dfeac06ff0e31f0350e6))
* **pa:** report a mark refused by an expired lease as never sent ([dd802d1](https://github.com/mctlhq/mctl-telegram/commit/dd802d1bec8caf3b151c155f666f3ae116ae2124))

## [0.150.4](https://github.com/mctlhq/mctl-telegram/compare/0.150.3...0.150.4) (2026-11-26)


### Bug Fixes

* **pa:** address review findings on failure alerts ([c516ed2](https://github.com/mctlhq/mctl-telegram/commit/c516ed2b86a789a64ae1b566ffe11b543331a32b))
* **pa:** log failure reason and alert admins in bot ([e33bc14](https://github.com/mctlhq/mctl-telegram/commit/e33bc149e464a3076f2f6be18dc4133f0de8bf47))
* **pa:** log failure reason and send direct PA bot alerts to admins ([4ee39ce](https://github.com/mctlhq/mctl-telegram/commit/4ee39ce910e90d6a344908f44fd53d16c011b3ee))

## [0.150.3](https://github.com/mctlhq/mctl-telegram/compare/0.150.2...0.150.3) (2026-11-26)


### Bug Fixes

* accept the earlier MCP Apps handshake in Telegram Workspace ([37d4d47](https://github.com/mctlhq/mctl-telegram/commit/37d4d47e3781dac661a3b446b7e50430e05e617a))
* negotiate both supported MCP Apps versions in Telegram Workspace ([2ab43e8](https://github.com/mctlhq/mctl-telegram/commit/2ab43e8d0ce733937f60b1c3ca51b91d2736e367))

## [0.150.2](https://github.com/mctlhq/mctl-telegram/compare/0.150.1...0.150.2) (2026-11-26)


### Bug Fixes

* validate Telegram Workspace on the existing MCP canary ([3c84fb7](https://github.com/mctlhq/mctl-telegram/commit/3c84fb7fb0ab887dd94eb7c61b4fd34a5a2ae15c))

## [0.150.1](https://github.com/mctlhq/mctl-telegram/compare/0.150.0...0.150.1) (2026-11-26)


### Bug Fixes

* isolate Telegram Workspace on the existing MCP connector ([ca66755](https://github.com/mctlhq/mctl-telegram/commit/ca66755c2c9ecda07c71d62fe8f2125c0e8d9195))
* isolate Workspace app tools on the shared MCP connector ([b068830](https://github.com/mctlhq/mctl-telegram/commit/b06883097b2f12fc51cbe10a9f320ab485ed150e))

## [0.150.0](https://github.com/mctlhq/mctl-telegram/compare/0.149.0...0.150.0) (2026-11-26)


### Features

* add a template-driven Telegram dashboard to the MCP App ([25cabf5](https://github.com/mctlhq/mctl-telegram/commit/25cabf54bd3c095912208b4202f5d1c54e5e4e1d))
* add an isolated read-only Telegram Workspace ([393861d](https://github.com/mctlhq/mctl-telegram/commit/393861da9d1b39dae2471d1ecfff88bb4f7abbf5))
* add an isolated read-only Telegram Workspace ([43b98c8](https://github.com/mctlhq/mctl-telegram/commit/43b98c8d7bdf9544957ece779d925fd9b2bc4dea))
* template-driven Telegram dashboard in the MCP App ([389cb49](https://github.com/mctlhq/mctl-telegram/commit/389cb492a1e4a6e8910016c85ce03a414c1c4127))


### Bug Fixes

* send MCP Apps initialization parameters ([92027b5](https://github.com/mctlhq/mctl-telegram/commit/92027b53970c9223e0b92467902cd8b754002bf6))
* send MCP Apps initialization parameters ([6b26c09](https://github.com/mctlhq/mctl-telegram/commit/6b26c095821188da713b83cde73510f2a99ba722))

## [0.149.0](https://github.com/mctlhq/mctl-telegram/compare/0.148.0...0.149.0) (2026-11-24)


### Features

* **agents:** issue-1431-feat-pa-stream-the-answer-and-tool-statu ([94508b3](https://github.com/mctlhq/mctl-telegram/commit/94508b3fe9efd1313b43a7d43f0a1e77b07814bf))
* **oauth:** log the redirect_uri path on authorize and grant lines ([4b20a1c](https://github.com/mctlhq/mctl-telegram/commit/4b20a1c00d24c5cf67c4badeb17556f899ac6742))
* **pa:** add the durable approval and dispatch ledger ([4d40056](https://github.com/mctlhq/mctl-telegram/commit/4d40056faf3bae0dc917ec0b98bec33a42badbd9))
* **pa:** add the durable approval and dispatch ledger ([0ad5e31](https://github.com/mctlhq/mctl-telegram/commit/0ad5e3121282b1f20123defc7180f816d38d6862)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** alice account source through alice_get_my_identity ([4d0a081](https://github.com/mctlhq/mctl-telegram/commit/4d0a081b955236e8e02c633ee6528d4074c4a6b8))
* **pa:** alice account source through alice_get_my_identity ([6e66439](https://github.com/mctlhq/mctl-telegram/commit/6e66439aa4877a5663cd9cd402a999ae089a78a5)), closes [#1312](https://github.com/mctlhq/mctl-telegram/issues/1312)
* **pa:** alice play_music card, structured device reader, re-read ([555e59c](https://github.com/mctlhq/mctl-telegram/commit/555e59c9a507fe141a0b997d8195b6da0e792711))
* **pa:** alice play_music card, structured device reader, re-read ([b5ca7e8](https://github.com/mctlhq/mctl-telegram/commit/b5ca7e8914c205cdc11775ddbcd8bb96e25a3a41)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** alice_trigger_scenario card lists steps or refuses (P2-S9) ([8fbfe1e](https://github.com/mctlhq/mctl-telegram/commit/8fbfe1e7c49e47490b415d0c9fadd8136ad5a7f0))
* **pa:** alice_trigger_scenario card lists steps or refuses (P2-S9) ([0d9d7a7](https://github.com/mctlhq/mctl-telegram/commit/0d9d7a740781017c1f0ac5f52f4d0fa04df251d6)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** approval cards and approve/cancel callbacks (P2-S5) ([b55d195](https://github.com/mctlhq/mctl-telegram/commit/b55d19553b037e1111244f5cf9134b87cc2efc7b))
* **pa:** approval cards and their approve/cancel callbacks (P2-S5) ([1bb8ec8](https://github.com/mctlhq/mctl-telegram/commit/1bb8ec8999ec00feed3a8c76f2d61dd9720ea8b5)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** cancel approvals and permissions when authority ends ([d42dcc6](https://github.com/mctlhq/mctl-telegram/commit/d42dcc68d9439649e0317b2f0c85ab1c5f835594))
* **pa:** cancel approvals and permissions when authority ends ([4f3049f](https://github.com/mctlhq/mctl-telegram/commit/4f3049f659792a6e2c4b172ab966a5317a1eda30)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* package MCTL Assistant as a Cursor plugin ([fb37259](https://github.com/mctlhq/mctl-telegram/commit/fb37259133502ca11754201697b7fca0c2fafb43))
* package MCTL Assistant as a Cursor plugin ([d2b0869](https://github.com/mctlhq/mctl-telegram/commit/d2b08695c121200bdc902a69d2e867f8203bda7e))
* **pa:** consent to actions and the alice write scope ([146895d](https://github.com/mctlhq/mctl-telegram/commit/146895d16b8d08b220cb60824b34dd96d6839213)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** consent to actions and the alice write scope (P2-S14c) ([369f3ae](https://github.com/mctlhq/mctl-telegram/commit/369f3ae19f360c999c7ef71693ae730c88609760))
* **pa:** disclosure checks and card for alice speakers (P2-S6) ([fac5a5a](https://github.com/mctlhq/mctl-telegram/commit/fac5a5aa47a5d0764ebff77631f1c40952b50866))
* **pa:** disclosure checks and card for alice speakers (P2-S6) ([e75cc80](https://github.com/mctlhq/mctl-telegram/commit/e75cc80b35e3c784dfae2e67d49e5cacb7dc3609)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** end the worker's tool loop on approval_pending ([2733b87](https://github.com/mctlhq/mctl-telegram/commit/2733b87d10722df1bf9b34b8fa7ada717a632a7d)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** end the worker's tool loop on approval_pending (P2-S13) ([f66c8a7](https://github.com/mctlhq/mctl-telegram/commit/f66c8a7bbe8e06c04794381ef56b0af1b914e205))
* **pa:** gate notices at the claim, no write asks without a write path ([4593f54](https://github.com/mctlhq/mctl-telegram/commit/4593f54f4df355f46a2255fde6cc191d1e870b6e))
* **pa:** list the server fresh at write dispatch (P2-S4) ([e4c612b](https://github.com/mctlhq/mctl-telegram/commit/e4c612b8ffcfbe38e273f84053024e9577e89ebc))
* **pa:** list the server fresh at write dispatch (P2-S4) ([1f9e959](https://github.com/mctlhq/mctl-telegram/commit/1f9e959d11078abb3ff60b01164b8718b123b85a)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** lower a clean run's write under a standing permission ([cfce113](https://github.com/mctlhq/mctl-telegram/commit/cfce1134bdeb6c6004b97cc0c623efc4c0c1c98b))
* **pa:** lower a clean run's write under a standing permission ([798f587](https://github.com/mctlhq/mctl-telegram/commit/798f58701fe2e9c32bb2890e8d931f420d2fcdde)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320) [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** offer four write tools, run A1-A7 in process (P2-S14d) ([3da701c](https://github.com/mctlhq/mctl-telegram/commit/3da701cea6c9cfacdab5b45496976269b241ed4b))
* **pa:** offer only the tools a write connection can hold ([5f29be3](https://github.com/mctlhq/mctl-telegram/commit/5f29be3d6d7e05d67d119060e51cfc7061036a88)), closes [#1323](https://github.com/mctlhq/mctl-telegram/issues/1323)
* **pa:** put the action gate into the write path's seam ([48e26ec](https://github.com/mctlhq/mctl-telegram/commit/48e26ec711941809d131eb60444d0949a098d87d)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320) [#1323](https://github.com/mctlhq/mctl-telegram/issues/1323)
* **pa:** put the action gate into the write path's seam (P2-S14c) ([3a3ff18](https://github.com/mctlhq/mctl-telegram/commit/3a3ff188ffd9adb305bc514c724426f7a97222c9))
* **pa:** queue the action gate's notice at the claim (P2-S14c) ([20e0ea9](https://github.com/mctlhq/mctl-telegram/commit/20e0ea97f72cf1d9ed9a0b9ad17b06db38284329)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** refuse-not-clamp checks and card for alice device writes ([9806a89](https://github.com/mctlhq/mctl-telegram/commit/9806a89bffadb24e2b63558275ffe9725919163d)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** refuse-not-clamp checks and card for alice device writes (P2-S8) ([739004d](https://github.com/mctlhq/mctl-telegram/commit/739004db4c1db9667c882a3ba1cb5cfe9891342e))
* **pa:** standing permissions store and /permissions command ([f49ad63](https://github.com/mctlhq/mctl-telegram/commit/f49ad63c711c114d189d2aca3960781607c20a41))
* **pa:** standing permissions store and /permissions command ([e61a456](https://github.com/mctlhq/mctl-telegram/commit/e61a456fc728293ec650c22a4cd026039345365b)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** stream the answer and tool status as drafts ([5b8edb9](https://github.com/mctlhq/mctl-telegram/commit/5b8edb97b2fe6be64df0790199bb03c02d22cfee))
* **pa:** time each run's phases and show typing once a run is queued ([70df41e](https://github.com/mctlhq/mctl-telegram/commit/70df41e03e9546e4fc33552d2a45da3cee7a9a27))
* **pa:** wire the light and grant readers and the music card ([e1a18c8](https://github.com/mctlhq/mctl-telegram/commit/e1a18c8dcccac5c7055f4ae917e562f4799ebef7))
* **pa:** wire the light and grant readers and the music card ([bdf9ccd](https://github.com/mctlhq/mctl-telegram/commit/bdf9ccd7981b447c5b62f39399023d2fb0176cb7)), closes [#1323](https://github.com/mctlhq/mctl-telegram/issues/1323)
* **pa:** wire the Phase 2 write path behind PA_WRITES_ENABLED ([4a55ba3](https://github.com/mctlhq/mctl-telegram/commit/4a55ba3463c75f620b69db427173bb3b4de696ee))
* **pa:** wire the Phase 2 write path behind PA_WRITES_ENABLED ([2b7e20f](https://github.com/mctlhq/mctl-telegram/commit/2b7e20feda0284ee8e251b0e9f9d012ca52b4173)), closes [#1323](https://github.com/mctlhq/mctl-telegram/issues/1323)
* **pa:** write executor for approved calls (P2-S3) ([10bd408](https://github.com/mctlhq/mctl-telegram/commit/10bd40804fc97cd3e5ea8e45d016939d92927c3f))
* **pa:** write executor for approved calls (P2-S3) ([a5fd7d8](https://github.com/mctlhq/mctl-telegram/commit/a5fd7d8a2b7cedbe00f064712ff4dca6acc4004c)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)


### Bug Fixes

* align Cursor plugin publisher metadata ([e220a99](https://github.com/mctlhq/mctl-telegram/commit/e220a992642cea27b56e0bc56594efa8f56e5925))
* **pa:** ask for the consent to actions only with a write path ([d6b1bc1](https://github.com/mctlhq/mctl-telegram/commit/d6b1bc13f51bd18e1f8016485bfaa66794308d59)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** ask for the write scope only with a write path ([294237f](https://github.com/mctlhq/mctl-telegram/commit/294237fc328d0a7e976522e00e817bf5cf39d56f)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** card wording and log redaction from review ([028ac81](https://github.com/mctlhq/mctl-telegram/commit/028ac816fbd59d14576dd2155a66608556a0bf0f)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** do not hold the reply behind a draft send ([e167615](https://github.com/mctlhq/mctl-telegram/commit/e167615f0f6379783c76f61bb5a410ceda05a716)), closes [#1431](https://github.com/mctlhq/mctl-telegram/issues/1431)
* **pa:** do not strand an approval a failed consume moved ([f499604](https://github.com/mctlhq/mctl-telegram/commit/f499604ca2a97dc52a9ca07afcb6e10561aa5e34)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** executor asks the pin before a lowered call is sent ([4f830a9](https://github.com/mctlhq/mctl-telegram/commit/4f830a9418120bb35a60192bc7aab09a1db8eb8b)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** fail closed on unreadable streaming state ([93c48b7](https://github.com/mctlhq/mctl-telegram/commit/93c48b7153c79a97376828b8b7823fe294c66763)), closes [#1431](https://github.com/mctlhq/mctl-telegram/issues/1431)
* **pa:** lock the connection row and re-check consent on a grant ([ef24be5](https://github.com/mctlhq/mctl-telegram/commit/ef24be55c3b4d9a619347305446d9126b88eccfe)), closes [#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)
* **pa:** re-check the reserved scenario prefix when a card is rebuilt ([8c583cd](https://github.com/mctlhq/mctl-telegram/commit/8c583cd3a96829f18ff9d396a4d6ee557499d1c2)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** re-pin the alice tools to mctl-alice 2.17.1 ([cc87a4d](https://github.com/mctlhq/mctl-telegram/commit/cc87a4d36bba04f86c5a511276ebd65dd4d0b97c))
* **pa:** refuse speaker lists a name could forge; one text cap ([b31b30d](https://github.com/mctlhq/mctl-telegram/commit/b31b30d752e6b45e44283d99d7d6720015f5cbc5)), closes [#1322](https://github.com/mctlhq/mctl-telegram/issues/1322)
* **pa:** skip a draft send once the run is cancelled ([e5aba3d](https://github.com/mctlhq/mctl-telegram/commit/e5aba3d020c1e1d0a1e7461914d8524436dacf87)), closes [#1431](https://github.com/mctlhq/mctl-telegram/issues/1431)
* use the vector MCTL Assistant mark ([e776449](https://github.com/mctlhq/mctl-telegram/commit/e7764492fe90c07ac2ecc7f664b4dabee1f4cbea))

## [0.148.0](https://github.com/mctlhq/mctl-telegram/compare/0.147.0...0.148.0) (2026-11-23)


### Features

* **oauth:** scope ceiling keyed by a client_id prefix ([070c076](https://github.com/mctlhq/mctl-telegram/commit/070c0765f42b413eda945522a7d6f8fb7bc92065))
* **oauth:** scope ceiling keyed by a client_id prefix ([4be730d](https://github.com/mctlhq/mctl-telegram/commit/4be730de4317100645f244b042fa22aa8ba9362b))

## [0.147.0](https://github.com/mctlhq/mctl-telegram/compare/0.146.0...0.147.0) (2026-11-23)


### Features

* **pa:** show "typing" while an answer is being made ([97a0647](https://github.com/mctlhq/mctl-telegram/commit/97a064782ba716b8d5b15d9b6d61c856a4379271))
* **pa:** show "typing" while an answer is being made ([04c23e5](https://github.com/mctlhq/mctl-telegram/commit/04c23e5143723d7893e8b314c3d29ead1af102f0))


### Bug Fixes

* **pa:** move the S2 manifest guard lines after the typing hooks ([c9b34bb](https://github.com/mctlhq/mctl-telegram/commit/c9b34bbf93baff12c9fe49487a0811a73382ef91))

## [0.146.0](https://github.com/mctlhq/mctl-telegram/compare/0.145.0...0.146.0) (2026-11-23)


### Features

* **oauth:** allow a scope_ceiling on redirect_uri records ([255a3cb](https://github.com/mctlhq/mctl-telegram/commit/255a3cb8bf7e3e47601892764a692e39ac2a05a6))
* **oauth:** allow a scope_ceiling on redirect_uri records ([1aec225](https://github.com/mctlhq/mctl-telegram/commit/1aec2259416fe0daa05f46804889951db7906245))
* **oauth:** log every refresh grant, not only ceiling clients ([ccaa392](https://github.com/mctlhq/mctl-telegram/commit/ccaa39212261b58e1358f977d1bed7361f9f5b9d))
* **oauth:** log every refresh grant, not only ceiling clients ([18b0b1f](https://github.com/mctlhq/mctl-telegram/commit/18b0b1f0076681ba2fcb83cdf9e40cd491e297bb))
* **pa:** Russian bot texts and a command menu ([6623542](https://github.com/mctlhq/mctl-telegram/commit/6623542d974b07628cf2be85724d3cdcfe331dc3))
* **pa:** Russian bot texts and a command menu ([9e0ebc9](https://github.com/mctlhq/mctl-telegram/commit/9e0ebc95d48326922c9ac05e3eabb702b7946946)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)
* **pa:** Russian consent prompt bound to its own text ([ac27fb6](https://github.com/mctlhq/mctl-telegram/commit/ac27fb6a929f60e73eca835da6231914c567a298))
* **pa:** Russian consent prompt bound to its own text ([4b5ea88](https://github.com/mctlhq/mctl-telegram/commit/4b5ea8842f687468013310dac644f6eefc1b11b1)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)
* **pa:** smoother account linking in the PA bot ([fad19ea](https://github.com/mctlhq/mctl-telegram/commit/fad19eab6f4f4d69c1402873f260c8003edf30bd))
* **pa:** smoother account linking in the PA bot ([ad25db6](https://github.com/mctlhq/mctl-telegram/commit/ad25db6cdc656da708c2f0d9f68ac112093d1500)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)


### Bug Fixes

* **oauth:** refuse a no-redirect refresh before returning a client_id profile ([22451d2](https://github.com/mctlhq/mctl-telegram/commit/22451d283d13b662362c6c4d4577f13e46938fdb))
* **pa:** address the [#1427](https://github.com/mctlhq/mctl-telegram/issues/1427) review notes ([c82a37b](https://github.com/mctlhq/mctl-telegram/commit/c82a37bfe65b5d17b73789ddab82f8fbe51edc4e)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)
* **pa:** keep the Mini App button hidden until /begin answers ([6c1bb88](https://github.com/mctlhq/mctl-telegram/commit/6c1bb883bcfd7755caf966595aded9af973ecc37)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)
* **pa:** open the sign-in link from a tap in the Mini App ([e25bc8d](https://github.com/mctlhq/mctl-telegram/commit/e25bc8dbba0b986bed531e6fa094050046af1cbf))
* **pa:** pin the tg tools as the core-readonly profile serves them ([279ca09](https://github.com/mctlhq/mctl-telegram/commit/279ca09bab73b993ed76f2cfea382061e0a1ddf0))
* **pa:** pin the tg tools as the core-readonly profile serves them ([2802795](https://github.com/mctlhq/mctl-telegram/commit/2802795c5a22eb3a0e2bf9ece05f7e4e77d67740)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)

## [0.145.0](https://github.com/mctlhq/mctl-telegram/compare/0.144.0...0.145.0) (2026-11-23)


### Features

* **oauth:** withhold membership scopes from unmapped CIMD clients ([9435850](https://github.com/mctlhq/mctl-telegram/commit/94358502c986eb3760401ba105b06f79bf00268c))
* **oauth:** withhold membership scopes from unmapped CIMD clients ([184763c](https://github.com/mctlhq/mctl-telegram/commit/184763c21ba4c269540949b0756e8045d30a3437)), closes [#1414](https://github.com/mctlhq/mctl-telegram/issues/1414)


### Bug Fixes

* **pa:** read a self-issued tg server's metadata in process ([2090da2](https://github.com/mctlhq/mctl-telegram/commit/2090da216535fa3a769747411eca3ad31136f0d0))
* **pa:** read a self-issued tg server's metadata in process ([3c85c56](https://github.com/mctlhq/mctl-telegram/commit/3c85c5607fb37b72e513ea3289b1cc030b90b87f)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)

## [0.144.0](https://github.com/mctlhq/mctl-telegram/compare/0.143.0...0.144.0) (2026-11-23)


### Features

* **agents:** issue-1404-feat-oauth-path-scoped-entries-in-oauth ([051dbfc](https://github.com/mctlhq/mctl-telegram/commit/051dbfc4133eb4893d7324c285d566fe63caa979))
* **agents:** issue-1404-feat-oauth-path-scoped-entries-in-oauth ([ac52028](https://github.com/mctlhq/mctl-telegram/commit/ac52028b7649740abb1dc00751fc0d08fdf82e98))
* **agents:** issue-1405-feat-forks-s2-eval-runs-tasks-1-3-config ([3aab3cb](https://github.com/mctlhq/mctl-telegram/commit/3aab3cbda2cceb59fa4d1aa77c1732acde1aa70c))
* **agents:** issue-1405-feat-forks-s2-eval-runs-tasks-1-3-config ([20d801f](https://github.com/mctlhq/mctl-telegram/commit/20d801f60a54e0895a76b1afa6df2fcc09b1bf11))


### Bug Fixes

* **db:** scope FinishForkEvalTask to the account and honour the run TTL ([174d72b](https://github.com/mctlhq/mctl-telegram/commit/174d72bdcbdcce63313122055540d9f263cb04a4))

## [0.143.0](https://github.com/mctlhq/mctl-telegram/compare/0.142.0...0.143.0) (2026-11-22)


### Features

* **pa:** per-principal admin disable and preview allowlist ([3477f4b](https://github.com/mctlhq/mctl-telegram/commit/3477f4bc85c6ff089ed347a91815608da4d1bd26))
* **pa:** refresh connection tokens and expire dead grants ([1fd33d0](https://github.com/mctlhq/mctl-telegram/commit/1fd33d04a387eaa201ae639dbb8e1e20ebf5b529))
* **pa:** refresh connection tokens and expire dead grants ([297ad26](https://github.com/mctlhq/mctl-telegram/commit/297ad269f7d3b5e38af593e0dd12cd962c523df5))
* **pa:** refuse unadmitted principals in the linking flow ([e32b786](https://github.com/mctlhq/mctl-telegram/commit/e32b7862c199463080c43f7448e162e570b15a65))
* **pa:** wire linking, dispatcher and tool resolver in buildPA ([8b369cd](https://github.com/mctlhq/mctl-telegram/commit/8b369cd9fa4b9d5b1651acbfb0d31225ca17e547))
* **pa:** worker tool loop over the server-side executor ([0ef3857](https://github.com/mctlhq/mctl-telegram/commit/0ef3857a700a56450952abc808c9a1f2b6983402))
* **pa:** worker tool loop over the server-side executor ([4c14a28](https://github.com/mctlhq/mctl-telegram/commit/4c14a28d7fb056d58c847c2228e843bb779238d5))


### Bug Fixes

* **acquisition:** exclude non-user audit events from activation report ([eb1ac9c](https://github.com/mctlhq/mctl-telegram/commit/eb1ac9cdf2c6d774e73813befadc056ebe000f04))
* **pa:** escape external data whole and bound worker tool calls ([65769f3](https://github.com/mctlhq/mctl-telegram/commit/65769f32a436ce1db4a0c28b8d4a0ec1b163affc))
* **pa:** skip only the confirmation when erasure admission fails ([9cc2824](https://github.com/mctlhq/mctl-telegram/commit/9cc28248a69502845865c3790e2f12476cffefb7))
* **pa:** survive rollback, lock superseded rows, keep live tokens ([ead5950](https://github.com/mctlhq/mctl-telegram/commit/ead59502f1cf8ad2d801b4ebe3f45a8c369421cc)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)

## [0.142.0](https://github.com/mctlhq/mctl-telegram/compare/0.141.0...0.142.0) (2026-11-22)


### Features

* **pa:** revoke PA tokens before account delete eviction ([d6e3380](https://github.com/mctlhq/mctl-telegram/commit/d6e33803a436244300a59031941ae5c49f0955d2))


### Bug Fixes

* **pa:** guard lock-sweep wiring and typed-nil PA revoker ([c3de2ee](https://github.com/mctlhq/mctl-telegram/commit/c3de2ee07d3e032d567e00dc4cda207ec7f211a8))

## [0.141.0](https://github.com/mctlhq/mctl-telegram/compare/0.140.1...0.141.0) (2026-11-21)


### Features

* **metrics:** create every tool invocation series at 0 on startup ([c0a9796](https://github.com/mctlhq/mctl-telegram/commit/c0a9796663bbfe2de50f9c26e1369fde929ab9cd))
* **metrics:** create every tool invocation series at 0 on startup ([3646f73](https://github.com/mctlhq/mctl-telegram/commit/3646f73305a369823857d2eb8ae4d016b909e522))
* **pa:** add inert Phase 2 primitives for the write gate ([969cfe0](https://github.com/mctlhq/mctl-telegram/commit/969cfe025df3e3f3a33ce6e9c979c07252976611))
* **pa:** add inert Phase 2 primitives for the write gate ([#1320](https://github.com/mctlhq/mctl-telegram/issues/1320)) ([7d831fa](https://github.com/mctlhq/mctl-telegram/commit/7d831faf2301f4887b963493514820d6494d6a42))
* **pa:** add tools runtime config and production OAuth/messenger impls ([9792085](https://github.com/mctlhq/mctl-telegram/commit/97920852cf4a0a691da78c6a84a0a3878c292584))
* **pa:** add tools runtime config and production OAuth/messenger impls ([236e148](https://github.com/mctlhq/mctl-telegram/commit/236e1487fdd0bd9e7925ad6e4541bf372530ffdd)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)
* **pa:** durable per-conversation taint and tool provenance ([b3c908a](https://github.com/mctlhq/mctl-telegram/commit/b3c908a3cb60ca1379388773d25cdad7522ebbb4))
* **pa:** durable per-conversation taint and tool provenance ([981443e](https://github.com/mctlhq/mctl-telegram/commit/981443e0c71fd90ab129dc49fca5280d935b290f)), closes [#1321](https://github.com/mctlhq/mctl-telegram/issues/1321)


### Bug Fixes

* **pa:** close disclosure schema gaps and tighten inert guards ([5eea2a2](https://github.com/mctlhq/mctl-telegram/commit/5eea2a2247a6cbb79fe22cb0cc439c5c1bf7d881))
* **pa:** fence, cap and revoke-first deletion for PA linking ([906c445](https://github.com/mctlhq/mctl-telegram/commit/906c4457f6f15ae762b392f7636ac5760cd5c505))
* **pa:** fence, cap and revoke-first deletion for PA linking ([f844019](https://github.com/mctlhq/mctl-telegram/commit/f8440197494b46e7099217dcf99736084f3ec9f4))
* **pa:** keep no lock row for never-admitted deleted principals ([437c9e5](https://github.com/mctlhq/mctl-telegram/commit/437c9e552f35cb13ac81b0297d1a0888e401e5fe))
* **pa:** keep switches independent and close review gaps ([ebea984](https://github.com/mctlhq/mctl-telegram/commit/ebea9843b25cbba3a29f0d0967e1eb22c9f7c36c))
* **pa:** read schema keywords by exact name, bound integers by value ([0c5043b](https://github.com/mctlhq/mctl-telegram/commit/0c5043be508f3a0a316e67aef241b9b0b49ceb8d))
* **pa:** taint by kind, gate-tested tool records, pinned outputs ([0d02267](https://github.com/mctlhq/mctl-telegram/commit/0d0226740f6b60138745c5708cfacb8744de347c))
* **pa:** tighten tools config URLs and identity config error ([6d5ca27](https://github.com/mctlhq/mctl-telegram/commit/6d5ca27e1ed247cac9ef32ef28d154b34249b0d2)), closes [#1318](https://github.com/mctlhq/mctl-telegram/issues/1318)
* **slo:** count topic refusals as caller errors; quiet two expected WARNs ([8a3054c](https://github.com/mctlhq/mctl-telegram/commit/8a3054c8667c5f7a6014988990df25f3bb230fb2))
* **slo:** count topic refusals as caller errors; quiet two expected WARNs ([d69ee00](https://github.com/mctlhq/mctl-telegram/commit/d69ee00530478f4a255f1198895cfaeeef5650be))

## [0.140.1](https://github.com/mctlhq/mctl-telegram/compare/0.140.0...0.140.1) (2026-11-21)


### Bug Fixes

* **agentapi:** refuse agent-token autopilot resume, audit owner resume ([78f3ad9](https://github.com/mctlhq/mctl-telegram/commit/78f3ad9dd24942bc1b8337c23f65e63abe237148)), closes [#944](https://github.com/mctlhq/mctl-telegram/issues/944)
* **agentapi:** refuse agent-token autopilot resume, audit resume ([31c0aee](https://github.com/mctlhq/mctl-telegram/commit/31c0aee1786dc677d0484d3a41db811240b34f59))
* **auth:** background revocation refresh, snapshot age gauge, runbook ([7aa3f2e](https://github.com/mctlhq/mctl-telegram/commit/7aa3f2e791434f219c3d1bc80f5b3abb4e7e5d15))
* **auth:** refresh revocations in background, export snapshot age ([46de8d4](https://github.com/mctlhq/mctl-telegram/commit/46de8d4b8417571d1a5fe18107f2783754e608d1))
* **pa:** make the account-deletion token guard race-free ([bab3783](https://github.com/mctlhq/mctl-telegram/commit/bab3783c87b1519bb808a2fb91c64d7cbe89fc49)), closes [#1338](https://github.com/mctlhq/mctl-telegram/issues/1338)
* **pa:** purge linking state on retention and account deletion ([5633a93](https://github.com/mctlhq/mctl-telegram/commit/5633a935e478969777260e2c4d63162650fbba5e))

## [0.140.0](https://github.com/mctlhq/mctl-telegram/compare/0.139.5...0.140.0) (2026-11-21)


### Features

* **pa:** add T9 egress client for catalog MCP servers ([ade80a2](https://github.com/mctlhq/mctl-telegram/commit/ade80a2e39533df3d15824406145683b193dbf63))
* **pa:** add T9 egress client for catalog MCP servers ([8dad56b](https://github.com/mctlhq/mctl-telegram/commit/8dad56bb5c846068fdecf044c228cd7c5d6aba90))
* **pa:** agent worker PA mode (AGENT_WORKER_PA) ([833bce0](https://github.com/mctlhq/mctl-telegram/commit/833bce08e76672f6775ba52d5d08b25530ff72f9)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** apply owner decisions on claim stop and cost settlement ([34b8325](https://github.com/mctlhq/mctl-telegram/commit/34b8325cbf9e7cabf71e2700b294d9ddc1d62811))
* **pa:** apply owner decisions on claim stop, cost settlement and consent text ([0d7a8a4](https://github.com/mctlhq/mctl-telegram/commit/0d7a8a4f88f58c37cb02addbeaa4948c59a5ae34))
* **pa:** catalog pin and audit path ([#1315](https://github.com/mctlhq/mctl-telegram/issues/1315) slice 1) ([9bcd2ee](https://github.com/mctlhq/mctl-telegram/commit/9bcd2ee93370e32aeb80a3413373d35ff4d5b544))
* **pa:** catalog pin and audit path ([#1315](https://github.com/mctlhq/mctl-telegram/issues/1315) slice 1) ([ce8f275](https://github.com/mctlhq/mctl-telegram/commit/ce8f275a8193498fcb8ecd68cfbf800c7782b6d1))
* **pa:** connection store, state machine and scope check ([cecce0e](https://github.com/mctlhq/mctl-telegram/commit/cecce0ef2d37e6b474f18492697dfaa4bfb8db0d)), closes [#1314](https://github.com/mctlhq/mctl-telegram/issues/1314)
* **pa:** connection store, state machine and scope check ([#1314](https://github.com/mctlhq/mctl-telegram/issues/1314) slice 1) ([520086a](https://github.com/mctlhq/mctl-telegram/commit/520086a943b4ed072c36c5764c776b6bc2467249))
* **pa:** connector dispatch with pa-job tokens ([#1315](https://github.com/mctlhq/mctl-telegram/issues/1315) slice 2) ([ed730f6](https://github.com/mctlhq/mctl-telegram/commit/ed730f67300d695a2669766909fb4a81e671366b))
* **pa:** connector dispatch with pa-job tokens ([#1315](https://github.com/mctlhq/mctl-telegram/issues/1315) slice 2) ([b713f06](https://github.com/mctlhq/mctl-telegram/commit/b713f0616f5e77e0443bdd0812b8ded855eb73ca))
* **pa:** consent prompt and command answers through the outbox ([660c660](https://github.com/mctlhq/mctl-telegram/commit/660c660d5cc24e698617f40b29f1131ec9bbb24b))
* **pa:** consent, conversation state and provenance ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice b) ([1b8dfb4](https://github.com/mctlhq/mctl-telegram/commit/1b8dfb4f265a083af35ef05396f53046d54dd628))
* **pa:** consent, conversation state and provenance ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice b) ([dbf1019](https://github.com/mctlhq/mctl-telegram/commit/dbf1019a8e839e1056e0b2ef372436db375b9c84))
* **pa:** conversation-level replies through the outbox ([e6161f2](https://github.com/mctlhq/mctl-telegram/commit/e6161f256745a0f69aab45e2205a8ad9d35cffb3)), closes [#1348](https://github.com/mctlhq/mctl-telegram/issues/1348)
* **pa:** cookie-free account linking ([#1314](https://github.com/mctlhq/mctl-telegram/issues/1314) slice 2) ([6f37b19](https://github.com/mctlhq/mctl-telegram/commit/6f37b19b588ccef383c837d29ead87aee1e8094a))
* **pa:** cookie-free account linking ([#1314](https://github.com/mctlhq/mctl-telegram/issues/1314) slice 2) ([56af063](https://github.com/mctlhq/mctl-telegram/commit/56af06392dd5b6c39f137cf5722b06b253594390))
* **pa:** durable outbox for run-loop replies and notices ([6cc72cf](https://github.com/mctlhq/mctl-telegram/commit/6cc72cf47106641998aa479feacd065df45b4b6a)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** getWebhookInfo monitor, alerts and setWebhook helper ([82aa6e0](https://github.com/mctlhq/mctl-telegram/commit/82aa6e0acc64bf5594c8134e2b746a207e044c40)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** linking secrets store and PA users row ([121faef](https://github.com/mctlhq/mctl-telegram/commit/121faef4ef4bc57a467b11ee3d9a43000dc57ccb))
* **pa:** name Nebius via Cloudflare AI Gateway in the consent text ([8078068](https://github.com/mctlhq/mctl-telegram/commit/80780682bffe97adb79e474066b5b451b9936123))
* **pa:** output hardening for bot sends ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice c) ([830e500](https://github.com/mctlhq/mctl-telegram/commit/830e500e2180618bdc40103a97f45719b71b2ddb))
* **pa:** output hardening for bot sends ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice c) ([46e47cf](https://github.com/mctlhq/mctl-telegram/commit/46e47cf8231f30de2df3aef3ac17821ca45d046b))
* **pa:** PA bot webhook ingress and ExecutionContext ([725b466](https://github.com/mctlhq/mctl-telegram/commit/725b466f85d29b07c4cb8b08ab97a544c0d5c2f0)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** PA bot webhook ingress and ExecutionContext ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice a) ([0f25952](https://github.com/mctlhq/mctl-telegram/commit/0f25952185f4fd0af96f0e0e62ff07a0a614baba))
* **pa:** pa-job token, ledger and run-loop routes ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice d1) ([4d98ce7](https://github.com/mctlhq/mctl-telegram/commit/4d98ce7df90fd2e9fdad59b14cace2ae63d4003d))
* **pa:** pa-job token, ledger and run-loop routes ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice d1) ([ae5deca](https://github.com/mctlhq/mctl-telegram/commit/ae5deca95863a03826d0042231267859446edaf6))
* **pa:** pin drift gauges and alerts ([c6025bc](https://github.com/mctlhq/mctl-telegram/commit/c6025bcbb4037ee0f15ca0eba05d6d985751ecd9)), closes [#1315](https://github.com/mctlhq/mctl-telegram/issues/1315)
* **pa:** wire the run loop into the server, without tools ([451730e](https://github.com/mctlhq/mctl-telegram/commit/451730eee68b5136415d052eb833414e9d222b29))
* **pa:** wire the run loop into the server, without tools ([c3ff1a4](https://github.com/mctlhq/mctl-telegram/commit/c3ff1a40a6aa4ee4255f391f04ae4f37d24accab)), closes [#1343](https://github.com/mctlhq/mctl-telegram/issues/1343)
* **pa:** worker PA mode, webhook monitor and outbox ([#1313](https://github.com/mctlhq/mctl-telegram/issues/1313) slice d2) ([ab409e0](https://github.com/mctlhq/mctl-telegram/commit/ab409e02d3ae2b6100288c6d45a43bbd9882b855))
* **web:** same-origin chrome scripts, drop script-src unsafe-inline ([c7c3c63](https://github.com/mctlhq/mctl-telegram/commit/c7c3c63f7e27b627bbeb5a3dcb1d50933610ad2f))
* **web:** serve chrome scripts as same-origin files, drop script unsafe-inline ([c8c2cf5](https://github.com/mctlhq/mctl-telegram/commit/c8c2cf503d480fde01a5689ec428d22365bc5d9d))


### Bug Fixes

* **agentpool:** refuse a signing key equal to the shared secret ([c29d1b7](https://github.com/mctlhq/mctl-telegram/commit/c29d1b795b3129bf857b4dc37f0247300316a86f))
* **agentpool:** sign managed pool tokens with a dedicated key ([3b53dc2](https://github.com/mctlhq/mctl-telegram/commit/3b53dc2d87725be89405b77b6c165d6c472eae64))
* **agentpool:** sign managed pool tokens with a dedicated key ([dba6e15](https://github.com/mctlhq/mctl-telegram/commit/dba6e150cd3cc99f4b1b8a143286299132bfd711)), closes [#1351](https://github.com/mctlhq/mctl-telegram/issues/1351)
* **auth:** bound worker-token revocation snapshot age ([8c43d31](https://github.com/mctlhq/mctl-telegram/commit/8c43d31d1dee7bf157a81ccbdc4d88601aa3a92e))
* **auth:** bound worker-token revocation snapshot age ([da549b9](https://github.com/mctlhq/mctl-telegram/commit/da549b9787c95f79f0f72305b3765b8fbfb55f40))
* **auth:** count revocation staleness from read start ([5adf87c](https://github.com/mctlhq/mctl-telegram/commit/5adf87cf70dd225a19a1b7f4e3dc1336c912fb53))
* **auth:** refresh, not refuse, a snapshot that crosses the bound ([9012e04](https://github.com/mctlhq/mctl-telegram/commit/9012e045e6413fbcc434ecb396416083fb3675ca))
* **auth:** take the bound check's age under the lookup's own lock ([d7a897e](https://github.com/mctlhq/mctl-telegram/commit/d7a897e5ec282605d7e83aec04049a5744f5f84f))
* **db:** pick the migration dialect from the driver, not a probe ([f4bf56f](https://github.com/mctlhq/mctl-telegram/commit/f4bf56f74de731ab6351e46b81b0abfba4c14294)), closes [#1312](https://github.com/mctlhq/mctl-telegram/issues/1312)
* **db:** serialise Postgres migrations with an advisory lock ([a76deaf](https://github.com/mctlhq/mctl-telegram/commit/a76deafb9e5112027e747065d86ef4eb0d3b778e)), closes [#1312](https://github.com/mctlhq/mctl-telegram/issues/1312)
* **oauth:** add per-client scope ceiling for membership scopes ([a9fe5e5](https://github.com/mctlhq/mctl-telegram/commit/a9fe5e5ea91ec2fca362048c8fd6bf11c1cf5538)), closes [#1326](https://github.com/mctlhq/mctl-telegram/issues/1326)
* **oauth:** log a ceiling refresh grant only once a token is issued ([caa8555](https://github.com/mctlhq/mctl-telegram/commit/caa8555a5507d3eaac1315023ec4851c19d5d652))
* **oauth:** per-client scope ceiling strips membership scopes ([2b0f14d](https://github.com/mctlhq/mctl-telegram/commit/2b0f14d49d7c3ca66fb170d3f09ba3c68d8fc8d5))
* **oauth:** stop config from silently dropping a scope ceiling ([998f25a](https://github.com/mctlhq/mctl-telegram/commit/998f25a326e7b8ce0e390a3d209c097936b65454))
* **pa:** [#1343](https://github.com/mctlhq/mctl-telegram/issues/1343) P3s: misconfig alert, outbox refused, svc host, late listing ([b19ff31](https://github.com/mctlhq/mctl-telegram/commit/b19ff31f0db85175078d0d59bff33929ce79df1c))
* **pa:** [#1352](https://github.com/mctlhq/mctl-telegram/issues/1352) follow-ups: migrate lock, callback answers, dead buttons ([5df81af](https://github.com/mctlhq/mctl-telegram/commit/5df81af15927bfd2a490a1f57930180169c97077))
* **pa:** address [#1341](https://github.com/mctlhq/mctl-telegram/issues/1341) review round 2 ([cea04f9](https://github.com/mctlhq/mctl-telegram/commit/cea04f98ef333259b46d8ac0d20a731df282a74c)), closes [#1315](https://github.com/mctlhq/mctl-telegram/issues/1315)
* **pa:** age pin observations out of every server's gauges ([9021b9d](https://github.com/mctlhq/mctl-telegram/commit/9021b9d4d7242aab8eb8260315f6b2d9ac7e73a3)), closes [#1315](https://github.com/mctlhq/mctl-telegram/issues/1315)
* **pa:** answer presses, drop dead buttons, count reused update ids ([5ea1305](https://github.com/mctlhq/mctl-telegram/commit/5ea1305572ad6ed8edc656a984eb8a022536afa2)), closes [#1312](https://github.com/mctlhq/mctl-telegram/issues/1312)
* **pa:** authorize a late listing call against the newer cached listing ([d38c6b3](https://github.com/mctlhq/mctl-telegram/commit/d38c6b356fa09445709467735800be4159c54e3a))
* **pa:** back off failing PA jobs so one principal cannot block the queue ([1f0da24](https://github.com/mctlhq/mctl-telegram/commit/1f0da24bc6ad7025289254aa691f8dd035863091)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** backfill a legacy tg row in EnsurePAUser ([31dc1a8](https://github.com/mctlhq/mctl-telegram/commit/31dc1a8609b5f9b4cd7ecc02851ae18d7a7c291f))
* **pa:** bound Bot API client and enforce trigger hiding by AST ([ee440dd](https://github.com/mctlhq/mctl-telegram/commit/ee440ddd12c71f0823175420e6329a19efb19fb9)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** bound refresh by one lease clock and close [#1332](https://github.com/mctlhq/mctl-telegram/issues/1332) gaps ([07843a8](https://github.com/mctlhq/mctl-telegram/commit/07843a8ac3c57d5869d614d304faa82ce35ccaf1))
* **pa:** bound sealed fragments, consent only via button, wider purge ([ba46dcf](https://github.com/mctlhq/mctl-telegram/commit/ba46dcf752ab3b0e0f459e82442e252a10e3c1f8))
* **pa:** bound security refusals and order the listing cache by start ([5f41111](https://github.com/mctlhq/mctl-telegram/commit/5f411117c8f858e5c990dfa378f234f169332f63))
* **pa:** check a prompt's button only when parts remain to send ([f0c6fb8](https://github.com/mctlhq/mctl-telegram/commit/f0c6fb8db1dce85c94515d3751647a628e754d35)), closes [#1312](https://github.com/mctlhq/mctl-telegram/issues/1312)
* **pa:** close [#1331](https://github.com/mctlhq/mctl-telegram/issues/1331) review follow-ups ([9d91e0b](https://github.com/mctlhq/mctl-telegram/commit/9d91e0bba9c445dcb8147eae9d3ac95d1753bf14)), closes [#1315](https://github.com/mctlhq/mctl-telegram/issues/1315)
* **pa:** close egress guard gaps and tighten config edges ([0bef97e](https://github.com/mctlhq/mctl-telegram/commit/0bef97edc12c254c10c1a2886ab3a3a1583c0657))
* **pa:** close independent-review P3s on the ingress slice ([a07e1fc](https://github.com/mctlhq/mctl-telegram/commit/a07e1fc7294edeef01a14854e45c064a89361c1d)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** count only principal refusals as outbox refused ([953b7a9](https://github.com/mctlhq/mctl-telegram/commit/953b7a934db134ce9f8df810d992504a37ab177e))
* **pa:** detach refresh from callers and bound it by the lease ([1d878bc](https://github.com/mctlhq/mctl-telegram/commit/1d878bc60de506613715da2cebb57bf6c39d222b))
* **pa:** detect links by Telegram's own boundaries, not by label shape ([222fb00](https://github.com/mctlhq/mctl-telegram/commit/222fb0041d9207f9bf0d71694a7a9b526e5b389e)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** gate the listing-unknown alert on failed listing attempts ([691de1f](https://github.com/mctlhq/mctl-telegram/commit/691de1f279822e45b8b53d37f42bebbfe4cf4916)), closes [#1315](https://github.com/mctlhq/mctl-telegram/issues/1315)
* **pa:** guard the misconfig alert and narrow refused 403s ([79933c6](https://github.com/mctlhq/mctl-telegram/commit/79933c616bfef08fe7c30e144360745f094d2bc5))
* **pa:** keep fresh drift through failures, bound audit by reason ([97fd6b8](https://github.com/mctlhq/mctl-telegram/commit/97fd6b85885dfbbcbd7ac33bf33fe079b7afb25f)), closes [#1315](https://github.com/mctlhq/mctl-telegram/issues/1315)
* **pa:** keep result and refusal audit rows on a cancelled run ([e174f92](https://github.com/mctlhq/mctl-telegram/commit/e174f92c65a651a4dc05deb4d300b07a992c62a1))
* **pa:** keep store faults from counting against a PA job ([b15f59f](https://github.com/mctlhq/mctl-telegram/commit/b15f59fd9a468ecc608e617223744e18440ac7ea)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** make defang idempotent and cap a reply at eight messages ([45418bc](https://github.com/mctlhq/mctl-telegram/commit/45418bce2883ca41495daf6dfbceac63a9bd249a)), closes [#1313](https://github.com/mctlhq/mctl-telegram/issues/1313)
* **pa:** match commands case-insensitively ([d83b751](https://github.com/mctlhq/mctl-telegram/commit/d83b751635282cfe0e7774fa168d1c91b6196e5e))
* **pa:** normalise taint before the connection refusal ([75ac0c0](https://github.com/mctlhq/mctl-telegram/commit/75ac0c027c7686dc7d391a9a916947e22dc2cd18))
* **pa:** one clock for pending stamps and the stale sweep ([b229afd](https://github.com/mctlhq/mctl-telegram/commit/b229afd1e8e9456d3e328b35386af706dc6916f4))
* **pa:** output follow-ups: safetext leaf package, idempotent Render ([7c5a21d](https://github.com/mctlhq/mctl-telegram/commit/7c5a21dc91f38cd8b6db1c274e222d13ac4f93d7))
* **pa:** page webhook misconfiguration only after two bad checks ([07493a2](https://github.com/mctlhq/mctl-telegram/commit/07493a2ad2279422f0a4335f64d71edfae4eaa9f))
* **pa:** rebuild an SQLite outbox from any earlier shape; runbook ([ed6f535](https://github.com/mctlhq/mctl-telegram/commit/ed6f53517e06d8dec90e2cadc7dd036164cf8514)), closes [#1348](https://github.com/mctlhq/mctl-telegram/issues/1348)
* **pa:** reply body cap, cost cap, eager /new cancel, budget checks ([a05026d](https://github.com/mctlhq/mctl-telegram/commit/a05026df2523acc01753a9edf846179a2a00f714))
* **pa:** require a dedicated signing key and test the job-token path ([8d75933](https://github.com/mctlhq/mctl-telegram/commit/8d75933aa2820d3781fa36d2725b5a26fc55526d))
* **pa:** resolve PA users first and sweep stranded pending rows ([c7a8da5](https://github.com/mctlhq/mctl-telegram/commit/c7a8da57f9b36de46979a4339f9a9da0275fb9ea))
* **pa:** send-once outbox, after-response delivery, review round 2 ([bb92823](https://github.com/mctlhq/mctl-telegram/commit/bb92823f77c93b55fc38ffc1ec5c65868ca0b76d))
* **pa:** serialise a principal's updates; complete /new; unknown buttons ([45b105a](https://github.com/mctlhq/mctl-telegram/commit/45b105ad5ca40f2339f8a17175f49443f28113ee))
* **pa:** sweep egress guard over every client-building package ([7a47a37](https://github.com/mctlhq/mctl-telegram/commit/7a47a37b8c6562f6444832c76f558beed3c6e534))
* **pa:** sweep stale lock rows outside the sweep transaction ([75bdb0b](https://github.com/mctlhq/mctl-telegram/commit/75bdb0b95b2c5cee8eda0e60a4b7eec0b48aa54e))
* **seo:** optimize landing page title and meta description ([e45f07c](https://github.com/mctlhq/mctl-telegram/commit/e45f07c78af63d146b581ec73eba5ab023b2f485))
* **seo:** optimize landing page title and meta description ([f45fc21](https://github.com/mctlhq/mctl-telegram/commit/f45fc21970a8b4d652aa80026ba8263fd884c041))

## [0.139.5](https://github.com/mctlhq/mctl-telegram/compare/0.139.4...0.139.5) (2026-11-18)


### Bug Fixes

* **seo:** no home JSON-LD on pages without a canonical path ([84c3810](https://github.com/mctlhq/mctl-telegram/commit/84c38104753d6fb347d6ce711e52fe1ab25c5a7b))
* **seo:** no home JSON-LD on pages without a canonical path ([33bb986](https://github.com/mctlhq/mctl-telegram/commit/33bb986d50dab5826540623ad67eebc24a34b4b8))

## [0.139.4](https://github.com/mctlhq/mctl-telegram/compare/0.139.3...0.139.4) (2026-11-18)


### Bug Fixes

* **seo:** descriptive page titles and page-specific JSON-LD ([9c4ff7c](https://github.com/mctlhq/mctl-telegram/commit/9c4ff7c2cc1607837d8cd7c6cb72d733eeb205dd))
* **seo:** descriptive page titles and page-specific JSON-LD ([1a258f1](https://github.com/mctlhq/mctl-telegram/commit/1a258f152421efd5f7125603c9d8a6bbb9d00223))

## [0.139.3](https://github.com/mctlhq/mctl-telegram/compare/0.139.2...0.139.3) (2026-11-18)


### Bug Fixes

* **web:** match font fallback metrics to stop mobile CLS on home ([2437e37](https://github.com/mctlhq/mctl-telegram/commit/2437e37a7186ef338bfd0ff03d100fa07f45130b))
* **web:** match font fallback metrics to stop mobile CLS on home ([bcd70d8](https://github.com/mctlhq/mctl-telegram/commit/bcd70d8e26f776c6b1e4606ee61f7328d713aa82))

## [0.139.2](https://github.com/mctlhq/mctl-telegram/compare/0.139.1...0.139.2) (2026-11-18)


### Bug Fixes

* **web:** noindex header on auth/API routes, shorten home description ([ba1f89b](https://github.com/mctlhq/mctl-telegram/commit/ba1f89bb25021508c7872a9af71a939a63814f35))
* **web:** noindex header on auth/API routes, shorten home description ([186e82c](https://github.com/mctlhq/mctl-telegram/commit/186e82c8f5399bb2018cd313749cb9afd8c516fb))

## [0.139.1](https://github.com/mctlhq/mctl-telegram/compare/0.139.0...0.139.1) (2026-11-17)


### Bug Fixes

* **seo:** derive sitemap, canonical and og:url from one route table ([39e0b70](https://github.com/mctlhq/mctl-telegram/commit/39e0b70216fd81a00c05d29d37d2e3aab1bf6e7a))
* **seo:** derive sitemap, canonical and og:url from one route table ([4c8b9ca](https://github.com/mctlhq/mctl-telegram/commit/4c8b9ca6031421631e4dd6891692d67f845c7dd2))

## [0.139.0](https://github.com/mctlhq/mctl-telegram/compare/0.138.1...0.139.0) (2026-11-15)


### Features

* **oauth:** support path-prefix allowlisting in AllowedImplicitHosts ([292c0a9](https://github.com/mctlhq/mctl-telegram/commit/292c0a99967ce20337d13d599cd85ce5a7213c30))
* **oauth:** support path-prefix allowlisting in AllowedImplicitHosts ([33e25f5](https://github.com/mctlhq/mctl-telegram/commit/33e25f545a43197ec1de67f571fd01da694f473c))


### Bug Fixes

* **oauth:** address review findings on path-prefix redirect validation ([1231059](https://github.com/mctlhq/mctl-telegram/commit/1231059c60aaac3e0b3f12ec2af7cad7aa08f047))

## [0.138.1](https://github.com/mctlhq/mctl-telegram/compare/0.138.0...0.138.1) (2026-11-13)


### Bug Fixes

* **auth:** accept application/jwk-set+json from the cluster JWKS ([73fb04e](https://github.com/mctlhq/mctl-telegram/commit/73fb04eaa3caffd88e609a8e10092b303012faff))
* **auth:** accept application/jwk-set+json from the cluster JWKS ([7ea50bb](https://github.com/mctlhq/mctl-telegram/commit/7ea50bba23af0c083e93d4ffcc9e93ae716a5bdd))

## [0.138.0](https://github.com/mctlhq/mctl-telegram/compare/0.137.1...0.138.0) (2026-11-13)


### Features

* **agent:** requeue a failed managed invocation at once ([5fb1de8](https://github.com/mctlhq/mctl-telegram/commit/5fb1de8952e12e975df5366ade45f8aa95aa0220))
* **agent:** requeue a failed managed invocation at once ([f523f01](https://github.com/mctlhq/mctl-telegram/commit/f523f017f1bcb516103440559e42fd3d91acfa99))
* **agents:** issue-1235-feat-glovo-m1c-deployable-oauth-mcp-faca ([27c671d](https://github.com/mctlhq/mctl-telegram/commit/27c671d20092c543721fa8de939b3abe21acbd5a))
* **agents:** issue-1235-feat-glovo-m1c-deployable-oauth-mcp-faca ([d414348](https://github.com/mctlhq/mctl-telegram/commit/d4143485a923b75c090d98e2e8c39036882bb4c4))
* **agents:** issue-1249-test-finance-l2-b-saved-messages-notifie ([c4b2927](https://github.com/mctlhq/mctl-telegram/commit/c4b2927a51197e2e887900272f3056122710c071))
* **agents:** issue-1251-test-finance-l2-d-hermetic-full-suite-ev ([69db4fb](https://github.com/mctlhq/mctl-telegram/commit/69db4fb1555264671a076d3622a1f3b8fb951ae8))
* **agents:** issue-1255-test-finance-l2-c-recovery-canonical-dev ([d5b3a7d](https://github.com/mctlhq/mctl-telegram/commit/d5b3a7d16e19d275ad994bf6df189402ab987f9c))
* **agents:** issue-1262-feat-glovo-re-platform-fake-provider-wor ([976afa3](https://github.com/mctlhq/mctl-telegram/commit/976afa32ff2fb1e8a3fed196ba288a16b2e4dbd2))
* **agents:** issue-1262-feat-glovo-re-platform-fake-provider-wor ([2d55fca](https://github.com/mctlhq/mctl-telegram/commit/2d55fca64ea33ef1993875214fbc870f8bccdc64))
* **auth:** admit the canary with its projected ServiceAccount token ([d827438](https://github.com/mctlhq/mctl-telegram/commit/d82743846232fd6aa5bcafbbe2a4c705eed72d7c))
* **auth:** admit the canary with its projected ServiceAccount token ([f3d64d5](https://github.com/mctlhq/mctl-telegram/commit/f3d64d5fd985f0b2ab9099b4c2ba5414db7881be))


### Bug Fixes

* **agent:** defer fence-blocked owner notifications by lease so they cannot starve other users ([9453263](https://github.com/mctlhq/mctl-telegram/commit/9453263d68fed6d41462a6f79e7a3de65f39cdee))
* **agent:** deny zero install revision and omitted job binding ([63e9a43](https://github.com/mctlhq/mctl-telegram/commit/63e9a4346c08693a0d5666226afb5f7bb8186cd5))
* **agent:** fence owner notifier sends on kill, mode and session at send time ([f145fa6](https://github.com/mctlhq/mctl-telegram/commit/f145fa68d4e0445ac6e4cc85c2717675dbb7b29d)), closes [#1268](https://github.com/mctlhq/mctl-telegram/issues/1268) [#1269](https://github.com/mctlhq/mctl-telegram/issues/1269) [#1270](https://github.com/mctlhq/mctl-telegram/issues/1270)
* **agent:** keep the failed-invocation requeue inside the retry budget ([610452d](https://github.com/mctlhq/mctl-telegram/commit/610452ded77b78a3ee281c8958ec945ff4ef7296))
* **agent:** persist legacy revision reason and checked binding-denial audit ([5750578](https://github.com/mctlhq/mctl-telegram/commit/5750578349a66f8e6f480655c1c2210014dd6fab))
* **agent:** reject zero revisions and missing job binding before effects ([641ce02](https://github.com/mctlhq/mctl-telegram/commit/641ce029609e07cc7084f06ddafa855d5bc9f15a))
* **agents:** address P1/P2 codex findings on issue-1235-feat-glovo-m1c-deployable-oauth-mcp-faca ([28ba3ae](https://github.com/mctlhq/mctl-telegram/commit/28ba3ae2eecac026543cd75583b2b7c4f05e8c6d))
* **agents:** address P1/P2 codex findings on issue-1255-test-finance-l2-c-recovery-canonical-dev ([2306479](https://github.com/mctlhq/mctl-telegram/commit/23064798103ddbf35c9e4b068f0d23d22d761a9e))
* **agent:** tighten the failed-invocation requeue after review ([9a8e2d4](https://github.com/mctlhq/mctl-telegram/commit/9a8e2d4fcc0bb6556caaafcc26361c26fe02cd8c))
* **agentworker:** close a turn as completed when it already saved a result ([d0f0b5d](https://github.com/mctlhq/mctl-telegram/commit/d0f0b5d2407caa06ac1e811c244ba2e02b25d5c0))
* **agentworker:** close a turn as completed when it already saved a result ([5e9185d](https://github.com/mctlhq/mctl-telegram/commit/5e9185d901872c70cc8bed629d68a5a38368b619))
* **auth:** a cancelled caller does not start the JWKS backoff ([2510df7](https://github.com/mctlhq/mctl-telegram/commit/2510df7d66260206169fab36e1f28162c9ee3f72))
* **auth:** back off after a failed cluster JWKS fetch ([7a3ee62](https://github.com/mctlhq/mctl-telegram/commit/7a3ee62bf03038b52389e055f53ee3d3575d54f0))
* **auth:** keep the wrapped provider's label on auth failure metrics ([dead263](https://github.com/mctlhq/mctl-telegram/commit/dead26319be81c22a8fb26a590852cf3072ac846))
* **control:** fence queued sends and defer blocked rows by lease ([0a8d29f](https://github.com/mctlhq/mctl-telegram/commit/0a8d29fc572ad945d38245af2bc49344dd9704fc))
* **finance-l2:** normalize artifact paths and preserve clean-tree preflight ([6494783](https://github.com/mctlhq/mctl-telegram/commit/64947835a67d47d11f85bef7e028ae593aa31e5e))
* **finance-l2:** persist fail-closed sentinel on abnormal runner exits ([1e632b8](https://github.com/mctlhq/mctl-telegram/commit/1e632b82f960d1a99a5b9d0d3801c35aeb900a79))
* **glovo-provider:** basket rules, read_status, path escaping, poller exit ([a3ca50f](https://github.com/mctlhq/mctl-telegram/commit/a3ca50fcf19aad9090baf09e81b4e961d36fcacd))
* **glovo:** normalize and validate MCP Host authority including HTTPS default port ([90d1bd0](https://github.com/mctlhq/mctl-telegram/commit/90d1bd01e6e736c0ff261f43406292611fc84c43))
* **server:** shorten dbConnectRetryInterval from 2s to 250ms ([ebfdd43](https://github.com/mctlhq/mctl-telegram/commit/ebfdd4309af09b948f305c1eab4c2a64fb924f07))
* **server:** shorten dbConnectRetryInterval from 2s to 250ms ([#1108](https://github.com/mctlhq/mctl-telegram/issues/1108)) ([646e6a1](https://github.com/mctlhq/mctl-telegram/commit/646e6a175b3296fb5be47ac027ba5e4f5c7c88a2))

## [0.137.1](https://github.com/mctlhq/mctl-telegram/compare/0.137.0...0.137.1) (2026-11-08)


### Bug Fixes

* ship mctl-design 0.20.2 header spacing ([193dd9c](https://github.com/mctlhq/mctl-telegram/commit/193dd9c830e233d55c0b813bf41e9e291d00833e))
* ship mctl-design 0.20.2 header spacing ([65e027c](https://github.com/mctlhq/mctl-telegram/commit/65e027c71a13ae3485715c11619e427f0571b197))

## [0.137.0](https://github.com/mctlhq/mctl-telegram/compare/0.136.0...0.137.0) (2026-11-08)


### Features

* **agents:** issue-1240-spike-finance-assistant-owner-private-de ([8609cea](https://github.com/mctlhq/mctl-telegram/commit/8609cea364a97ee480e0ec6c8834a4d9b710ad6d))
* **ui:** mirror site.css 0.20.1 and show the active nav item as shared ([2af13c2](https://github.com/mctlhq/mctl-telegram/commit/2af13c24902fd35efdf7d85516febf1c694f237a))
* **ui:** mirror site.css 0.20.1 and show the active nav item as shared ([5a9b45a](https://github.com/mctlhq/mctl-telegram/commit/5a9b45aad02e683cf6c40dc7b41b9bdf03945531))


### Bug Fixes

* **agentworker:** nudge a reply without completion and log finish_reason ([a36c8c1](https://github.com/mctlhq/mctl-telegram/commit/a36c8c116d9789051c2f2805e6f72433759f9a20))

## [0.136.0](https://github.com/mctlhq/mctl-telegram/compare/0.135.0...0.136.0) (2026-11-08)


### Features

* **agents:** issue-1184-spike-poc-glovo-assistant-basket-handoff ([e0e2017](https://github.com/mctlhq/mctl-telegram/commit/e0e2017fcc9cce208a0daf0115f3240bacbb3981))
* **agents:** issue-1225-spike-runtime-choose-shared-assistant-pr ([36a3129](https://github.com/mctlhq/mctl-telegram/commit/36a31292a625d08d69fe66856af3aee1974ec1b1))
* **agents:** issue-1227-feat-glovo-multi-tenant-mcp-account-conn ([7a372c0](https://github.com/mctlhq/mctl-telegram/commit/7a372c0527d723ec9edf02817db980f2c8913bdc))
* **agents:** issue-1227-feat-glovo-multi-tenant-mcp-account-conn ([13179f2](https://github.com/mctlhq/mctl-telegram/commit/13179f2b02af3ae65690f53703c50dff106d87a5))
* **digest:** weekly schedule and separate recipients ([772aca0](https://github.com/mctlhq/mctl-telegram/commit/772aca0450455852e1b2a22b96ff8cda13f7f8c0))
* **digest:** weekly schedule and separate recipients ([d44f5cd](https://github.com/mctlhq/mctl-telegram/commit/d44f5cd8f8eb65e8f82c01e9a59de731c1fa9f08))
* **glovo:** merge reviewed mock Temporal basket-handoff PoC [#1187](https://github.com/mctlhq/mctl-telegram/issues/1187) ([e0e2017](https://github.com/mctlhq/mctl-telegram/commit/e0e2017fcc9cce208a0daf0115f3240bacbb3981))


### Bug Fixes

* **digest:** reject an empty DIGEST_RECIPIENTS list; reflow package doc ([0ce9509](https://github.com/mctlhq/mctl-telegram/commit/0ce95091ba553347f4310405e4db3a35c8cd0686))

## [0.135.0](https://github.com/mctlhq/mctl-telegram/compare/0.134.1...0.135.0) (2026-11-08)


### Features

* **digest:** send the daily digest as validated HTML ([d1ee54c](https://github.com/mctlhq/mctl-telegram/commit/d1ee54cab6aefb28c8f4f14cfebaad93fa9151ec))
* **digest:** send the daily digest as validated HTML ([723013d](https://github.com/mctlhq/mctl-telegram/commit/723013df60442c61af48674bc4e9dcac8cefc660)), closes [#1223](https://github.com/mctlhq/mctl-telegram/issues/1223)

## [0.134.1](https://github.com/mctlhq/mctl-telegram/compare/0.134.0...0.134.1) (2026-11-07)


### Bug Fixes

* **botapi:** send HTML broadcasts without a link preview card ([e3ff43c](https://github.com/mctlhq/mctl-telegram/commit/e3ff43c4afb53e002d4754d8dd207ef39a8a61da))
* **botapi:** send HTML broadcasts without a link preview card ([b2e7218](https://github.com/mctlhq/mctl-telegram/commit/b2e721885dc1b6a8bb0144933dc519d29328cee1))
* **drafts:** leave a topic draft in the topic's own slot ([7d7fd85](https://github.com/mctlhq/mctl-telegram/commit/7d7fd85937bef44bf04a5ae9f03a6fcf263b3273))
* **drafts:** leave a topic draft in the topic's own slot ([8e9a971](https://github.com/mctlhq/mctl-telegram/commit/8e9a9710f5f8c0a252b85cb0a8f098fb524faf43)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)

## [0.134.0](https://github.com/mctlhq/mctl-telegram/compare/0.133.0...0.134.0) (2026-11-07)


### Features

* **broadcast:** formatted HTML messages with validated approval preview ([7b3745a](https://github.com/mctlhq/mctl-telegram/commit/7b3745a5ecf7d079d6a05eb216980814bcebfe3d))
* **broadcast:** html message format bound into the approval ([e3b0504](https://github.com/mctlhq/mctl-telegram/commit/e3b05046efca3e8f6f7328d2696332ee0a2190fd)), closes [#1209](https://github.com/mctlhq/mctl-telegram/issues/1209)
* **mcp,web:** format arg for prepare_broadcast and rendered approval preview ([63dff96](https://github.com/mctlhq/mctl-telegram/commit/63dff9672c697f7b55d38c0ad15d6473cfb3d0aa)), closes [#1209](https://github.com/mctlhq/mctl-telegram/issues/1209)


### Bug Fixes

* **broadcast:** decode href like body text, refuse space after tag bracket ([fdf8530](https://github.com/mctlhq/mctl-telegram/commit/fdf85307ead24baa4f98810ad210b01081d63acf))

## [0.133.0](https://github.com/mctlhq/mctl-telegram/compare/0.132.0...0.133.0) (2026-11-07)


### Features

* **web:** plain-language broadcast approval page ([0ae9c09](https://github.com/mctlhq/mctl-telegram/commit/0ae9c0921e284b263862bcacafe34fe6448bd028))
* **web:** plain-language broadcast approval page ([5415392](https://github.com/mctlhq/mctl-telegram/commit/5415392da85302a4ae1089a33be8503a0be216ae))


### Bug Fixes

* **drafts:** read a forum topic's draft from getAllDrafts ([a7b7266](https://github.com/mctlhq/mctl-telegram/commit/a7b7266ae058fe2c725a8184af199e7e41e1d127))
* **drafts:** read a forum topic's draft from getAllDrafts ([10d7d6e](https://github.com/mctlhq/mctl-telegram/commit/10d7d6eb685df6417fcd06611840052e87bdff8e)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)
* **web:** use defined CSS tokens on the broadcast form ([fb3b6f4](https://github.com/mctlhq/mctl-telegram/commit/fb3b6f4f9484b6781e0669dae7a5dc3e7f48d775))

## [0.132.0](https://github.com/mctlhq/mctl-telegram/compare/0.131.0...0.132.0) (2026-11-07)


### Features

* **oauth:** name the stage a send-code timeout was stuck in ([963e3fb](https://github.com/mctlhq/mctl-telegram/commit/963e3fb231da049c0e87d333e16e18cc266eda67))

## [0.131.0](https://github.com/mctlhq/mctl-telegram/compare/0.130.0...0.131.0) (2026-11-07)


### Features

* **broadcast:** only_telegram_ids narrows a campaign to test accounts ([73de67c](https://github.com/mctlhq/mctl-telegram/commit/73de67c30a08f7e8e218ba115f52fd6b9b2370fc))
* **broadcast:** only_telegram_ids narrows a campaign to test accounts ([66656b4](https://github.com/mctlhq/mctl-telegram/commit/66656b4f0279002af017564c7e22539d66fb6a00))
* **mcp:** get_unread_messages takes a chat folder ([3c23f37](https://github.com/mctlhq/mctl-telegram/commit/3c23f379d0dd729bbac31c0555705fce53526f31))
* **mcp:** get_unread_messages takes a chat folder ([93386a9](https://github.com/mctlhq/mctl-telegram/commit/93386a9b6cc71936d932040b09adfaab43d8bf1b)), closes [#1155](https://github.com/mctlhq/mctl-telegram/issues/1155)
* **mcp:** mark_read and save_draft take a forum topic ([517115d](https://github.com/mctlhq/mctl-telegram/commit/517115dd2a5594298c01a0d95cdbc73a31f8ef2b))
* **mcp:** mark_read and save_draft take a forum topic ([6984e49](https://github.com/mctlhq/mctl-telegram/commit/6984e493013e700bfc42f347fe746dee6afeac7c)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)


### Bug Fixes

* **profiles:** keep folder off get_unread_messages under core profiles ([6d505b5](https://github.com/mctlhq/mctl-telegram/commit/6d505b55a8b8e899a7b5e003b53957c920eb7b57))
* **telegram:** a topic draft's own reply header is not an attachment ([f93ee37](https://github.com/mctlhq/mctl-telegram/commit/f93ee377336b91c0ebf63e6c9f00e96423e04dff)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)

## [0.130.0](https://github.com/mctlhq/mctl-telegram/compare/0.129.0...0.130.0) (2026-11-07)


### Features

* **mcp:** draft_reply binds a forum topic into the confirmation ([ca5e16e](https://github.com/mctlhq/mctl-telegram/commit/ca5e16eb230a9bc0e6c710b8ae410cd8ae4b9361))
* **mcp:** draft_reply binds a forum topic into the confirmation ([e1b0a49](https://github.com/mctlhq/mctl-telegram/commit/e1b0a49b63457c72e06823ea57f675c5d06fa736)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)
* **mcp:** mark_read marks a chat read up to an explicit message id ([b266a99](https://github.com/mctlhq/mctl-telegram/commit/b266a994ef28eaa80745549f3079fff9abd26611))
* **mcp:** mark_read marks a chat read up to an explicit message id ([c6eace1](https://github.com/mctlhq/mctl-telegram/commit/c6eace1c88f05a15158ec20ee36b8fa5668bbe75))
* **mcp:** save_draft leaves an unsent draft for the user to send ([ddecee4](https://github.com/mctlhq/mctl-telegram/commit/ddecee4332522532f74aa21401859b6fa0cc3d53))
* **mcp:** save_draft leaves an unsent draft for the user to send ([e7346f0](https://github.com/mctlhq/mctl-telegram/commit/e7346f00ebb035daa85bc0ddc8e0521f482faedc))


### Bug Fixes

* **mcp:** keep media-only drafts and find the dialog in folders ([4648649](https://github.com/mctlhq/mctl-telegram/commit/4648649d87f28b1ff82e77ed382ce36ae2cf8a5e)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)
* **mcp:** refuse a fractional topic_id and name the topic in send_reply ([de00515](https://github.com/mctlhq/mctl-telegram/commit/de00515740cf60dd74a823a68f194a9a74ae689e)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)
* **mcp:** refuse a mark_read max_id that does not fit int32 ([dde57ae](https://github.com/mctlhq/mctl-telegram/commit/dde57ae6a4afb1235c4807fae3c829884f638455)), closes [#1175](https://github.com/mctlhq/mctl-telegram/issues/1175)

## [0.129.0](https://github.com/mctlhq/mctl-telegram/compare/0.128.0...0.129.0) (2026-11-07)


### Features

* hide chats from connected clients ([#1152](https://github.com/mctlhq/mctl-telegram/issues/1152)) ([8ce404a](https://github.com/mctlhq/mctl-telegram/commit/8ce404a2b6ad6bebcc452f332aafbf54433b2838))
* hide chats from connected clients ([#1152](https://github.com/mctlhq/mctl-telegram/issues/1152)) ([6818f96](https://github.com/mctlhq/mctl-telegram/commit/6818f96e93c9b0a49f014e7af7a787a9ec539352))


### Bug Fixes

* close review gaps in hidden-chat scope ([#1152](https://github.com/mctlhq/mctl-telegram/issues/1152)) ([390d436](https://github.com/mctlhq/mctl-telegram/commit/390d4363c207e0081f7fca7ac2bbb75bb7a158b0))

## [0.128.0](https://github.com/mctlhq/mctl-telegram/compare/0.127.0...0.128.0) (2026-11-07)


### Features

* **mcp:** classify every tool once and mark reads idempotent ([9c66096](https://github.com/mctlhq/mctl-telegram/commit/9c66096dab0b3a08cdbd9837fa38d7b566cbb71e))
* **mcp:** classify every tool once and mark reads idempotent ([22b23e3](https://github.com/mctlhq/mctl-telegram/commit/22b23e3d2b5612c75ddfc3705f5d06b3f329f3b6))
* **mcp:** get_my_identity reports the connected account ([c3c2934](https://github.com/mctlhq/mctl-telegram/commit/c3c2934ed4dbcb004b411856d1fdca32fb762caf))
* **mcp:** get_my_identity reports the connected account ([253e9e4](https://github.com/mctlhq/mctl-telegram/commit/253e9e4b4d023de108ff27c7d7b2da2c86bc682d))
* **mcp:** list chat folders and filter list_dialogs by folder ([a7d6ab4](https://github.com/mctlhq/mctl-telegram/commit/a7d6ab4642c4a9f7eb48ca53ee1dc111d94ac715))
* **mcp:** list chat folders and filter list_dialogs by folder ([52274ac](https://github.com/mctlhq/mctl-telegram/commit/52274ac562e59e46abf3c3f5e47537be9f0a33ea))
* **mcp:** read and search forum topics ([fa6eb70](https://github.com/mctlhq/mctl-telegram/commit/fa6eb70688e00a716e1d57e99efaf8764c308694))
* **mcp:** read and search forum topics ([c2f3edb](https://github.com/mctlhq/mctl-telegram/commit/c2f3edbb6881e6ebf2a10c6cb83090ece17036bf)), closes [#1155](https://github.com/mctlhq/mctl-telegram/issues/1155)
* **web:** manage page names the sign-in and the AI clients ([2ab5079](https://github.com/mctlhq/mctl-telegram/commit/2ab5079fa4701b81fb975b92a56c3e09d4943b24))
* **web:** manage page names the sign-in and the AI clients ([c22a35b](https://github.com/mctlhq/mctl-telegram/commit/c22a35b54c50e14349263a38c3b531917ce7b72a))
* **web:** revoke one AI client from the manage page ([18034ed](https://github.com/mctlhq/mctl-telegram/commit/18034ed492fcb6a6589faac2e3b24238d3be03ce))
* **web:** revoke one AI client's sign-ins from the manage page ([6a01f7b](https://github.com/mctlhq/mctl-telegram/commit/6a01f7bb55f5ddb710de2e16d555f7b151d0f3fd))


### Bug Fixes

* **oauth:** log a failed code exchange before the grant line ([96c477e](https://github.com/mctlhq/mctl-telegram/commit/96c477e11b548c2eafa147e52a4d3e48a943699d))
* **telegram:** page folder scans and follow the apps' mute rules ([7e614d3](https://github.com/mctlhq/mctl-telegram/commit/7e614d3e20896c210453086b8e6ed0c07c1d75cb))
* **telegram:** refuse topic reads on supergroups without topics ([46c9868](https://github.com/mctlhq/mctl-telegram/commit/46c9868f5699b14325597e8a9cf112039e1c91eb)), closes [#1155](https://github.com/mctlhq/mctl-telegram/issues/1155)
* **telegram:** strict folder scan completeness, list_folders in profiles ([67743fe](https://github.com/mctlhq/mctl-telegram/commit/67743fe2db27831a63a908c50713cc4f336fbeed))
* **web:** do not show a display name as a [@handle](https://github.com/handle) ([27531a2](https://github.com/mctlhq/mctl-telegram/commit/27531a20af8d5c99cb1f763dd96abdd8f7c4c3e7))
* **web:** revoke asks twice on the canary and counts live grants only ([9417a53](https://github.com/mctlhq/mctl-telegram/commit/9417a53404b1a908b66f1841fd8fa70f6a0a1978))

## [0.127.0](https://github.com/mctlhq/mctl-telegram/compare/0.126.0...0.127.0) (2026-11-07)


### Features

* **connectfunnel:** split other into portal, coding and local agents ([f787a6d](https://github.com/mctlhq/mctl-telegram/commit/f787a6d12ac480333570ef263a69f9d256dd0a9c))
* **connectfunnel:** split other into portal, coding and local agents ([cece40a](https://github.com/mctlhq/mctl-telegram/commit/cece40a4865b389454697752300e8763fc3a48c3))
* **oauth:** record the code channel on the phone audit row ([e0dadfc](https://github.com/mctlhq/mctl-telegram/commit/e0dadfc6c4c85375c9e8fc2c037752fd3cc1e325))
* **oauth:** record the code channel on the phone audit row ([1ec5b90](https://github.com/mctlhq/mctl-telegram/commit/1ec5b90b670ae4287f9009fec10af7bfb6892237))


### Bug Fixes

* **audit:** a failed chain read is not an empty history ([c637866](https://github.com/mctlhq/mctl-telegram/commit/c6378668063bf5df7c74349b06f87bc9ef9fb688))
* **audit:** keep the audit row when the request is gone ([a43cf7d](https://github.com/mctlhq/mctl-telegram/commit/a43cf7d3ee711d5dde3ef78c838b3e25cc4f8e9b))
* **audit:** keep the audit row when the request is gone ([d62a865](https://github.com/mctlhq/mctl-telegram/commit/d62a8650b1033e730ae1b87bbed7ec1471c12cc0))
* **oauth:** keep handleEnableStart's doc comment attached ([6ce5475](https://github.com/mctlhq/mctl-telegram/commit/6ce54753f090d1029cfab9a99495651049c4ba02))
* **oauth:** name the channel Telegram chose on the code screen ([fcfcdb5](https://github.com/mctlhq/mctl-telegram/commit/fcfcdb5d20c9fdc273823bf1fde4f2338a3b506a))
* **oauth:** name the channel Telegram chose on the code screen ([86c0f2d](https://github.com/mctlhq/mctl-telegram/commit/86c0f2d474c833d77757e44233c27d5b84259ec5))

## [0.126.0](https://github.com/mctlhq/mctl-telegram/compare/0.125.3...0.126.0) (2026-11-07)


### Features

* **oauth:** three-step connect wizard, send choice on the phone screen ([d09d9a8](https://github.com/mctlhq/mctl-telegram/commit/d09d9a8fbf1c901ed52e122023b2e10f3925192f))
* **oauth:** three-step connect wizard, send choice on the phone screen ([11592b8](https://github.com/mctlhq/mctl-telegram/commit/11592b833429c0e5fa3e1d79f70e4860fc7011b6)), closes [#1157](https://github.com/mctlhq/mctl-telegram/issues/1157)
* **seo:** optimize docs and local bridge snippets for AI intent ([e2c0ec8](https://github.com/mctlhq/mctl-telegram/commit/e2c0ec82abb42571210afc4ce0d6763e3317a25e))
* **seo:** optimize docs and local bridge snippets for AI intent ([12f32f1](https://github.com/mctlhq/mctl-telegram/commit/12f32f16b89c8fb56062206bdd3ac778f9338faa))


### Bug Fixes

* **mcp:** join send-status hints as sentences ([af1f062](https://github.com/mctlhq/mctl-telegram/commit/af1f062ebd0f6180a50ed3137f315beeef8202f9))
* **oauth:** keep the same-host 302 and scope the sign-in-again hint ([fe46060](https://github.com/mctlhq/mctl-telegram/commit/fe46060719879a14b3a01b6bda289b040ade7f86))
* **oauth:** name the next step when a sign-in gets no Telegram session ([04f36ac](https://github.com/mctlhq/mctl-telegram/commit/04f36acd20f77926a20f06171b30b50144bc247a))
* **oauth:** name the next step when a sign-in gets no Telegram session ([25b1536](https://github.com/mctlhq/mctl-telegram/commit/25b153690c051b2223c6c2734afa4886bc4b445b)), closes [#1127](https://github.com/mctlhq/mctl-telegram/issues/1127) [#1157](https://github.com/mctlhq/mctl-telegram/issues/1157)
* **oauth:** wizard QR start reads the send checkbox too ([df154ec](https://github.com/mctlhq/mctl-telegram/commit/df154ec47a186be07475cf533a5d3dec80c7b779)), closes [#1157](https://github.com/mctlhq/mctl-telegram/issues/1157)
* **web:** let any origin read GET /api/stats ([9aded86](https://github.com/mctlhq/mctl-telegram/commit/9aded86566922c47e67d84a3f236bbf07c4c8be0))
* **web:** let any origin read GET /api/stats ([e4de532](https://github.com/mctlhq/mctl-telegram/commit/e4de532468a77b43a2e31259c8476c47a7d1cf42)), closes [#1157](https://github.com/mctlhq/mctl-telegram/issues/1157)

## [0.125.3](https://github.com/mctlhq/mctl-telegram/compare/0.125.2...0.125.3) (2026-11-06)


### Bug Fixes

* **branding:** add raster apple-touch-icon, binary favicon.ico, and ecosystem links ([a743d1e](https://github.com/mctlhq/mctl-telegram/commit/a743d1ea9efc34bbc26e121d41a3e3bf940dbd78))
* **branding:** add raster apple-touch-icon, binary favicon.ico, and ecosystem links ([ff08951](https://github.com/mctlhq/mctl-telegram/commit/ff089514c53d20e11318c08ec505fb165b9d1c65))

## [0.125.2](https://github.com/mctlhq/mctl-telegram/compare/0.125.1...0.125.2) (2026-11-06)


### Bug Fixes

* **seo:** cache-bust OpenGraph image to purge outdated preview ([78ee3fc](https://github.com/mctlhq/mctl-telegram/commit/78ee3fc3d1fa1623ceebc9b1ddc54ef28f190f4c))

## [0.125.1](https://github.com/mctlhq/mctl-telegram/compare/0.125.0...0.125.1) (2026-11-06)


### Bug Fixes

* **login:** end replaced sessions of another account ([80b6059](https://github.com/mctlhq/mctl-telegram/commit/80b6059f5cdebf17def6441606da485f603dd504))
* **login:** end replaced sessions of another account ([e4b4774](https://github.com/mctlhq/mctl-telegram/commit/e4b4774873d9babc9fc4687d87b4acb6a4114d16))

## [0.125.0](https://github.com/mctlhq/mctl-telegram/compare/0.124.1...0.125.0) (2026-11-06)


### Features

* **acquisition:** ask how people found us instead of a cookie ([7b1902a](https://github.com/mctlhq/mctl-telegram/commit/7b1902ae9507b7f831ac7522803ac0b2d05ac2d8))
* **acquisition:** ask how people found us instead of a cookie ([b068363](https://github.com/mctlhq/mctl-telegram/commit/b06836332f857cbd9bef336d287aac7d35af7a4c))
* **db:** encrypt job leads and delete them after 90 days ([fb462a3](https://github.com/mctlhq/mctl-telegram/commit/fb462a3ac41c0e6848543b41d280efaf182275c7))
* **db:** encrypt job leads and delete them after 90 days ([e9f85aa](https://github.com/mctlhq/mctl-telegram/commit/e9f85aad16e09f485279ab156cabf41436badd56))


### Bug Fixes

* **db:** delete job leads before their result bindings ([45fc050](https://github.com/mctlhq/mctl-telegram/commit/45fc0506493aae0b4995de0aed60581160fde4d3))
* **db:** erase the sealed session on every revocation ([2e5e6ba](https://github.com/mctlhq/mctl-telegram/commit/2e5e6ba327aad25f4c8a359f01949963cb053d59))
* **db:** erase the sealed session on every revocation ([d16fdf7](https://github.com/mctlhq/mctl-telegram/commit/d16fdf79e90e7a09362c3510f42bc18ee89501fd))
* **web:** name the operator on the privacy page ([47ccdbd](https://github.com/mctlhq/mctl-telegram/commit/47ccdbd43afe07cc6c80e334c1354432c3fc1021))
* **web:** name the operator on the privacy page ([c04e1ec](https://github.com/mctlhq/mctl-telegram/commit/c04e1ec535520c2978c3b516606f51eb58c0b8fa))

## [0.124.1](https://github.com/mctlhq/mctl-telegram/compare/0.124.0...0.124.1) (2026-11-06)


### Bug Fixes

* **account:** end the Telegram session on disconnect and delete ([fae8e1d](https://github.com/mctlhq/mctl-telegram/commit/fae8e1d6f2ef55ab723ca9383fde1899a007400e))
* **account:** end the Telegram session on disconnect and delete ([ce398f7](https://github.com/mctlhq/mctl-telegram/commit/ce398f763acb656b4e755d9fb4004d79fbb6db80))
* **deps:** bump brotli and compress past reachable advisories ([3b0cf22](https://github.com/mctlhq/mctl-telegram/commit/3b0cf22e5b753f51a8e7e2329a461857f6f0562c))
* **deps:** bump brotli and compress past reachable advisories ([5ff7445](https://github.com/mctlhq/mctl-telegram/commit/5ff7445986e91126d4aea5424c18a782c800a5ba))

## [0.124.0](https://github.com/mctlhq/mctl-telegram/compare/0.123.2...0.124.0) (2026-11-05)


### Features

* **agent:** add hard limiters for time-boxed managed runs ([5dfad36](https://github.com/mctlhq/mctl-telegram/commit/5dfad36aa7eca27b5500e5e6c4d2c3b9ea9d8f34))
* **agent:** add hard limiters for time-boxed managed runs ([dfa6b5a](https://github.com/mctlhq/mctl-telegram/commit/dfa6b5aac8f5ba9303c267c17c0a06efbd449cb3))
* **agents:** issue-1092-feat-agent-managed-tier-usage-ledger-wit ([a787e97](https://github.com/mctlhq/mctl-telegram/commit/a787e97940efe54863695fb82c5d190f905a8f4c))
* **agents:** issue-1092-feat-agent-managed-tier-usage-ledger-wit ([b33966d](https://github.com/mctlhq/mctl-telegram/commit/b33966d3a5d9eccb76daab0257c299fdb0c0b0b5))
* **agents:** issue-1094-ci-release-publish-the-agent-worker-imag ([5b73592](https://github.com/mctlhq/mctl-telegram/commit/5b73592335484cba9558b21baa13578cf4fb9447))
* **agents:** issue-1095-docs-managed-runtime-env-table-spec-t4-r ([0bf4c0f](https://github.com/mctlhq/mctl-telegram/commit/0bf4c0f8c18cc992eaa68d4c74927add4185abb7))
* **alerts:** mirror managed budget alerts and add runbooks ([e27b955](https://github.com/mctlhq/mctl-telegram/commit/e27b955eeba0b568d8af75ca84a7b8c6f9fba7ea))
* **alerts:** mirror managed budget alerts and add runbooks ([cdf6ed7](https://github.com/mctlhq/mctl-telegram/commit/cdf6ed75dc969427bd1ae670401a56803c9882da))


### Bug Fixes

* **agentapi:** only the job token settles a managed reservation ([c956663](https://github.com/mctlhq/mctl-telegram/commit/c9566634c79a0163a30d0236ca9a7fa456380fbe))
* **agent:** hold worker-ended reservations, bound model label ([8eaf066](https://github.com/mctlhq/mctl-telegram/commit/8eaf066e8ef0711bc5fa1f442ffd75e9951e8649))
* **agent:** managed-only model label slots, reserved partial index ([8341c9b](https://github.com/mctlhq/mctl-telegram/commit/8341c9bf3572098ec3ace2a2cd28897e472da8a0))
* **agents:** address P1/P2 codex findings on issue-1094-ci-release-publish-the-agent-worker-imag ([1cbd97a](https://github.com/mctlhq/mctl-telegram/commit/1cbd97aa0b6bf90e26cbe0f28e92313b26470b4f))
* **gate-889:** close sampler and detector gaps found in review ([e8f54fa](https://github.com/mctlhq/mctl-telegram/commit/e8f54fa06b4a02462934cfa02e0aba32a8ce1359))

## [0.123.2](https://github.com/mctlhq/mctl-telegram/compare/0.123.1...0.123.2) (2026-11-03)


### Bug Fixes

* **web:** serve HEAD / as the landing page, not as MCP ([9566c02](https://github.com/mctlhq/mctl-telegram/commit/9566c0265b5b3c54b1ef402546f086bf077f0e9e))
* **web:** serve HEAD / as the landing page, not as MCP ([0ddf54b](https://github.com/mctlhq/mctl-telegram/commit/0ddf54ba3d9ec4d8c7e7c7a5b73ef84ee64f31bf))

## [0.123.1](https://github.com/mctlhq/mctl-telegram/compare/0.123.0...0.123.1) (2026-11-03)


### Bug Fixes

* **server:** answer HEAD on GET routes so uptime monitors see 200 ([7339d27](https://github.com/mctlhq/mctl-telegram/commit/7339d2774e8c6b7a3ad4dcc976ae0e645be0411c))
* **server:** answer HEAD on GET routes so uptime monitors see 200 ([d3e19c7](https://github.com/mctlhq/mctl-telegram/commit/d3e19c7a4851d08326da14c3e92befd37815cf2a))

## [0.123.0](https://github.com/mctlhq/mctl-telegram/compare/0.122.0...0.123.0) (2026-11-03)


### Features

* **agents:** issue-1090-feat-agentapi-pool-credential-and-manage ([5f5fe9b](https://github.com/mctlhq/mctl-telegram/commit/5f5fe9be6168553cd1a3a2e51df1264f6c9a79a5))
* **agents:** issue-1090-feat-agentapi-pool-credential-and-manage ([42cd1df](https://github.com/mctlhq/mctl-telegram/commit/42cd1dfcaabcfec77a62246c0297ea6315770dc0))


### Bug Fixes

* **agents:** make the managed claim cap and runtime fence authoritative ([99f3853](https://github.com/mctlhq/mctl-telegram/commit/99f38530f55036f3f652befc51df295432e4860e))
* **agents:** one managed job per account per response across pages ([1f8722a](https://github.com/mctlhq/mctl-telegram/commit/1f8722ae8ece8042e1d42e500b1092569d405f8b))
* **agents:** page managed claim candidates with a keyset cursor ([2aab313](https://github.com/mctlhq/mctl-telegram/commit/2aab313f3efddac6b11d00d4daadd3118fd1fdf0))
* **agents:** stop skipped accounts starving the managed pool ([d1a9e03](https://github.com/mctlhq/mctl-telegram/commit/d1a9e03078ca9cbd569980828424c44a7b40ceae))

## [0.122.0](https://github.com/mctlhq/mctl-telegram/compare/0.121.1...0.122.0) (2026-11-02)


### Features

* **agent-worker:** add minimal OpenAI chat client ([467885c](https://github.com/mctlhq/mctl-telegram/commit/467885c77fc64dfea2b1c989019e703a190fef51))
* **agent-worker:** add OpenAI token pricing ([ee9b4b3](https://github.com/mctlhq/mctl-telegram/commit/ee9b4b37376baf04058f369cc1b40b1bd7896193))
* **agent-worker:** add OpenAI-compatible runner ([dee9c19](https://github.com/mctlhq/mctl-telegram/commit/dee9c19b47eaa586259c4e1aca54965634a18ce8))
* **agent-worker:** classify provider 429 as usage limit ([67e4de0](https://github.com/mctlhq/mctl-telegram/commit/67e4de0625bdca8359a8a7ef2f7cb57f9a99d67a))
* **agent-worker:** OpenAI-compatible runner behind shared tool set ([3138bd0](https://github.com/mctlhq/mctl-telegram/commit/3138bd0b47a12930ee7aa125e0f74be904395e1f))
* **agent-worker:** select Claude or OpenAI runner ([74f0280](https://github.com/mctlhq/mctl-telegram/commit/74f0280e104680f7b0d1b0c1aeb5019fd8e802b3))
* **agent-worker:** share tool definitions across runners ([a14c137](https://github.com/mctlhq/mctl-telegram/commit/a14c137841451ac50bb9081147b698491238ab79))
* **agents:** external runtime contract, threat model and conformance runner ([4897b63](https://github.com/mctlhq/mctl-telegram/commit/4897b63d9d19962c5b9a276137924595edb31458))
* **agents:** issue-1046-p4-5-external-runtime-contract-threat-mo ([f388a5c](https://github.com/mctlhq/mctl-telegram/commit/f388a5c53965a127a44cd88aaf122383e97506a2))
* **agents:** issue-1057-e2e-low-frequency-live-telegram-login-pr ([937881c](https://github.com/mctlhq/mctl-telegram/commit/937881ccc1f3105d00e7700df955f562ea992bca))
* **agents:** issue-1057-e2e-low-frequency-live-telegram-login-pr ([9311fac](https://github.com/mctlhq/mctl-telegram/commit/9311fac34f9aae52331c92611a209292f996613d))
* **agents:** issue-1089-feat-assistant-runtime-field-on-assistan ([33aeab7](https://github.com/mctlhq/mctl-telegram/commit/33aeab768c5fa70000d1215a129c04b3c112b331))
* **agents:** issue-1089-feat-assistant-runtime-field-on-assistan ([7401fc9](https://github.com/mctlhq/mctl-telegram/commit/7401fc9e2954b44d4e1cece4a0b926627646049d))


### Bug Fixes

* **agent-worker:** bound retries and preserve canceled-run cost ([1c151f8](https://github.com/mctlhq/mctl-telegram/commit/1c151f8b411b73274dc2e3aa66ffae6bd5703419))
* **agent-worker:** default OpenAI user agent ([197026b](https://github.com/mctlhq/mctl-telegram/commit/197026b5477ff2ffc101e3d060572f78b7a3e3d9))
* **agent-worker:** report cost with account token, restore guard rationale, fail closed on missing usage ([5aa4a0e](https://github.com/mctlhq/mctl-telegram/commit/5aa4a0e984387e1eb773c83c259bfc86f522bcad))
* **agents:** address P1/P2 codex findings on issue-1057-e2e-low-frequency-live-telegram-login-pr ([2a6ee2d](https://github.com/mctlhq/mctl-telegram/commit/2a6ee2dc2c4e194b9083b7cb982987bde89e4007))
* **agents:** managed runtime review follow-ups for [#1089](https://github.com/mctlhq/mctl-telegram/issues/1089) ([91463de](https://github.com/mctlhq/mctl-telegram/commit/91463de22c0f17497cf2a47b69a58385d124070b))
* **assistant:** do not send an unstated runtime; HTTP test for the admin install route ([33833eb](https://github.com/mctlhq/mctl-telegram/commit/33833ebdc46a432f90b555c6af4bd621b78e90b0))
* **assistant:** erase managed consent on opt-out, keep runtime when unstated ([cf737e7](https://github.com/mctlhq/mctl-telegram/commit/cf737e73e3dad73534d19f36c6193d442db66d1a))
* **assistant:** managed runtime review follow-ups for [#1089](https://github.com/mctlhq/mctl-telegram/issues/1089) (round 2) ([42e08db](https://github.com/mctlhq/mctl-telegram/commit/42e08dbb7f2cd850a78fcea04a780598a407579b))
* **conformance:** treat job_id 0 as unnamed and tidy the runner ([ba1a58b](https://github.com/mctlhq/mctl-telegram/commit/ba1a58bb47b632457db086f5cc828256d2cf65ca))
* **login-proof:** use Migrate, fail closed on cleanup without a hash ([1292475](https://github.com/mctlhq/mctl-telegram/commit/1292475527679b075efa06315dacf568fe458972)), closes [#1057](https://github.com/mctlhq/mctl-telegram/issues/1057)

## [0.121.1](https://github.com/mctlhq/mctl-telegram/compare/0.121.0...0.121.1) (2026-11-01)


### Bug Fixes

* **ui:** rename footer 'Platform' link to 'MCTL' ([1d4fa31](https://github.com/mctlhq/mctl-telegram/commit/1d4fa3128a0adc06c045d5c87102176858639f32))
* **ui:** rename footer 'Platform' link to 'MCTL' ([3772365](https://github.com/mctlhq/mctl-telegram/commit/377236587ad02039d1d0607adeba91fc2a66c2b7))

## [0.121.0](https://github.com/mctlhq/mctl-telegram/compare/0.120.0...0.121.0) (2026-11-01)


### Features

* **web:** one card per assistant on /assistants, compact full-width grid ([93a9085](https://github.com/mctlhq/mctl-telegram/commit/93a9085c6038bd3f1e19f6cfac3891b69968f867))

## [0.120.0](https://github.com/mctlhq/mctl-telegram/compare/0.119.0...0.120.0) (2026-11-01)


### Features

* **web:** lighter landing page (design handoff 1b) ([5ab546e](https://github.com/mctlhq/mctl-telegram/commit/5ab546eacb777cd4f6b04033534479698df34f91))
* **web:** lighter landing page (design handoff 1b) ([37e8a8c](https://github.com/mctlhq/mctl-telegram/commit/37e8a8c4f3a9d47443bd0421957adffebecf165c))


### Bug Fixes

* **oauth:** give Server its own logger and join login-flow goroutines in tests ([08fc7cb](https://github.com/mctlhq/mctl-telegram/commit/08fc7cb94f9348f86c97641c3bcb180dca8af3f2))
* **oauth:** inject a per-server logger and join login-flow goroutines in tests ([6d4c095](https://github.com/mctlhq/mctl-telegram/commit/6d4c095ea03a4f0d0e20a337098a6d63c566d906))

## [0.119.0](https://github.com/mctlhq/mctl-telegram/compare/0.118.0...0.119.0) (2026-11-01)


### Features

* **agents:** issue-1072-feat-onboarding-record-acquisition-sourc ([c56b570](https://github.com/mctlhq/mctl-telegram/commit/c56b57033ff00e4eefe8ff9ee9197c2c567fed83))
* **landing:** show connected sessions instead of sessions used this hour ([fed7c1b](https://github.com/mctlhq/mctl-telegram/commit/fed7c1b6426d4ccca7461edb5b783dc6b219a01b))
* **landing:** show connected sessions instead of sessions used this hour ([2d9104d](https://github.com/mctlhq/mctl-telegram/commit/2d9104dbaf89196c222e70d5cb5a3de89d7d88db))

## [0.118.0](https://github.com/mctlhq/mctl-telegram/compare/0.117.0...0.118.0) (2026-11-01)


### Features

* **landing:** live usage numbers on the home page and GET /api/stats ([03b62f8](https://github.com/mctlhq/mctl-telegram/commit/03b62f84403c3d649f2526b1da956e0e9e5ee0fb))
* **landing:** live usage numbers on the home page and GET /api/stats ([dce0249](https://github.com/mctlhq/mctl-telegram/commit/dce024912f37cae90c2197c1fc366db46ccc8326))


### Bug Fixes

* **stats:** exclude the canary from accounts and online sessions too ([d3afbae](https://github.com/mctlhq/mctl-telegram/commit/d3afbaef1767074429efd8c24812f567a5b9c7dc))

## [0.117.0](https://github.com/mctlhq/mctl-telegram/compare/0.116.0...0.117.0) (2026-11-01)


### Features

* **agent-worker:** let the Mac host worker track production releases ([859b9ea](https://github.com/mctlhq/mctl-telegram/commit/859b9eac9a80e6c471c32a94e20ae3a1621dd2ba))
* **agent-worker:** let the Mac host worker track production releases ([f2a6f1c](https://github.com/mctlhq/mctl-telegram/commit/f2a6f1cf984869119031b81b2e1da939eb71a979))

## [0.116.0](https://github.com/mctlhq/mctl-telegram/compare/0.115.0...0.116.0) (2026-11-01)


### Features

* **seo:** add sitemap, robots.txt, and discover robots directive ([b5c9ec3](https://github.com/mctlhq/mctl-telegram/commit/b5c9ec37258393d5498f0f7a033e344247c3d550))


### Bug Fixes

* **agent:** measure the flood-wait bound from the reservation ([b8ec7fc](https://github.com/mctlhq/mctl-telegram/commit/b8ec7fcce5b6fe7ac95ed7a5d9bff068d9af86c7))
* **agent:** report a lost race instead of a denial it did not make ([186f9d9](https://github.com/mctlhq/mctl-telegram/commit/186f9d931a0a2266f31a74fb492ad55ce1bc64e6))
* **agent:** settle definitive send refusals and bound gate-held retries ([ae332ea](https://github.com/mctlhq/mctl-telegram/commit/ae332eae40799514d8d0df57ddacd1ec5ab26e92))
* **agent:** treat a flood wait on a decided row as a lost race ([3c6cfae](https://github.com/mctlhq/mctl-telegram/commit/3c6cfae0105634379300513da8bca210da546d19))

## [0.115.0](https://github.com/mctlhq/mctl-telegram/compare/0.114.0...0.115.0) (2026-10-31)


### Features

* **agent:** enforce an assistant's tool set server-side ([dec71d8](https://github.com/mctlhq/mctl-telegram/commit/dec71d8385231474f2225f5ca0840b098ad6fc22))
* **agent:** enforce an assistant's tool set server-side ([2cdd8a2](https://github.com/mctlhq/mctl-telegram/commit/2cdd8a2301dc505d18a97d82de29566fef08bc16)), closes [#1041](https://github.com/mctlhq/mctl-telegram/issues/1041)
* **agenteval:** baseline eval core for fork promotion ([e703e75](https://github.com/mctlhq/mctl-telegram/commit/e703e75e764aabd7fa0f064aa03400f817e12222))
* **agenteval:** baseline eval core for fork promotion (P4.3 S1) ([3322543](https://github.com/mctlhq/mctl-telegram/commit/3322543bd278fbb316f1c4886411355c2424a948))
* **assistant:** fork document, name and narrowing rules ([fac8889](https://github.com/mctlhq/mctl-telegram/commit/fac88899d9e4fbbead2a256a0e31e3221f3067ca)), closes [#1043](https://github.com/mctlhq/mctl-telegram/issues/1043)
* **assistant:** hr-recruiter 0.1.1 holds pay for the owner ([673953a](https://github.com/mctlhq/mctl-telegram/commit/673953afa8f99b76eca04f254ff244672432db7c))
* **assistant:** hr-recruiter 0.1.1 holds pay for the owner ([1d494d5](https://github.com/mctlhq/mctl-telegram/commit/1d494d5e5a8a6accecce9d3ad3bbee74b325ef58))
* **assistant:** install and run private forks, observe only ([b0c112b](https://github.com/mctlhq/mctl-telegram/commit/b0c112b0140c969cfe5138e98f5131ef7bdc652a)), closes [#1043](https://github.com/mctlhq/mctl-telegram/issues/1043)
* **assistant:** private forks of catalog assistants (P4.2) ([c7d8113](https://github.com/mctlhq/mctl-telegram/commit/c7d8113bce03b916fcfd42fb5a4d5c755cbefafd))
* **db:** assistant_forks store, quotas and purge ([58a36fa](https://github.com/mctlhq/mctl-telegram/commit/58a36fa8c1b028a9b05e1dd684cac79761852456)), closes [#1043](https://github.com/mctlhq/mctl-telegram/issues/1043)
* **mcp:** fork_assistant, update_fork and delete_fork ([3342be1](https://github.com/mctlhq/mctl-telegram/commit/3342be1686a3fd679a8206596aaf757eb6b9733f)), closes [#1043](https://github.com/mctlhq/mctl-telegram/issues/1043)
* **seo:** emit noindex on privacy and terms pages ([c9c5a39](https://github.com/mctlhq/mctl-telegram/commit/c9c5a39377bb67887f0c5afb1756ab7950cd80da))
* **seo:** emit noindex on privacy and terms pages ([ed78f36](https://github.com/mctlhq/mctl-telegram/commit/ed78f360e4c5049547b561169e1b30c46eed64ed))
* **seo:** link ecosystem services and add application schema ([7eadbb4](https://github.com/mctlhq/mctl-telegram/commit/7eadbb4b4dc8fa76a3d3d59a89264d9a4a5c851e))
* **seo:** link ecosystem services and add application schema ([580aa02](https://github.com/mctlhq/mctl-telegram/commit/580aa0227af093aa6a6ddacaa7c6f5eafdacae21))
* **web:** accent discipline, hero rhythm and copy pass on public pages ([5972848](https://github.com/mctlhq/mctl-telegram/commit/59728485de2db930317fcdaf96bc1023d87ec60f))
* **web:** accent discipline, hero rhythm and copy pass on public pages ([0401d1b](https://github.com/mctlhq/mctl-telegram/commit/0401d1b62ebd43307d47b9a6b45518d21f3c5771))
* **web:** link /assistants from the header, centre the site shell ([6b6cbd4](https://github.com/mctlhq/mctl-telegram/commit/6b6cbd453349eae2abb07214ab6a924d038af15c))
* **web:** link /assistants from the header, centre the site shell ([ad1fc7d](https://github.com/mctlhq/mctl-telegram/commit/ad1fc7dddcab11f5eb6b24cce530681e3470a8b8))


### Bug Fixes

* **agent:** end ambiguous sends in delivery_unknown, not retries ([99a7d3e](https://github.com/mctlhq/mctl-telegram/commit/99a7d3eab78de39d205dda83326b8bdd3ba63c27))
* **agent:** end ambiguous sends in delivery_unknown, not retries ([b69e4f3](https://github.com/mctlhq/mctl-telegram/commit/b69e4f341214f898f98648bfef21d13a38ed0c44))
* **agent:** end recovery retries that hit RANDOM_ID_DUPLICATE ([ae781d6](https://github.com/mctlhq/mctl-telegram/commit/ae781d6734e2a11be6b8dddf507f13804b3dd639))
* **agenteval:** close the review's four gaps in the eval core ([8cf7318](https://github.com/mctlhq/mctl-telegram/commit/8cf7318d285a727d9e9de2e22d3be54288439776))
* **agent:** key the echo window on the send, not the draft ([18248ad](https://github.com/mctlhq/mctl-telegram/commit/18248adb651a529009c659987032400ee684dba6))
* **agent:** look up and match late sends from the send, not the draft ([22203ed](https://github.com/mctlhq/mctl-telegram/commit/22203ed0529db64829822989c68020217a793de9))
* **agent:** read get_lead through a lead-only route ([dfe3b4d](https://github.com/mctlhq/mctl-telegram/commit/dfe3b4d9469c00384e75639d78430cd0f9e65ea6)), closes [#1043](https://github.com/mctlhq/mctl-telegram/issues/1043)
* **agent:** record a duplicate on the first send as delivered ([3276946](https://github.com/mctlhq/mctl-telegram/commit/3276946e034c14cf1c2954e6c51d7c0c3071213e))
* **agent:** trust echo-noted ids; treat notification duplicates as sent ([1bd198d](https://github.com/mctlhq/mctl-telegram/commit/1bd198da6461da568fc5971cb2be782c0ea131c5))
* **assistant:** close two intent loosenings in fork validation ([56ad117](https://github.com/mctlhq/mctl-telegram/commit/56ad117216eea3930b5b5cad6c3d248136749c44)), closes [#1043](https://github.com/mctlhq/mctl-telegram/issues/1043)
* **ui:** keep the eyebrow status dot round on phones ([97d7e9d](https://github.com/mctlhq/mctl-telegram/commit/97d7e9d65b8577071bde44e237c827bcdc5a81be))
* **ui:** re-mirror site.css 0.19.0 after the review fixes ([ae41f19](https://github.com/mctlhq/mctl-telegram/commit/ae41f19c469e6e205906cc721ad0eca9285788d1))
* **ui:** use publicBaseURL for json-ld and assert ecosystem links ([b7d4a1d](https://github.com/mctlhq/mctl-telegram/commit/b7d4a1d6567599ab88ccbc2113ce332128973578))
* **web:** size the demo video frame from the video's own ratio ([c34f778](https://github.com/mctlhq/mctl-telegram/commit/c34f7784e86357accf6e285ef2783936b29010e2))
* **web:** size the demo video frame from the video's own ratio ([f3680d0](https://github.com/mctlhq/mctl-telegram/commit/f3680d0f97a62e02ce371d862d78e14b8058d387))

## [0.114.0](https://github.com/mctlhq/mctl-telegram/compare/0.113.0...0.114.0) (2026-10-31)


### Features

* **agent:** fence assistant work by install revision ([cb4c901](https://github.com/mctlhq/mctl-telegram/commit/cb4c9014d33a3b8a7c89b21b2434bfee0bfed1b1))
* **agent:** fence assistant work by install revision ([5b43140](https://github.com/mctlhq/mctl-telegram/commit/5b431404aa4c09929878aea401ad32b83acc60f0)), closes [#1018](https://github.com/mctlhq/mctl-telegram/issues/1018)
* **agent:** materialized registry form for catalog assistants ([75c0fc6](https://github.com/mctlhq/mctl-telegram/commit/75c0fc6922cf6d2fffd762d55c877f31c3f06522))
* **agent:** materialized registry form for catalog assistants ([3ae648a](https://github.com/mctlhq/mctl-telegram/commit/3ae648af984ee9f8e8bd38e0f6f276cc9ea0e09b)), closes [#1019](https://github.com/mctlhq/mctl-telegram/issues/1019)
* **agent:** one install service with a revision compare-and-set ([c3df35d](https://github.com/mctlhq/mctl-telegram/commit/c3df35d5faed59cc638667d54d89d7e5f497b502)), closes [#1021](https://github.com/mctlhq/mctl-telegram/issues/1021)
* **agent:** publish hr-recruiter as a public, active assistant ([1328f4e](https://github.com/mctlhq/mctl-telegram/commit/1328f4e0646b23ec81abeadfa889e9015bac4c39))
* **agent:** registry-backed assistant definitions with a DB snapshot ([ae8126e](https://github.com/mctlhq/mctl-telegram/commit/ae8126ec11e81c82b014d6111177cfd070af3bd0))
* **agent:** registry-backed assistant definitions with a DB snapshot ([38ea277](https://github.com/mctlhq/mctl-telegram/commit/38ea27740f406d7fb70a99879fe7870b4a4292a6)), closes [#1020](https://github.com/mctlhq/mctl-telegram/issues/1020)
* **mcp:** assistant install tools on one install service ([336deac](https://github.com/mctlhq/mctl-telegram/commit/336deac8ef86c20c865c7ada53ca3d01a4e04000))
* **mcp:** list_assistants, install_assistant and update_install ([72fa12b](https://github.com/mctlhq/mctl-telegram/commit/72fa12b3fd5c3cb3ae6cd1a79ce6f41109debf0a)), closes [#1021](https://github.com/mctlhq/mctl-telegram/issues/1021)
* **web:** assistant catalog page and manage-page install section ([308d8a1](https://github.com/mctlhq/mctl-telegram/commit/308d8a1a57b3016a5ea20dff5b6d004fe45626ef))
* **web:** assistant catalog page and manage-page install section ([9c02941](https://github.com/mctlhq/mctl-telegram/commit/9c02941cfd069bdb6d26f9851634358e7fdf54e2)), closes [#1022](https://github.com/mctlhq/mctl-telegram/issues/1022)


### Bug Fixes

* **agent:** address review nits on the registry snapshot ([4a6d5a6](https://github.com/mctlhq/mctl-telegram/commit/4a6d5a6abbb45363bb4d5232a620eeefe156482b))
* **agent:** canonical JSON keeps &lt;, &gt; and & literal ([6273a72](https://github.com/mctlhq/mctl-telegram/commit/6273a72d1c3a76e7a18737ed08eab86c8eb27a8e))
* **agent:** clear the pre-P3.2 hr-recruiter digest on migrate ([c28ea81](https://github.com/mctlhq/mctl-telegram/commit/c28ea81ae3105feea2b9d8ae8d0c0a8e199a841e))
* **agent:** compare-and-set every install; fresh accounts report rev 1 ([cc454c4](https://github.com/mctlhq/mctl-telegram/commit/cc454c4cfe69450a73262de33b0c8e8750c01f33))
* **agent:** keep install-fence refusals explainable ([305b156](https://github.com/mctlhq/mctl-telegram/commit/305b1567e1a6cde5ef402ad1555e3dc6d10c2f6d))
* **web:** refuse non-finite numbers; choices select only for strings ([9f2a565](https://github.com/mctlhq/mctl-telegram/commit/9f2a565fd5055a310463af7165d79cbedc9a4067)), closes [#1022](https://github.com/mctlhq/mctl-telegram/issues/1022)

## [0.113.0](https://github.com/mctlhq/mctl-telegram/compare/0.112.0...0.113.0) (2026-10-31)


### Features

* **agent:** add /mctl unpause and /mctl assistant ([7d3c2cd](https://github.com/mctlhq/mctl-telegram/commit/7d3c2cddaf35eaeebee9c28dcfd09cb03dd82877))
* **agent:** add /mctl unpause and /mctl assistant ([862b493](https://github.com/mctlhq/mctl-telegram/commit/862b49330ac8a5d0b2c1205634cc3bb141a6e68a)), closes [#1002](https://github.com/mctlhq/mctl-telegram/issues/1002)
* **agent:** enforce outside_hours assistant schedules ([7f000d2](https://github.com/mctlhq/mctl-telegram/commit/7f000d296a33b73b7a11aca702e93003a58e551c))
* **agent:** enforce outside_hours assistant schedules ([f56796c](https://github.com/mctlhq/mctl-telegram/commit/f56796cfeead7993d051a2f50dccc625767b117b)), closes [#1002](https://github.com/mctlhq/mctl-telegram/issues/1002)
* **agent:** enforce the audience scope of assistant installs ([d854518](https://github.com/mctlhq/mctl-telegram/commit/d8545188c50fd0d44f238c158e65b527cbee7c67)), closes [#1002](https://github.com/mctlhq/mctl-telegram/issues/1002)
* **agent:** enforce the never tier of assistant intents ([b33ddd3](https://github.com/mctlhq/mctl-telegram/commit/b33ddd3f958946c98b98f2d8e40f763e5ad4224d))
* **agent:** enforce the never tier of assistant intents ([35c062d](https://github.com/mctlhq/mctl-telegram/commit/35c062dec7207aefd8368b4b8203b1883c8c7557)), closes [#1002](https://github.com/mctlhq/mctl-telegram/issues/1002)
* **agent:** let assistants name tools by generic aliases ([fc09eb6](https://github.com/mctlhq/mctl-telegram/commit/fc09eb61e40634d26ae228ab62b05536bd0e97a8))
* **agent:** let assistants name tools by generic aliases ([6f84070](https://github.com/mctlhq/mctl-telegram/commit/6f84070f169d85cd76d5198b351be9f8cce2facd)), closes [#1002](https://github.com/mctlhq/mctl-telegram/issues/1002)


### Bug Fixes

* **agent:** ignore min user entities for the contact flag ([9bd0219](https://github.com/mctlhq/mctl-telegram/commit/9bd02199df955429fc4bf3c18d61195b74884cc7))
* **agent:** reject signed and Local schedule values ([34cb5f8](https://github.com/mctlhq/mctl-telegram/commit/34cb5f87fbb0b3ac371a6c0d3640005877176e68))
* **agent:** show the assistant without decrypting its install ([d3723ca](https://github.com/mctlhq/mctl-telegram/commit/d3723cab75d7db23f7106f0869b06fc63ececa81))
* **agent:** skip the model for conversations the owner handles ([fbb2d35](https://github.com/mctlhq/mctl-telegram/commit/fbb2d35fc657100a54a9201d139a6bee7ef984b9))
* **agent:** skip the model for conversations the owner handles ([f6b77bc](https://github.com/mctlhq/mctl-telegram/commit/f6b77bc829d1a643d99cd4665b565d256162bd82)), closes [#601](https://github.com/mctlhq/mctl-telegram/issues/601)

## [0.112.0](https://github.com/mctlhq/mctl-telegram/compare/0.111.0...0.112.0) (2026-10-31)


### Features

* **agent:** run each account's assistant from the catalog ([03e50f1](https://github.com/mctlhq/mctl-telegram/commit/03e50f1e95578715db61a01532b6ce6e9297b6f2))
* **agent:** run each account's assistant from the catalog ([b5e5124](https://github.com/mctlhq/mctl-telegram/commit/b5e51248e63760c22899abf8f561f800ffc4c5af))


### Bug Fixes

* **agent:** neutralise owner-note brackets, keep empty claims for new accounts ([2b50077](https://github.com/mctlhq/mctl-telegram/commit/2b50077fbdab2c4c48bb5c861f017c8c94bf14ed))
* **agent:** never voice owner preferences in the first person ([c28ec05](https://github.com/mctlhq/mctl-telegram/commit/c28ec05cedec311530def3d5a5c0bb9d96da84ae))
* **agent:** never voice owner preferences in the first person ([aa17d9d](https://github.com/mctlhq/mctl-telegram/commit/aa17d9d58ba088b4346b698e10dfb9fb49320371)), closes [#998](https://github.com/mctlhq/mctl-telegram/issues/998)
* **assistants:** hold installs to runtime defaults and required wording ([e77f0c0](https://github.com/mctlhq/mctl-telegram/commit/e77f0c0b15f03c4deb82b48bad127a22c231b40f))
* **assistants:** validate disclosure overrides of omitted variables ([7b9eb49](https://github.com/mctlhq/mctl-telegram/commit/7b9eb49ce9edbcdc01c5310d6fabef42d40b2c29))
* **listener:** owner edit of an agent reply delivered as a new message ([08143d4](https://github.com/mctlhq/mctl-telegram/commit/08143d4f691c66cf0e03df9b8cdd03058798bd44))
* **listener:** owner edit of an agent reply delivered as a new message ([d25e36c](https://github.com/mctlhq/mctl-telegram/commit/d25e36cc73fb14e4d420f9b37a1f829c7d928d8a))

## [0.111.0](https://github.com/mctlhq/mctl-telegram/compare/0.110.0...0.111.0) (2026-10-31)


### Features

* **agent-worker:** self-update the Mac worker from tg-preview's commit ([a89c0ef](https://github.com/mctlhq/mctl-telegram/commit/a89c0efe49cd83fd190b6a0c9e14560e601378ca))
* **agent-worker:** self-update the Mac worker from tg-preview's commit ([d87a532](https://github.com/mctlhq/mctl-telegram/commit/d87a53206090599af0221d364ebb6584058b88ef))


### Bug Fixes

* **agent-worker:** bound the readiness probe and own the lock strictly ([9dd0de4](https://github.com/mctlhq/mctl-telegram/commit/9dd0de40ddd0cdeca4ee8b0f132bb2865e146c72))
* **agent-worker:** fail on a failed install and respect a fresh lock ([1f34990](https://github.com/mctlhq/mctl-telegram/commit/1f34990af99ddf4c72b70757036630ef46498407))
* **agent-worker:** verify the new worker process and survive stale state ([4681215](https://github.com/mctlhq/mctl-telegram/commit/4681215432601540bc7036d74e91160034df71d1))
* **agent:** do not let the pending-delete sweep block deletes ([3b3d871](https://github.com/mctlhq/mctl-telegram/commit/3b3d8710901bbeba57b4331ba554f48d5dda1b8b))
* **agent:** give an edit job the rest of its unsent turn ([e4918a3](https://github.com/mctlhq/mctl-telegram/commit/e4918a33f54653322b91b61a813867aad29391d8))
* **agent:** keep a delete that arrives before its message ([3cca3fa](https://github.com/mctlhq/mctl-telegram/commit/3cca3fae7dfa1b2de044d5f2026207704a5e651c))
* **agent:** keep a delete that arrives before its message ([3c2cf5c](https://github.com/mctlhq/mctl-telegram/commit/3c2cf5ca084e214959ad01d0e5d37153160d2686)), closes [#985](https://github.com/mctlhq/mctl-telegram/issues/985) [#949](https://github.com/mctlhq/mctl-telegram/issues/949)
* **agent:** owner edit takeover, pause alert copy, sender-word disclosure ([68d6e7b](https://github.com/mctlhq/mctl-telegram/commit/68d6e7b89a118035610c6987d2a88e75e75321fc))
* **agent:** owner edit takeover, pause alert copy, sender-word disclosure ([f53458d](https://github.com/mctlhq/mctl-telegram/commit/f53458dcf28b9d46787d1c9c2e6b410da0e75550))
* **agent:** owner notice wording (pronouns, hold reason) and delete-log noise ([7f93ae1](https://github.com/mctlhq/mctl-telegram/commit/7f93ae1d50bb2c4d3f76f754f624316f08c11dd3))
* **agent:** say why a draft awaits approval ([1d21391](https://github.com/mctlhq/mctl-telegram/commit/1d21391df5415fe2ad523f75b4c20b7fb7b4ec1f)), closes [#989](https://github.com/mctlhq/mctl-telegram/issues/989)
* **agent:** stop owner summaries assuming the sender's pronouns ([97a7287](https://github.com/mctlhq/mctl-telegram/commit/97a7287e7c9a699977e3202278215b0d1065ae85)), closes [#988](https://github.com/mctlhq/mctl-telegram/issues/988)
* **agent:** sweep and log kept deletes once per update ([92dd6ac](https://github.com/mctlhq/mctl-telegram/commit/92dd6ac2c8724e35cfb5b1a72bde25dfc2fadd0d)), closes [#985](https://github.com/mctlhq/mctl-telegram/issues/985)
* **listener:** ignore hidden outgoing edits after [#993](https://github.com/mctlhq/mctl-telegram/issues/993) ([eb8c0d4](https://github.com/mctlhq/mctl-telegram/commit/eb8c0d42df1e1b19d3adfc975f99ba797f90a9c5))
* **telegram:** re-join the dialogs fetch after a leader cancel ([1155ba7](https://github.com/mctlhq/mctl-telegram/commit/1155ba71648a5f2b2f7a57d5a056cb4276f015df)), closes [#995](https://github.com/mctlhq/mctl-telegram/issues/995)


### Performance Improvements

* **telegram:** share one getDialogs snapshot per account in get_messages ([6798290](https://github.com/mctlhq/mctl-telegram/commit/67982904472814fa4bc17f5e287fd2d6cb6f60e2))
* **telegram:** share one getDialogs snapshot per account in get_messages ([e51d2cc](https://github.com/mctlhq/mctl-telegram/commit/e51d2ccd360255ad1e9ba77f25d6cf455d02e0f9)), closes [#995](https://github.com/mctlhq/mctl-telegram/issues/995)

## [0.110.0](https://github.com/mctlhq/mctl-telegram/compare/0.109.2...0.110.0) (2026-10-30)


### Features

* **telegram:** log and measure every FLOOD_WAIT by TL method ([06582b8](https://github.com/mctlhq/mctl-telegram/commit/06582b8cefe6e6bf4875e17f8c39dea4655b5850))
* **telegram:** log and measure every FLOOD_WAIT by TL method ([57a7b15](https://github.com/mctlhq/mctl-telegram/commit/57a7b150c6082d9f6de0ff568feac684acd62a46))

## [0.109.2](https://github.com/mctlhq/mctl-telegram/compare/0.109.1...0.109.2) (2026-10-30)


### Bug Fixes

* **policy:** name the matched intent in the guarded allow reason ([331d290](https://github.com/mctlhq/mctl-telegram/commit/331d2900cf801ae33f51d9675c7e3505fa745899))

## [0.109.1](https://github.com/mctlhq/mctl-telegram/compare/0.109.0...0.109.1) (2026-10-30)


### Bug Fixes

* **agent:** keep several leads per conversation with explicit lead_id ([dfb7406](https://github.com/mctlhq/mctl-telegram/commit/dfb7406df27e50293f02af5022d4a31ada92e2db))
* **agent:** stop inviting owner replies and promising follow-ups ([136784b](https://github.com/mctlhq/mctl-telegram/commit/136784b93c4b59808909c96a22cf26c1f7570ba1))
* **agent:** stop inviting owner replies and promising follow-ups ([7768c4e](https://github.com/mctlhq/mctl-telegram/commit/7768c4ea07711a798c0d83dd96b9a4869c3a1183)), closes [#952](https://github.com/mctlhq/mctl-telegram/issues/952)
* **slo:** keep no-session and canary calls out of the SLIs ([674c628](https://github.com/mctlhq/mctl-telegram/commit/674c6280f6a6c1e97acb2550127930e133f3f4b8))
* **slo:** keep no-session and canary calls out of the SLIs ([d3d9630](https://github.com/mctlhq/mctl-telegram/commit/d3d9630756003221fd1737a87ff618ecfdf24561)), closes [#974](https://github.com/mctlhq/mctl-telegram/issues/974)

## [0.109.0](https://github.com/mctlhq/mctl-telegram/compare/0.108.0...0.109.0) (2026-10-30)


### Features

* **metrics:** count callback rejections, bare-origin MCP and login starts ([bafe703](https://github.com/mctlhq/mctl-telegram/commit/bafe7039eb70555610dd430ea7ee68635231d9ed))
* **metrics:** count callback rejections, bare-origin MCP and login starts ([b1ae64c](https://github.com/mctlhq/mctl-telegram/commit/b1ae64c3bade66d1bc71c5f4087aa0581e4b07e0)), closes [#960](https://github.com/mctlhq/mctl-telegram/issues/960)


### Bug Fixes

* **agent:** drop hidden edits so live locations do not flood jobs ([ac179a5](https://github.com/mctlhq/mctl-telegram/commit/ac179a5a72f0f981a57d85011807731e6c09950a))
* **agent:** record inbound media so the agent sees attachments ([05636bc](https://github.com/mctlhq/mctl-telegram/commit/05636bc611ca30b91b41842d1bb350dc1b826169))
* **agent:** record inbound media so the agent sees attachments ([dc77557](https://github.com/mctlhq/mctl-telegram/commit/dc775572e654579ee71eefac3030fb301e94530e)), closes [#948](https://github.com/mctlhq/mctl-telegram/issues/948)
* **metrics:** prime mctl_login_flow_total for every method and result ([cef0f2c](https://github.com/mctlhq/mctl-telegram/commit/cef0f2c5c5e4782b43b4f8012d56e83bfe112c5b)), closes [#960](https://github.com/mctlhq/mctl-telegram/issues/960)

## [0.108.0](https://github.com/mctlhq/mctl-telegram/compare/0.107.0...0.108.0) (2026-10-30)


### Features

* guard the monitoring canary account against accidental disconnect ([54eeab2](https://github.com/mctlhq/mctl-telegram/commit/54eeab2a89f53babb3d341db2f865d691d01fdaa))
* guard the monitoring canary account against accidental disconnect ([97a2ab1](https://github.com/mctlhq/mctl-telegram/commit/97a2ab1d237efad16456ddc8f7fde4485d00870b)), closes [#961](https://github.com/mctlhq/mctl-telegram/issues/961)


### Bug Fixes

* **agent:** withdraw drafts whose source message was edited or deleted ([ed80273](https://github.com/mctlhq/mctl-telegram/commit/ed802738de224e322cd9e835e86275a1b2a96daa))

## [0.107.0](https://github.com/mctlhq/mctl-telegram/compare/0.106.0...0.107.0) (2026-10-30)


### Features

* **canary:** probe the connector login path up to Telegram ([2ed91e9](https://github.com/mctlhq/mctl-telegram/commit/2ed91e9770dad74ef0806e95268782980ed3a8e0))
* **oauth:** count grants that never reach a successful MCP call ([4aab5e9](https://github.com/mctlhq/mctl-telegram/commit/4aab5e9362bc8cd11e383ed52ff520f18c0de054))
* **oauth:** count grants that never reach a successful MCP call ([740bb1f](https://github.com/mctlhq/mctl-telegram/commit/740bb1f1bc0c858ce8b1e123d6684144603a145f)), closes [#960](https://github.com/mctlhq/mctl-telegram/issues/960)


### Bug Fixes

* **canary:** give each connector UA its own timeout ([220ae60](https://github.com/mctlhq/mctl-telegram/commit/220ae60d8a8af48433b83a9e84aa0492965644c5))
* **canary:** publish every login-path step on every run ([32362dc](https://github.com/mctlhq/mctl-telegram/commit/32362dc1de71c570f9f36ee8e82ba68efeac3cfe))
* **connectfunnel:** bound store calls and count only good tool results ([0195cff](https://github.com/mctlhq/mctl-telegram/commit/0195cff82d158edfaa42e662ac3611dbe7ca971f)), closes [#960](https://github.com/mctlhq/mctl-telegram/issues/960)

## [0.106.0](https://github.com/mctlhq/mctl-telegram/compare/0.105.0...0.106.0) (2026-10-30)


### Features

* **agent:** gate owner-profile disclosure on owner engagement ([fc27825](https://github.com/mctlhq/mctl-telegram/commit/fc278251ea9b4066a3c382aaa42b4093b29b3b9b))
* **agent:** gate owner-profile disclosure on owner engagement ([2e4b8a7](https://github.com/mctlhq/mctl-telegram/commit/2e4b8a7174182d1dd5e080687bd6be87885aa0dd)), closes [#953](https://github.com/mctlhq/mctl-telegram/issues/953)


### Bug Fixes

* **agent:** count owner engagement from the message send time ([69f594e](https://github.com/mctlhq/mctl-telegram/commit/69f594ef4e077a953578a34d053d7af1b5a17a39))
* **agent:** separate manipulation from security alerts in the prompt ([fe33aa4](https://github.com/mctlhq/mctl-telegram/commit/fe33aa41a40c1e0ee3097faffd656d8bb6bfe366))
* **agent:** separate manipulation from security alerts in the prompt ([c535b62](https://github.com/mctlhq/mctl-telegram/commit/c535b62c2c7885e1800b6fd3ca58a90140364077)), closes [#953](https://github.com/mctlhq/mctl-telegram/issues/953)
* **web:** serve MCP on the bare origin as well as /mcp ([f0ae169](https://github.com/mctlhq/mctl-telegram/commit/f0ae169ff327c3daf7ac43e420ec429573de4ec8))
* **web:** serve MCP on the bare origin as well as /mcp ([1441e08](https://github.com/mctlhq/mctl-telegram/commit/1441e08673edfed68a5d748bac30297917feefdf))

## [0.105.0](https://github.com/mctlhq/mctl-telegram/compare/0.104.1...0.105.0) (2026-10-29)


### Features

* **agent:** let the account owner opt out of the AI disclosure line ([00a9613](https://github.com/mctlhq/mctl-telegram/commit/00a9613a6ee4fd1a7abb603dee1159d65fb2526a))
* **agent:** let the account owner opt out of the AI disclosure line ([5e922c8](https://github.com/mctlhq/mctl-telegram/commit/5e922c82d002203e10d88a027dbac5e2e991298a))


### Bug Fixes

* **agent:** deny a draft that is only the stripped disclosure line ([55c85e4](https://github.com/mctlhq/mctl-telegram/commit/55c85e4658207551f3b4a8c179b3cb9ef73ac336))

## [0.104.1](https://github.com/mctlhq/mctl-telegram/compare/0.104.0...0.104.1) (2026-10-28)


### Reverts

* drop the Telegram app link experiment ([ce02e9b](https://github.com/mctlhq/mctl-telegram/commit/ce02e9bee30f0e63ed090744d9dad16e59138a0f))
* drop the Telegram app link experiment ([99094d7](https://github.com/mctlhq/mctl-telegram/commit/99094d7396b122e25a87c9319c44d557105b8562))

## [0.104.0](https://github.com/mctlhq/mctl-telegram/compare/0.103.0...0.104.0) (2026-10-28)


### Features

* **connect:** tell users to turn on Allow messages at sign-in ([beee770](https://github.com/mctlhq/mctl-telegram/commit/beee770425fcd3dd8b1560da600d1d8c63609f15))
* **connect:** tell users to turn on Allow messages at sign-in ([8890212](https://github.com/mctlhq/mctl-telegram/commit/88902124945617ecbdff83bf2e178e39b01b4677)), closes [#922](https://github.com/mctlhq/mctl-telegram/issues/922)
* **oauth:** experiment with a Telegram app link for phones ([507ed98](https://github.com/mctlhq/mctl-telegram/commit/507ed9844e0d48e3e0de51805d77cf57e3a82182))
* **oauth:** experiment with a Telegram app link for phones ([6e9d45c](https://github.com/mctlhq/mctl-telegram/commit/6e9d45c2be2b7b232edfaa879e934f1459e2b87c))
* **oauth:** offer the QR code on the login code step ([20b53eb](https://github.com/mctlhq/mctl-telegram/commit/20b53ebfc2c64874d0721e96cde4df7b5811134a))
* **oauth:** offer the QR code on the login code step ([33a3e8f](https://github.com/mctlhq/mctl-telegram/commit/33a3e8fb33c321ff6752aa5fa5923f89369794f0)), closes [#901](https://github.com/mctlhq/mctl-telegram/issues/901)

## [0.103.0](https://github.com/mctlhq/mctl-telegram/compare/0.102.0...0.103.0) (2026-10-28)


### Features

* **connect:** add a Copy MCP URL button to the done page ([043a9a7](https://github.com/mctlhq/mctl-telegram/commit/043a9a74d0a4028085e7edb002da854b32fe1e2f))
* **connect:** add a Copy MCP URL button to the done page ([cd69573](https://github.com/mctlhq/mctl-telegram/commit/cd6957359a1f8753e84d1ff5741f71d90d27e83e))
* **oauth:** lead the phone step with QR sign-in on desktop ([cdec8ea](https://github.com/mctlhq/mctl-telegram/commit/cdec8ea40df70996112cf5fe4a0b058fa21404b0))
* **oauth:** lead the phone step with QR sign-in on desktop ([7231778](https://github.com/mctlhq/mctl-telegram/commit/7231778430a89ef69732f32e2ccaf447f3897c86)), closes [#901](https://github.com/mctlhq/mctl-telegram/issues/901)
* **oauth:** show a connecting state after the QR code is scanned ([b1c7b4e](https://github.com/mctlhq/mctl-telegram/commit/b1c7b4e49a0af9b64fc85b1a3a672dee8a4b7257))
* **oauth:** show a connecting state after the QR code is scanned ([60467ac](https://github.com/mctlhq/mctl-telegram/commit/60467acc3578fbe2d972858f2a7b04b7810be161)), closes [#931](https://github.com/mctlhq/mctl-telegram/issues/931)
* **oidc:** observe bot reach with getChat after sign-in ([5900997](https://github.com/mctlhq/mctl-telegram/commit/5900997d3000b1e83a974aa42bc4bda4bfce59fe))
* **oidc:** observe bot reach with getChat after sign-in ([a6f1ce1](https://github.com/mctlhq/mctl-telegram/commit/a6f1ce136889eb0dec454bffc7f5ec457dd8f722)), closes [#930](https://github.com/mctlhq/mctl-telegram/issues/930)


### Bug Fixes

* **connect:** fall back when clipboard.writeText is missing ([9ceaa17](https://github.com/mctlhq/mctl-telegram/commit/9ceaa1703b0a593fb228bf7d8f065df2e8c413fe))
* **connect:** keep the copy button label stable on repeated clicks ([8738f4e](https://github.com/mctlhq/mctl-telegram/commit/8738f4e80f492406cdede243ddb649c3613d134a))
* **oauth:** keep send opt-in with QR in one phone-step form ([c94bfe1](https://github.com/mctlhq/mctl-telegram/commit/c94bfe186e5b0b3a1105ae589fa5803b5114c6e3)), closes [#901](https://github.com/mctlhq/mctl-telegram/issues/901)
* **oauth:** no stall timer once the QR 2FA prompt is up ([cc43853](https://github.com/mctlhq/mctl-telegram/commit/cc4385336727719f28168e921ca0b68e70125657)), closes [#931](https://github.com/mctlhq/mctl-telegram/issues/931)
* **oauth:** QR button is below the why-phone note ([7034bf7](https://github.com/mctlhq/mctl-telegram/commit/7034bf7fc8383273de8ddeeabd744cd1919554f7)), closes [#901](https://github.com/mctlhq/mctl-telegram/issues/901)
* **oidc:** record the probe result outside the probe deadline ([3aedcb6](https://github.com/mctlhq/mctl-telegram/commit/3aedcb6eb71b7272993cb70dac25bb4e9ea15a06))
* **oidc:** treat a scope without bot_access as unknown ([229f30a](https://github.com/mctlhq/mctl-telegram/commit/229f30afd5c164910c1439b1d8c1cb32c17a34c5))
* **oidc:** treat a scope without bot_access as unknown ([85b3256](https://github.com/mctlhq/mctl-telegram/commit/85b3256b07d23e79020708ea63a6f179b03bfd77)), closes [#930](https://github.com/mctlhq/mctl-telegram/issues/930)

## [0.102.0](https://github.com/mctlhq/mctl-telegram/compare/0.101.0...0.102.0) (2026-10-28)


### Features

* **agents:** issue-922-request-telegram-bot-access-at-telegram ([8e4b890](https://github.com/mctlhq/mctl-telegram/commit/8e4b890e38b4af9e1e0ec3dcfe09846759a95a2c))

## [0.101.0](https://github.com/mctlhq/mctl-telegram/compare/0.100.1...0.101.0) (2026-10-28)


### Features

* add spike issue form with intake labels ([5f25a98](https://github.com/mctlhq/mctl-telegram/commit/5f25a98746823d0c7b842550fc5429b070edffd2))
* add spike issue form with intake labels ([9a048c5](https://github.com/mctlhq/mctl-telegram/commit/9a048c5e9b48493a6cf3e23b1221efbaf70b082c))


### Bug Fixes

* **oauth:** log out the key a re-login supersedes ([fbc8f27](https://github.com/mctlhq/mctl-telegram/commit/fbc8f27b7e3aea1da6e7b7e86f66918890efd3b8))
* **telegram:** keep the existing session on a wrong-account re-login ([6b2a827](https://github.com/mctlhq/mctl-telegram/commit/6b2a82794b933c2dbd8fd933a5dffd5113b806a6))
* **telegram:** keep the existing session on a wrong-account re-login ([8fdedec](https://github.com/mctlhq/mctl-telegram/commit/8fdedecb106ce3f078f513bca701da46d603f076)), closes [#913](https://github.com/mctlhq/mctl-telegram/issues/913)
* **telegram:** revoke only the row a rejected client loaded ([c84c4ab](https://github.com/mctlhq/mctl-telegram/commit/c84c4ab6848c7f97015db9cb3790a8fdf22d64a8))

## [0.100.1](https://github.com/mctlhq/mctl-telegram/compare/0.100.0...0.100.1) (2026-10-28)


### Bug Fixes

* **telegram:** keep the scan signal and log out every unsaved QR auth ([ef845de](https://github.com/mctlhq/mctl-telegram/commit/ef845de0ee4e0dce3a73eece8d20433e2c89bd99)), closes [#919](https://github.com/mctlhq/mctl-telegram/issues/919)
* **telegram:** log out a QR authorization whose flow was cancelled ([01af7bf](https://github.com/mctlhq/mctl-telegram/commit/01af7bf6069c36feab729fdbf18e545550a8092a))
* **telegram:** log out a QR authorization whose flow was cancelled ([56e6b08](https://github.com/mctlhq/mctl-telegram/commit/56e6b082d7b6cc09db928d2b8019ff4a67d6e877)), closes [#919](https://github.com/mctlhq/mctl-telegram/issues/919)

## [0.100.0](https://github.com/mctlhq/mctl-telegram/compare/0.99.0...0.100.0) (2026-10-28)


### Features

* **oauth:** web QR login behind ENABLE_ACCESS_QR_ENABLED ([38d9dc5](https://github.com/mctlhq/mctl-telegram/commit/38d9dc5bde35278eacdc3a1b78fec51c2e25836c))
* **sponsored:** de-dup view reports, cap ad fetches per call ([7c029ea](https://github.com/mctlhq/mctl-telegram/commit/7c029eaf613b8f00c3f1cb9de2f26741ba404438))


### Bug Fixes

* **oauth:** keep the QR wait inside the session; pin the accept hook ([4c06904](https://github.com/mctlhq/mctl-telegram/commit/4c069044f434b85201b7295a8e616bd6b5040116))
* **sponsored:** release only the caller's own view claim ([5886fc8](https://github.com/mctlhq/mctl-telegram/commit/5886fc8ed2af6a15239c19ec8eb3ada2b4b2974c)), closes [#906](https://github.com/mctlhq/mctl-telegram/issues/906)
* **telegram:** write the QR session only after a completed sign-in ([f9688ef](https://github.com/mctlhq/mctl-telegram/commit/f9688ef5563580f32f4b1a681ccd5006dea1536a))

## [0.99.0](https://github.com/mctlhq/mctl-telegram/compare/0.98.2...0.99.0) (2026-10-28)


### Features

* **agents:** issue-902-reduce-one-day-drop-off-phone-step-chann ([33c8588](https://github.com/mctlhq/mctl-telegram/commit/33c8588c253ec623523805e14afa88d55d441b44))
* **agents:** issue-902-reduce-one-day-drop-off-phone-step-chann ([850d920](https://github.com/mctlhq/mctl-telegram/commit/850d920b5517ed85e5cb04245631a958ffb379a5))

## [0.98.2](https://github.com/mctlhq/mctl-telegram/compare/0.98.1...0.98.2) (2026-10-28)


### Bug Fixes

* **login:** neutral wording when the sign-in fails for another reason ([ee09b78](https://github.com/mctlhq/mctl-telegram/commit/ee09b784fa1f1667ac1fa730d3cd20256221426a))
* **login:** neutral wording when the sign-in fails for another reason ([cc44e9d](https://github.com/mctlhq/mctl-telegram/commit/cc44e9df55edce0526fcbc5d66ebeffdebe35362)), closes [#909](https://github.com/mctlhq/mctl-telegram/issues/909)

## [0.98.1](https://github.com/mctlhq/mctl-telegram/compare/0.98.0...0.98.1) (2026-10-28)


### Bug Fixes

* address review findings ([378ac2c](https://github.com/mctlhq/mctl-telegram/commit/378ac2cbe71e5764941df3df5037f0793ec5af0f))
* **login:** follow an AUTH_RESTART from the 2FA step to the code screen ([28d4691](https://github.com/mctlhq/mctl-telegram/commit/28d469100db0e1193dcdc5ea078764e16bc45e7b))
* **login:** forgive typos in the login code and 2FA password ([10cd100](https://github.com/mctlhq/mctl-telegram/commit/10cd1001921edc8ac482b2b5898024fe1d1dc6d4))
* **login:** forgive typos in the login code and 2FA password ([4210344](https://github.com/mctlhq/mctl-telegram/commit/4210344425a6bfd043bdee436fc34140f3d2aa81)), closes [#900](https://github.com/mctlhq/mctl-telegram/issues/900)

## [0.98.0](https://github.com/mctlhq/mctl-telegram/compare/0.97.1...0.98.0) (2026-10-28)


### Features

* return broadcast channel posts with sponsored messages ([20d33da](https://github.com/mctlhq/mctl-telegram/commit/20d33da83ef7504a78d53bdd0769d787fb874871))
* return broadcast channel posts with sponsored messages ([f744ee5](https://github.com/mctlhq/mctl-telegram/commit/f744ee5c1be81dbeb6eb848209d6a790fac1a7be)), closes [#851](https://github.com/mctlhq/mctl-telegram/issues/851)


### Bug Fixes

* cite 0.97.1 in the product update, tidy two review notes ([8fee83c](https://github.com/mctlhq/mctl-telegram/commit/8fee83c2fb69dfacdb54aa193cbe55a519a4ce59))

## [0.97.1](https://github.com/mctlhq/mctl-telegram/compare/0.97.0...0.97.1) (2026-10-28)


### Bug Fixes

* **login:** log out a mismatched account before refusing it ([b17b0d6](https://github.com/mctlhq/mctl-telegram/commit/b17b0d66a215a00a253512115d13fbfb2f9af140))
* **login:** log out a mismatched account before refusing it ([172c7c0](https://github.com/mctlhq/mctl-telegram/commit/172c7c0b75bdfe4304ad46d9fdfa97fe82f4fee5)), closes [#899](https://github.com/mctlhq/mctl-telegram/issues/899)

## [0.97.0](https://github.com/mctlhq/mctl-telegram/compare/0.96.0...0.97.0) (2026-10-28)


### Features

* **login:** ask for the 2FA password after a QR login ([6639cd3](https://github.com/mctlhq/mctl-telegram/commit/6639cd3635e37402cee347fe7ade7e4ba46754bf))


### Bug Fixes

* **telegram:** record why Telegram killed a session, stop junk auth keys ([944fc4a](https://github.com/mctlhq/mctl-telegram/commit/944fc4a4066d98d2d5e3ae766ecb09d9178f4f78))
* **telegram:** record why Telegram killed a session, stop junk auth keys ([6cc0f97](https://github.com/mctlhq/mctl-telegram/commit/6cc0f978cfa526e751521b594319c18d54fa1844))
* **telegram:** stop polling a dead session and keep one device identity ([ebb0e29](https://github.com/mctlhq/mctl-telegram/commit/ebb0e29e16394b67d04423ad92f931b62073ada3))
* **telegram:** stop polling a dead session and keep one device identity ([63b55f4](https://github.com/mctlhq/mctl-telegram/commit/63b55f424107e658df5006b18843dddd488c2efc))

## [0.96.0](https://github.com/mctlhq/mctl-telegram/compare/0.95.1...0.96.0) (2026-10-27)


### Features

* **login:** log how Telegram delivered the login code ([acfadfe](https://github.com/mctlhq/mctl-telegram/commit/acfadfe326b5cefec07698913001fc131de8776c))
* **login:** log how Telegram delivered the login code ([c62c089](https://github.com/mctlhq/mctl-telegram/commit/c62c08962e5a0c8ddc04b36d264262f54e116982))

## [0.95.1](https://github.com/mctlhq/mctl-telegram/compare/0.95.0...0.95.1) (2026-10-27)


### Bug Fixes

* **agent:** log a hand-off after a completed job at debug, not error ([b34f610](https://github.com/mctlhq/mctl-telegram/commit/b34f6103b5f08024bfcebbe7a3bfd7e632dc7a0f))
* **agent:** log a hand-off after a completed job at debug, not error ([4b93a42](https://github.com/mctlhq/mctl-telegram/commit/4b93a42ae0fd4fc2e4a1d1b88f504ec2f9f53134)), closes [#886](https://github.com/mctlhq/mctl-telegram/issues/886)

## [0.95.0](https://github.com/mctlhq/mctl-telegram/compare/0.94.0...0.95.0) (2026-10-27)


### Features

* **agent:** coalesce jobs that queued behind a processing turn ([80c2bb5](https://github.com/mctlhq/mctl-telegram/commit/80c2bb58ed9a8bfc0261591af0851fdfb39eaa25))
* **agent:** coalesce jobs that queued behind a processing turn ([69d4ec2](https://github.com/mctlhq/mctl-telegram/commit/69d4ec25776434010d5d58c28974e29bfaeffc84)), closes [#885](https://github.com/mctlhq/mctl-telegram/issues/885)
* **agents:** issue-881-docs-platform-compatibility-matrix-and-o ([a399f1a](https://github.com/mctlhq/mctl-telegram/commit/a399f1aa63c519ec0555b43b2c57f59b49a2d1b8))


### Bug Fixes

* **agent:** count a backlog head that arrived before the blocking turn ([ac9733f](https://github.com/mctlhq/mctl-telegram/commit/ac9733f90b99c10e3560a15ec5c7ba955ab13bb2))

## [0.94.0](https://github.com/mctlhq/mctl-telegram/compare/0.93.0...0.94.0) (2026-10-24)


### Features

* **agents:** issue-865-ui-tidy-two-p3s-from-860-site-css-header ([57f3a61](https://github.com/mctlhq/mctl-telegram/commit/57f3a61ae1e9b9b36a441c7bae19f97cb3599885))

## [0.93.0](https://github.com/mctlhq/mctl-telegram/compare/0.92.2...0.93.0) (2026-10-23)


### Features

* **agents:** issue-872-feat-agent-760-slice-2-live-coalescing-b ([0503a6d](https://github.com/mctlhq/mctl-telegram/commit/0503a6de26d13875bfd51b4fc4fd6c0daae0732d))
* **agents:** issue-872-feat-agent-760-slice-2-live-coalescing-b ([e981f24](https://github.com/mctlhq/mctl-telegram/commit/e981f24d3194ecd7b2d962aeabd20a2695b229d8))


### Bug Fixes

* **agents:** address P1/P2 codex findings on issue-872-feat-agent-760-slice-2-live-coalescing-b ([de15565](https://github.com/mctlhq/mctl-telegram/commit/de15565c0f2454bb3aaa3000219edfb509da19f0))
* **agents:** route only claimable jobs as unclaimed, close test gaps ([be51234](https://github.com/mctlhq/mctl-telegram/commit/be5123410b012bba231d662cd9dcd9420b80d5c6))

## [0.92.2](https://github.com/mctlhq/mctl-telegram/compare/0.92.1...0.92.2) (2026-10-23)


### Bug Fixes

* **web:** update the Claude and ChatGPT connector steps ([214b3bf](https://github.com/mctlhq/mctl-telegram/commit/214b3bf69eabfc4d2c146512ec4373eb5cc6b097))

## [0.92.1](https://github.com/mctlhq/mctl-telegram/compare/0.92.0...0.92.1) (2026-10-23)


### Bug Fixes

* **web:** rebrand the share card as MCTL Assistant ([da19f07](https://github.com/mctlhq/mctl-telegram/commit/da19f0759f405c07c841bc5dcaf27e7a92367bf7))
* **web:** rebrand the share card as MCTL Assistant ([4d8fe98](https://github.com/mctlhq/mctl-telegram/commit/4d8fe98069728c577331ed64fa9ecce1b2e242bc))

## [0.92.0](https://github.com/mctlhq/mctl-telegram/compare/0.91.0...0.92.0) (2026-10-23)


### Features

* add a guarded TG_TEST_DC mode for Telegram's test DCs ([9b2b051](https://github.com/mctlhq/mctl-telegram/commit/9b2b051408c9ba0e574940c035bd90b191b3dbd6))
* name the product MCTL Assistant ([3f83cad](https://github.com/mctlhq/mctl-telegram/commit/3f83cadcf1d3bb01183ec540a71a445180ae576e))
* stop returning broadcast channel content to the AI ([458bea1](https://github.com/mctlhq/mctl-telegram/commit/458bea129d8d4b7ed4d848bb20797bb5cd09e8b2))


### Bug Fixes

* guard cmd/login's TG_TEST_DC and share one parser ([2a3af3e](https://github.com/mctlhq/mctl-telegram/commit/2a3af3e0a12495c4519ce2dce8c0d80407a12777)), closes [#854](https://github.com/mctlhq/mctl-telegram/issues/854)

## [0.91.0](https://github.com/mctlhq/mctl-telegram/compare/0.90.1...0.91.0) (2026-10-23)


### Features

* **agents:** issue-858-spike-runtime-mctl-agents-760-slice-1-co ([661eb6e](https://github.com/mctlhq/mctl-telegram/commit/661eb6e11cf4a8e5ce048dd2bc816a19688ecd3c))
* **ui:** adopt the shared public-site layout from mctl-design 0.15.0 ([e6b401e](https://github.com/mctlhq/mctl-telegram/commit/e6b401ec4722338934bfe21a02a769f27ddf5769))

## [0.90.1](https://github.com/mctlhq/mctl-telegram/compare/0.90.0...0.90.1) (2026-10-23)


### Bug Fixes

* **oauth:** log a flow that expired while queued as WARN, not ERROR ([0c1e0ec](https://github.com/mctlhq/mctl-telegram/commit/0c1e0ece03a5b3f000b5090dcb89718e229acb29))
* **oauth:** supersede a parked enable_access flow across sessions ([f78c3fa](https://github.com/mctlhq/mctl-telegram/commit/f78c3fae2dc65d3f202faef90b817c71e66c3af1))

## [0.90.0](https://github.com/mctlhq/mctl-telegram/compare/0.89.0...0.90.0) (2026-10-23)


### Features

* **agents:** issue-716-refactor-db-replace-logtoolcall-s-positi ([4f52714](https://github.com/mctlhq/mctl-telegram/commit/4f52714d910e4eafcb5e5b582dd76f4ac8c302e4))
* explain frozen accounts and warn about account risk ([f0927b3](https://github.com/mctlhq/mctl-telegram/commit/f0927b339ca874cf70f2ca029caa3a13e217ba70))
* explain frozen accounts and warn about account risk ([f0158b4](https://github.com/mctlhq/mctl-telegram/commit/f0158b4cdefa246ae29f1191ba597cb7ac2017ea)), closes [#853](https://github.com/mctlhq/mctl-telegram/issues/853)


### Bug Fixes

* audit hold refusals as Telegram's, pause pins, count frozen as refusal ([b03c276](https://github.com/mctlhq/mctl-telegram/commit/b03c27618a784d49e0f91316980ed721ac2eeee1)), closes [#853](https://github.com/mctlhq/mctl-telegram/issues/853)
* give pin_message the full PEER_FLOOD pause guidance ([aa539a0](https://github.com/mctlhq/mctl-telegram/commit/aa539a030dff6702aa30ec4933506d1ed3408709)), closes [#849](https://github.com/mctlhq/mctl-telegram/issues/849)
* match wrapped hold refusals, round the executor's wait up ([a11f2cf](https://github.com/mctlhq/mctl-telegram/commit/a11f2cf96285f933fa7d0534b0a3363a79e6710e)), closes [#849](https://github.com/mctlhq/mctl-telegram/issues/849)
* **mcp:** key per-peer limits on the recipient, split cleanup budget ([d18d159](https://github.com/mctlhq/mctl-telegram/commit/d18d1599aaeaddee591ea691d9baf0c708ecac6b))
* **mcp:** key per-peer limits on the recipient, split cleanup budget ([bd7e476](https://github.com/mctlhq/mctl-telegram/commit/bd7e476ff15f3edea7355e1c025c7b2453263d3c)), closes [#846](https://github.com/mctlhq/mctl-telegram/issues/846)
* stop retrying PEER_FLOOD and pause the account's writes ([459ab59](https://github.com/mctlhq/mctl-telegram/commit/459ab5922311403492691bdc1dbf3d71b656193e))
* stop retrying PEER_FLOOD and pause the account's writes ([7222a07](https://github.com/mctlhq/mctl-telegram/commit/7222a07afe5d9d3d631a891c2d25ab490a1f9b78)), closes [#849](https://github.com/mctlhq/mctl-telegram/issues/849)
* **ui:** align the topbar brand with mctl.ai and docs.mctl.ai ([095f35a](https://github.com/mctlhq/mctl-telegram/commit/095f35af6903b987178235ea87fbd21b70e0997f))
* **ui:** align the topbar brand with mctl.ai and docs.mctl.ai ([a789806](https://github.com/mctlhq/mctl-telegram/commit/a789806a41adc115244fa88a9220b6c0c29bfc28))

## [0.89.0](https://github.com/mctlhq/mctl-telegram/compare/0.88.3...0.89.0) (2026-10-23)


### Features

* **web:** align public pages with the mctl-design 0.14 site shell ([203dc63](https://github.com/mctlhq/mctl-telegram/commit/203dc63b56a7c50775c514ad004cd25f28e5bed0))
* **web:** align public pages with the mctl-design 0.14 site shell ([801e3e3](https://github.com/mctlhq/mctl-telegram/commit/801e3e364f1f25863a2e464ef0bc8683718b92d9))
* **web:** put Claude first and refresh setup instructions on all pages ([e790ebf](https://github.com/mctlhq/mctl-telegram/commit/e790ebfeaefd60f281e233babbcafe630c28254f))
* **web:** put Claude first and refresh setup instructions on all pages ([94eafed](https://github.com/mctlhq/mctl-telegram/commit/94eafedec8265c8673fa0edc525ee0a251713e38))


### Bug Fixes

* **ui:** drop the desktop menu checkbox from the tab order ([97b834e](https://github.com/mctlhq/mctl-telegram/commit/97b834e042f6a3b0885a6d820b69d0c0a6fb5d4b))
* **ui:** keep ul.ctrl items inside a phone viewport ([527e6e9](https://github.com/mctlhq/mctl-telegram/commit/527e6e93f1ba603eab95e0899c425ea1a7620d17))
* **web:** address review on Claude-first pages ([181178c](https://github.com/mctlhq/mctl-telegram/commit/181178c7f0bab683f2ac11ab61d3e3d4fd4d2a27))
* **web:** label untested MCP clients and pin send-gate copy ([ef10f51](https://github.com/mctlhq/mctl-telegram/commit/ef10f51ffd711c7a6ddd5b60a82f8ba090d94d98))

## [0.88.3](https://github.com/mctlhq/mctl-telegram/compare/0.88.2...0.88.3) (2026-10-23)


### Bug Fixes

* **audit:** mask quoted peers that ScrubText missed ([6a8a73e](https://github.com/mctlhq/mctl-telegram/commit/6a8a73e4d86b7bdf87c36ec6c530a86323e57625))
* **audit:** mask quoted peers that ScrubText missed ([59102fb](https://github.com/mctlhq/mctl-telegram/commit/59102fb2206c920c2d58ac0888ab3e251848eb44))

## [0.88.2](https://github.com/mctlhq/mctl-telegram/compare/0.88.1...0.88.2) (2026-10-22)


### Bug Fixes

* **audit:** scrub peer identifiers in audit_logs.error ([b4049c0](https://github.com/mctlhq/mctl-telegram/commit/b4049c03d8d445f22a4857895820bf3b50769ff2))
* **audit:** scrub peer identifiers in audit_logs.error ([b9dc39f](https://github.com/mctlhq/mctl-telegram/commit/b9dc39ff273b6cdfaa0f353ce8f54a3158600a13))

## [0.88.1](https://github.com/mctlhq/mctl-telegram/compare/0.88.0...0.88.1) (2026-10-22)


### Miscellaneous Chores

* release 0.88.1 ([75020ba](https://github.com/mctlhq/mctl-telegram/commit/75020baacc79f0da21fa5be8df73bf3466495ef8))

## [0.88.0](https://github.com/mctlhq/mctl-telegram/compare/0.87.3...0.88.0) (2026-10-22)


### Features

* brand public pages and serverInfo as MCTL ([9b174b5](https://github.com/mctlhq/mctl-telegram/commit/9b174b5ef89b4a547512bd381b3f51b5543510ae))
* **mcp:** report serverInfo.name as MCTL ([baf80a5](https://github.com/mctlhq/mctl-telegram/commit/baf80a54eb9aef7f1e9120b07d786ce26be78135))
* **mcp:** reviewer write allowlist (DEMO_REVIEWER_WRITE_PEERS) ([b3a0c5f](https://github.com/mctlhq/mctl-telegram/commit/b3a0c5f02b109f3103ad783ef4160b71b5df72f3))
* **mcp:** reviewer write allowlist (DEMO_REVIEWER_WRITE_PEERS) ([ce6d9a2](https://github.com/mctlhq/mctl-telegram/commit/ce6d9a234f00e97b58bcfc8dd08c490137ad962e))
* **oauth:** return refused sign-ins to the client as access_denied ([c46aa69](https://github.com/mctlhq/mctl-telegram/commit/c46aa69de93bfe577d396da1b014522f690e7bfc))
* **oauth:** return refused sign-ins to the client as access_denied ([0e1581f](https://github.com/mctlhq/mctl-telegram/commit/0e1581f3d423efa2f002a8932914612325dee98b))
* **web:** brand public pages as MCTL ([a5b0fae](https://github.com/mctlhq/mctl-telegram/commit/a5b0faeae62cc55df27f538e8a45b02b2f6bc2fb))


### Bug Fixes

* **db:** lock users first on every SaveSession path ([acbf50b](https://github.com/mctlhq/mctl-telegram/commit/acbf50b43541e03d01344fd92629be51e31afe10))
* **db:** lock users first on every SaveSession path ([7e3653f](https://github.com/mctlhq/mctl-telegram/commit/7e3653fb9b56274973bae0a371556ecfbcfe3c28)), closes [#824](https://github.com/mctlhq/mctl-telegram/issues/824)
* **mcp:** refuse prepare_pin_message to the reviewer ([c4ccafd](https://github.com/mctlhq/mctl-telegram/commit/c4ccafd5829cc39fca6afdfe21e8a10765deb22a))
* **web:** finish MCTL branding on /demo, favicon and topbar ([457369b](https://github.com/mctlhq/mctl-telegram/commit/457369bb15e1a57a9064f552edac72297769df2f))
* **web:** rebrand page descriptions and pin page titles ([2d94d08](https://github.com/mctlhq/mctl-telegram/commit/2d94d08348c9214dd6125bbf146732aacfb71e27))

## [0.87.3](https://github.com/mctlhq/mctl-telegram/compare/0.87.2...0.87.3) (2026-10-22)


### Bug Fixes

* **db:** lock users row FOR NO KEY UPDATE in SaveSessionForSignIn ([49555cd](https://github.com/mctlhq/mctl-telegram/commit/49555cdd9e3dc7659893f4b34ae0106dc4df3266)), closes [#821](https://github.com/mctlhq/mctl-telegram/issues/821)
* **oauth:** drop a session whose login raced an account delete ([3e9ffac](https://github.com/mctlhq/mctl-telegram/commit/3e9fface89ea72ca4092c3cee6b3aa7f69ce0b47))
* **oauth:** drop a session whose login raced an account delete ([4167e68](https://github.com/mctlhq/mctl-telegram/commit/4167e689da8c915060b81fa79c673980c7d76445)), closes [#821](https://github.com/mctlhq/mctl-telegram/issues/821)

## [0.87.2](https://github.com/mctlhq/mctl-telegram/compare/0.87.1...0.87.2) (2026-10-22)


### Bug Fixes

* **oauth:** refuse a sign-in that raced an account delete ([19b65d2](https://github.com/mctlhq/mctl-telegram/commit/19b65d2a8d8b0d6a201cce8e53d358236f4e2593))
* **oauth:** refuse a sign-in that raced an account delete ([6808634](https://github.com/mctlhq/mctl-telegram/commit/68086349dd68bb5ad7cedb9f2939bc3074807aca)), closes [#817](https://github.com/mctlhq/mctl-telegram/issues/817)

## [0.87.1](https://github.com/mctlhq/mctl-telegram/compare/0.87.0...0.87.1) (2026-10-22)


### Bug Fixes

* **db:** clear refresh-token usernames on account delete ([207acd6](https://github.com/mctlhq/mctl-telegram/commit/207acd62f8f292f7e973a610a7f2c6270269d80c)), closes [#813](https://github.com/mctlhq/mctl-telegram/issues/813)
* **db:** clear the username on delete and stamp it with one clock ([1f9cd23](https://github.com/mctlhq/mctl-telegram/commit/1f9cd2300ca6bce6ac88d9c4a5efc2f01a0d881c))
* **db:** clear the username on delete and stamp it with one clock ([5b0d864](https://github.com/mctlhq/mctl-telegram/commit/5b0d8649f554d341a8337dd6f1dab21f93bfa1b3)), closes [#813](https://github.com/mctlhq/mctl-telegram/issues/813)

## [0.87.0](https://github.com/mctlhq/mctl-telegram/compare/0.86.2...0.87.0) (2026-10-22)


### Features

* **oauth:** bind tool profiles by redirect_uri ([4669217](https://github.com/mctlhq/mctl-telegram/commit/4669217c3ef9ce78ba91ee548c4f5b25d4bd6b93))
* **productupdate:** commit and gate a snapshot per tool profile ([cd66fa2](https://github.com/mctlhq/mctl-telegram/commit/cd66fa24a42e15cc9a9f19e4cb10e6e806fe141f))


### Bug Fixes

* **productupdates:** fail on an unparseable baseline profile snapshot ([4785913](https://github.com/mctlhq/mctl-telegram/commit/47859136ca2d70dc50989233a1bbf5a0eb4414e0))
* **productupdates:** read every baseline candidate before deciding ([0f944d1](https://github.com/mctlhq/mctl-telegram/commit/0f944d1fe5fd142068e2b6444cc2c4a39ee2eb3a))

## [0.86.2](https://github.com/mctlhq/mctl-telegram/compare/0.86.1...0.86.2) (2026-10-22)


### Bug Fixes

* **oauth:** refuse a code exchange for an account deleted after the code ([148d7fc](https://github.com/mctlhq/mctl-telegram/commit/148d7fc2c52c50cdfb5d7db63d3a474c903718ce))

## [0.86.1](https://github.com/mctlhq/mctl-telegram/compare/0.86.0...0.86.1) (2026-10-21)


### Bug Fixes

* **db:** revoke worker tokens and bridge devices on account deletion ([fe06a96](https://github.com/mctlhq/mctl-telegram/commit/fe06a96bad5504794728211e821f3a6103d7ba89))

## [0.86.0](https://github.com/mctlhq/mctl-telegram/compare/0.85.0...0.86.0) (2026-10-21)


### Features

* **mcp:** core-reply profile with draft_reply and send_reply ([74dcb1c](https://github.com/mctlhq/mctl-telegram/commit/74dcb1c3025f05337695129e7b9de65c250fb1c9))
* **mcp:** core-reply profile with draft_reply and send_reply ([f7fe147](https://github.com/mctlhq/mctl-telegram/commit/f7fe14709c984a4a0bf0a83434f81bc7aeef216e))


### Bug Fixes

* **mcp:** close the review gaps in draft_reply and send_reply ([07dae45](https://github.com/mctlhq/mctl-telegram/commit/07dae450933c1bdb73c57812461b20bc9079113c))
* **mcp:** make ReplyStore.Consume a no-op for a foreign caller ([db51991](https://github.com/mctlhq/mctl-telegram/commit/db51991f38ac67cad2c349b31478a3a877d463db))
* **mcp:** refuse drafts the account cannot post, drop Hub check ([9ecd3ab](https://github.com/mctlhq/mctl-telegram/commit/9ecd3abdd474fed6449e36174dfd4c0f5b0ff957))
* **oauth:** harden the CIMD host allowlist and known set ([836eccd](https://github.com/mctlhq/mctl-telegram/commit/836eccd8d13bced2cf542629d6e734c423aa258b))
* **oauth:** harden the CIMD host allowlist and known set ([8f539be](https://github.com/mctlhq/mctl-telegram/commit/8f539be52a004b7970fb6f493fa4753c0f6b1d90)), closes [#776](https://github.com/mctlhq/mctl-telegram/issues/776)
* **telegram:** count draft refusals as caller errors ([321a85c](https://github.com/mctlhq/mctl-telegram/commit/321a85cf67d41d4df367e754b637514c2378540a))
* **telegram:** give a deleted recipient its own refusal ([5901735](https://github.com/mctlhq/mctl-telegram/commit/5901735002ba22f219626b2ca23334d7bc186d9a))
* **telegram:** refuse drafts to a deleted account ([1ca1d7d](https://github.com/mctlhq/mctl-telegram/commit/1ca1d7d3ec2a8f3f0f0ff30722534f580b6c0adf))
* **toolprofile:** refuse binding the self-connect client ([06d56ba](https://github.com/mctlhq/mctl-telegram/commit/06d56babc525ba2f3227e327ff1e8dbd126cea12))
* **toolprofile:** refuse binding the self-connect client ([a740bc3](https://github.com/mctlhq/mctl-telegram/commit/a740bc3cec7fc5df38e65165a402c43f708358a2)), closes [#800](https://github.com/mctlhq/mctl-telegram/issues/800)

## [0.85.0](https://github.com/mctlhq/mctl-telegram/compare/0.84.0...0.85.0) (2026-10-21)


### Features

* **mcp:** bind OAuth clients to restricted tool profiles ([947817a](https://github.com/mctlhq/mctl-telegram/commit/947817a33e90f06a945a2bc03bcf49afd6d5709e))
* **mcp:** bind OAuth clients to restricted tool profiles ([b00d08e](https://github.com/mctlhq/mctl-telegram/commit/b00d08e0a792dc6beea1e2fcf21db31251d546f9))


### Bug Fixes

* **auth:** confine profiled credentials to the MCP endpoint ([3230e9d](https://github.com/mctlhq/mctl-telegram/commit/3230e9dd787b2e821865c2655ecff5cdb6b2cbbd))

## [0.84.0](https://github.com/mctlhq/mctl-telegram/compare/0.83.1...0.84.0) (2026-10-21)


### Features

* **agents:** issue-781-account-deletion-leaves-the-user-s-oauth ([c264d1b](https://github.com/mctlhq/mctl-telegram/commit/c264d1bfda49a7a0a311d63662a203f496006b14))

## [0.83.1](https://github.com/mctlhq/mctl-telegram/compare/0.83.0...0.83.1) (2026-10-21)


### Bug Fixes

* **web:** keep inline code tokens whole and fit the footer ([b3bba9a](https://github.com/mctlhq/mctl-telegram/commit/b3bba9a785d31fa9efc8ac3ba88162823ad6733a))
* **web:** keep inline code tokens whole and fit the footer ([8b775c8](https://github.com/mctlhq/mctl-telegram/commit/8b775c8918a1c5391776ec244feb18114474d01c))

## [0.83.0](https://github.com/mctlhq/mctl-telegram/compare/0.82.0...0.83.0) (2026-10-21)


### Features

* **web:** add /platforms, the integration guide for agent platforms ([89c60db](https://github.com/mctlhq/mctl-telegram/commit/89c60dbacd16513c94c897ed0ef68a170478bc7d))


### Bug Fixes

* **deps:** bump Go to 1.26.10 for GO-2026-6809 ([893f341](https://github.com/mctlhq/mctl-telegram/commit/893f341a9394b7b4867beede2b0a088b6246dedc))
* **deps:** bump Go to 1.26.10 for GO-2026-6809 ([7cd1759](https://github.com/mctlhq/mctl-telegram/commit/7cd1759c3430b29cd06890556a88854cf1e660b2))

## [0.82.0](https://github.com/mctlhq/mctl-telegram/compare/0.81.0...0.82.0) (2026-10-20)


### Features

* **auth:** require account:manage to disconnect or delete the account ([32aee22](https://github.com/mctlhq/mctl-telegram/commit/32aee22eb0d9bf9952db7513791e0508624e62e0))
* **auth:** require account:manage to disconnect or delete the account ([6d6d026](https://github.com/mctlhq/mctl-telegram/commit/6d6d026be9ce7350ba78460d1dd679ec2eb5a7cb))
* **mcp:** scope-aware tool discovery and call authorization ([24bc7a5](https://github.com/mctlhq/mctl-telegram/commit/24bc7a5e2612af01b8a42adead2230ace266c9a3))
* **mcp:** scope-aware tool discovery and call authorization ([4f048db](https://github.com/mctlhq/mctl-telegram/commit/4f048db3b4a1b39fbf1c5a3da2a01a526a6e6bed))


### Bug Fixes

* align docs and AUTH_MODE diagnostics with the implementation ([b94c47d](https://github.com/mctlhq/mctl-telegram/commit/b94c47dd956d9b91abffcefaa4c07f9edad0135e))
* align docs and AUTH_MODE diagnostics with the implementation ([baf2499](https://github.com/mctlhq/mctl-telegram/commit/baf2499b89cc7b672a4537700d6e57618d9ec8ba))
* **mcp:** address review on the scope-aware tool surface ([ffb3d25](https://github.com/mctlhq/mctl-telegram/commit/ffb3d25d58481d38d1c70ed9357780564fccb9ff))
* **mcp:** point the send-disabled hint at a remedy the caller can use ([6e039df](https://github.com/mctlhq/mctl-telegram/commit/6e039df1e7b6f0bbc637f78c11505ccd90005fa2))
* **mcp:** reachable send hints in every auth mode and write path ([f22e08a](https://github.com/mctlhq/mctl-telegram/commit/f22e08a1eb68823b62fb869971f1fa065fb765cd))
* **web:** account:manage for send consent and notification changes ([a8b2767](https://github.com/mctlhq/mctl-telegram/commit/a8b2767c7c82c55ed9540d966ed11852ae922386))
* **web:** account:manage only on the API, exemption on the manage page ([1d0ca97](https://github.com/mctlhq/mctl-telegram/commit/1d0ca9767c2f335c439e30105cff0ff78ca4ae65))
* **web:** let the browser sign-in only turn notifications off ([c9f7e52](https://github.com/mctlhq/mctl-telegram/commit/c9f7e52f09d91108228a82e64b67f4da218d36f5))

## [0.81.0](https://github.com/mctlhq/mctl-telegram/compare/0.80.1...0.81.0) (2026-10-19)


### Features

* **oauth:** accept Client ID Metadata Documents for public clients ([c30e725](https://github.com/mctlhq/mctl-telegram/commit/c30e725995593f7e1e494b8002e9cab73bac0a34))
* **oauth:** accept Client ID Metadata Documents for public clients ([06169f8](https://github.com/mctlhq/mctl-telegram/commit/06169f8039386c56d01d0eb64b76efbe079328b2)), closes [#773](https://github.com/mctlhq/mctl-telegram/issues/773)
* **oauth:** support private_key_jwt CIMD clients and advertising ([62870be](https://github.com/mctlhq/mctl-telegram/commit/62870be6d02b2e86bcca7b402c50240c43a6d9f6))
* **oauth:** support private_key_jwt CIMD clients and advertising ([697a6bd](https://github.com/mctlhq/mctl-telegram/commit/697a6bdd362e59b23fefa8ee235da124befe917b)), closes [#773](https://github.com/mctlhq/mctl-telegram/issues/773)


### Bug Fixes

* **oauth:** answer an unreachable CIMD document as retryable ([bf80373](https://github.com/mctlhq/mctl-telegram/commit/bf80373b0a7863085a5520b0a3b4b6ebd029172c)), closes [#773](https://github.com/mctlhq/mctl-telegram/issues/773)
* **oauth:** harden the client assertion jti store ([9687dc5](https://github.com/mctlhq/mctl-telegram/commit/9687dc5281c20859bfc4c81a1263e43b6c3d9331))
* **oauth:** keep the CIMD reserve past the longest cache entry ([4d308e5](https://github.com/mctlhq/mctl-telegram/commit/4d308e5f9df506c68ea2a53f2e93174723a3cb94))
* **oauth:** let an expired jti record be rewritten when the map is full ([81c0ff4](https://github.com/mctlhq/mctl-telegram/commit/81c0ff4aceebcae5230128d6388b5dca8be5f7be))
* **oauth:** reserve CIMD fetch budget for known documents ([ae1e463](https://github.com/mctlhq/mctl-telegram/commit/ae1e463acbbdc43e08ccbe73424837e46f3f4258))

## [0.80.1](https://github.com/mctlhq/mctl-telegram/compare/0.80.0...0.80.1) (2026-10-19)


### Bug Fixes

* make public copy match production and default new accounts to read-only ([1514820](https://github.com/mctlhq/mctl-telegram/commit/151482092b277f86260145dc875dc775818fecdb))
* make public copy match production and default new accounts to read-only ([953447d](https://github.com/mctlhq/mctl-telegram/commit/953447db382878c91d622f52c473b572a6033b75)), closes [#770](https://github.com/mctlhq/mctl-telegram/issues/770)
* **web:** allow YouTube and Loom embeds in the content-page CSP ([0ae84ca](https://github.com/mctlhq/mctl-telegram/commit/0ae84cae6d0c5fc27cbed398268c39a9ca915ef0)), closes [#770](https://github.com/mctlhq/mctl-telegram/issues/770)

## [0.80.0](https://github.com/mctlhq/mctl-telegram/compare/0.79.5...0.80.0) (2026-10-18)


### Features

* count tg.mctl.ai visitors with self-hosted Umami ([dc1d630](https://github.com/mctlhq/mctl-telegram/commit/dc1d630c27a71ef9beaaf260d3c1ef63fab49c2f))
* count tg.mctl.ai visitors with self-hosted Umami ([2d694b4](https://github.com/mctlhq/mctl-telegram/commit/2d694b447e42dba087cc21f7aa01df52c619d728))

## [0.79.5](https://github.com/mctlhq/mctl-telegram/compare/0.79.4...0.79.5) (2026-10-12)


### Bug Fixes

* **metrics:** address review on the caller_error follow-ups ([cf14805](https://github.com/mctlhq/mctl-telegram/commit/cf1480547402fedf386e0901226829b08c3fe349)), closes [#759](https://github.com/mctlhq/mctl-telegram/issues/759)
* **metrics:** close the caller_error follow-ups from [#758](https://github.com/mctlhq/mctl-telegram/issues/758) review ([8d0cddb](https://github.com/mctlhq/mctl-telegram/commit/8d0cddb597dfc2ba0229ecc173d5f3c5c9779853))
* **metrics:** close the caller_error follow-ups from [#758](https://github.com/mctlhq/mctl-telegram/issues/758) review ([a6eac13](https://github.com/mctlhq/mctl-telegram/commit/a6eac13d4735d69ba620e948101678b4c358eeba)), closes [#759](https://github.com/mctlhq/mctl-telegram/issues/759)

## [0.79.4](https://github.com/mctlhq/mctl-telegram/compare/0.79.3...0.79.4) (2026-10-11)


### Bug Fixes

* **metrics:** address review on the caller_error SLI split ([3f50eaf](https://github.com/mctlhq/mctl-telegram/commit/3f50eaf2a1e5fe2e1e41dfaa2d58cdb10ca352cd)), closes [#757](https://github.com/mctlhq/mctl-telegram/issues/757)
* **metrics:** classify caller errors out of the tool-availability SLI ([b3e9928](https://github.com/mctlhq/mctl-telegram/commit/b3e99280423006b41977c9cb973a3e1037f971a4))
* **metrics:** classify caller errors out of the tool-availability SLI ([56a8f54](https://github.com/mctlhq/mctl-telegram/commit/56a8f542a318d78edc380bc45439b903ce13f6ef)), closes [#757](https://github.com/mctlhq/mctl-telegram/issues/757)

## [0.79.3](https://github.com/mctlhq/mctl-telegram/compare/0.79.2...0.79.3) (2026-10-10)


### Bug Fixes

* **deps:** bump Go to 1.26.9 and x/net to v0.60.0 ([90e913d](https://github.com/mctlhq/mctl-telegram/commit/90e913d5418629bb732b058d35f6b0c159905b1a))
* **deps:** bump Go to 1.26.9 and x/net to v0.60.0 ([ca5a2f7](https://github.com/mctlhq/mctl-telegram/commit/ca5a2f79db2b81928de6230d7a9a8e1da470664d))

## [0.79.2](https://github.com/mctlhq/mctl-telegram/compare/0.79.1...0.79.2) (2026-10-06)


### Bug Fixes

* address review findings ([52e01f0](https://github.com/mctlhq/mctl-telegram/commit/52e01f018cb746c80a020773b15435494587bcfd))
* **humaninput:** address the deferred P3s from the [#733](https://github.com/mctlhq/mctl-telegram/issues/733) review ([1501879](https://github.com/mctlhq/mctl-telegram/commit/15018796daaee8ecd1d5654174f869faf51977ff))
* **humaninput:** address the deferred P3s from the [#733](https://github.com/mctlhq/mctl-telegram/issues/733) review ([40e31f0](https://github.com/mctlhq/mctl-telegram/commit/40e31f032c73f4ae015490d1cde21525c126e219))
* **humaninput:** keep max_length column for rollback safety ([bfae4b2](https://github.com/mctlhq/mctl-telegram/commit/bfae4b20ee3367cf3f7c11e902b4fffb3b0d95a6))
* **metrics:** keep Telegram replies out of the session-borrow SLI ([afc6c53](https://github.com/mctlhq/mctl-telegram/commit/afc6c53d959192fb2a3e22b608738c8f7d00d392))
* **metrics:** keep Telegram replies out of the session-borrow SLI ([b5a9e89](https://github.com/mctlhq/mctl-telegram/commit/b5a9e89641dd22ac9f433f0a79f757654b532da7)), closes [#746](https://github.com/mctlhq/mctl-telegram/issues/746)
* **work:** map tenant_forbidden to an actionable message ([6169016](https://github.com/mctlhq/mctl-telegram/commit/61690167db746746aa67d85072a99bb92dfe3e76))
* **work:** map tenant_forbidden to an actionable message ([f0d78c6](https://github.com/mctlhq/mctl-telegram/commit/f0d78c62ba6fadc473776054129f715f424ba6bc))

## [0.79.1](https://github.com/mctlhq/mctl-telegram/compare/0.79.0...0.79.1) (2026-10-04)


### Bug Fixes

* **workctx:** decode the nested execution_request envelope ([bd84154](https://github.com/mctlhq/mctl-telegram/commit/bd84154aff929d2a80997b6eda5109b0242f1a13))
* **workctx:** decode the nested execution_request envelope ([e107462](https://github.com/mctlhq/mctl-telegram/commit/e1074627dd0acce26beeed741ecc89088fbda05d))

## [0.79.0](https://github.com/mctlhq/mctl-telegram/compare/0.78.0...0.79.0) (2026-10-03)


### Features

* **agents:** issue-571-feat-human-input-telegram-delivery-reply ([ddb8e65](https://github.com/mctlhq/mctl-telegram/commit/ddb8e6536667409e6dbce96c7490e051f791c774))
* **agents:** issue-571-feat-human-input-telegram-delivery-reply ([707c3f4](https://github.com/mctlhq/mctl-telegram/commit/707c3f4fb3ae238f7c12bd8ac44f9c32ec271576))


### Bug Fixes

* **agents:** address P1/P2 codex findings on issue-571-feat-human-input-telegram-delivery-reply ([5e1ddb3](https://github.com/mctlhq/mctl-telegram/commit/5e1ddb35410cc1f699ba5edd77182f8d602ee2e2))
* **db:** type the human-input actor backfill for Postgres ([8a5af5a](https://github.com/mctlhq/mctl-telegram/commit/8a5af5abb5b0aa6741069e6a154b566032b9e3b8))
* **humaninput:** adapt to the pinned mctl-api human-input contract ([2bcd6d3](https://github.com/mctlhq/mctl-telegram/commit/2bcd6d30744a8400444926d2d0abd1678ec8cb56))
* **humaninput:** refuse over-long free-text answers instead of truncating ([e63b029](https://github.com/mctlhq/mctl-telegram/commit/e63b02976d295d6a6db786272ca6a1e8d3c51fb2))
* **humaninput:** track unconfirmed submits and close review round 2 ([296c295](https://github.com/mctlhq/mctl-telegram/commit/296c295f2f473a6ec259e225389870ca6273dccc))

## [0.78.0](https://github.com/mctlhq/mctl-telegram/compare/0.77.0...0.78.0) (2026-10-03)


### Features

* **agents:** issue-718-follow-ups-from-717-tool-call-reason-and ([9895319](https://github.com/mctlhq/mctl-telegram/commit/989531989861bd8e8223b3cd82990cccfb5c4c35))
* **agents:** issue-718-follow-ups-from-717-tool-call-reason-and ([7a7f88c](https://github.com/mctlhq/mctl-telegram/commit/7a7f88c848bac33bb5d1f5874321bee84a077d7e))
* **agents:** issue-726-fix-agentapi-admin-profile-body-accepts ([bab8363](https://github.com/mctlhq/mctl-telegram/commit/bab8363b456b71d3d86e3ad34f7bbc0054fab512))


### Bug Fixes

* **agents:** address P1/P2 codex findings on issue-718-follow-ups-from-717-tool-call-reason-and ([04d81fe](https://github.com/mctlhq/mctl-telegram/commit/04d81fed859bebb6380235162b397278389e7918))
* **agents:** address P1/P2 codex findings on issue-718-follow-ups-from-717-tool-call-reason-and ([4db2345](https://github.com/mctlhq/mctl-telegram/commit/4db2345a54b100a41df275252f1e033f1507ee37))
* **mcp:** pin the driver-failure branch's SLO effect and fix refusal docs ([99fd62d](https://github.com/mctlhq/mctl-telegram/commit/99fd62dc056fbf376718dc33d2d281a89e999ad2)), closes [#718](https://github.com/mctlhq/mctl-telegram/issues/718)
* reject case-folded keys in admin agent-profile body ([0c44ee8](https://github.com/mctlhq/mctl-telegram/commit/0c44ee892e1f88a40ba660bd86b4e70d7b0f144a))

## [0.77.0](https://github.com/mctlhq/mctl-telegram/compare/0.76.0...0.77.0) (2026-10-01)


### Features

* **bot:** bot-start observation endpoint for the [#679](https://github.com/mctlhq/mctl-telegram/issues/679) bridge ([91b2838](https://github.com/mctlhq/mctl-telegram/commit/91b2838a2f895ce6ff2814250de675891301e499))
* **bot:** bot-start observation endpoint for the [#679](https://github.com/mctlhq/mctl-telegram/issues/679) bridge ([eac08e9](https://github.com/mctlhq/mctl-telegram/commit/eac08e9d2c8b9e29c0346d7e0fc74b89b81d1244))


### Bug Fixes

* **audit:** redact the bot-start bridge token keys ([e983edf](https://github.com/mctlhq/mctl-telegram/commit/e983edf9d91b02f14c461f1d4481f51223674a41)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **bot:** check the bridge method after auth and pin it ([1d9b995](https://github.com/mctlhq/mctl-telegram/commit/1d9b9951777a50c1a53a51fda3d5992bc8be5f11)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **bot:** classify processed-row routing collisions ([ab1a44b](https://github.com/mctlhq/mctl-telegram/commit/ab1a44bc7ac8f7450cb5282ebbbb3db81eb8ac60)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **bot:** reject duplicate JSON members in bridge observations ([e3161a3](https://github.com/mctlhq/mctl-telegram/commit/e3161a36e33943f2fa03dc8ea86a68c1a89afb95)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **bot:** require exact lowercase observation keys ([ca5699c](https://github.com/mctlhq/mctl-telegram/commit/ca5699c4763d1c18600e2979bee3c6da9ca4acd3)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **bot:** scrub bridge errors, cap body, split outcomes ([eef9fae](https://github.com/mctlhq/mctl-telegram/commit/eef9fae3b7cc43c8e0338aaac4a84122baf9a49f)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **server:** fail startup on a short bridge token ([cd02593](https://github.com/mctlhq/mctl-telegram/commit/cd02593f20861f4565c27908ea53bdb17e62122e)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)
* **server:** validate the bridge token before startup wiring ([d428531](https://github.com/mctlhq/mctl-telegram/commit/d4285316766b406ab21ef1f6dc1313e98d2c5f85)), closes [#679](https://github.com/mctlhq/mctl-telegram/issues/679)

## [0.76.0](https://github.com/mctlhq/mctl-telegram/compare/0.75.0...0.76.0) (2026-10-01)


### Features

* **agents:** issue-679-feat-client-lifecycle-integrate-identity ([5f31bfc](https://github.com/mctlhq/mctl-telegram/commit/5f31bfc0816b3a88ed85a55b555132a5d0de8400))
* **agents:** issue-679-feat-client-lifecycle-integrate-identity ([93b3f18](https://github.com/mctlhq/mctl-telegram/commit/93b3f181389c41989f959cc2f90c727a45ac6d64))


### Bug Fixes

* address review findings ([03647e0](https://github.com/mctlhq/mctl-telegram/commit/03647e0a2764604a94cc5dea46ba66240f8eb79c))
* **bot:** case-insensitive /start, stale-safe reachability, proposal tests ([c226470](https://github.com/mctlhq/mctl-telegram/commit/c226470292f896483a35ed2cb81d0919cc3c69b0))
* **web:** gate the onboarding callout on an unsaved choice; tighten tests ([7ff031d](https://github.com/mctlhq/mctl-telegram/commit/7ff031dfafd52972067c086d12aded9df4dd0073))
* **web:** treat a failed preferences read as unknown on the manage page ([e8ca8ff](https://github.com/mctlhq/mctl-telegram/commit/e8ca8ffe9fc195483a604e77bfbb6bcd4d69853f))

## [0.75.0](https://github.com/mctlhq/mctl-telegram/compare/0.74.0...0.75.0) (2026-10-01)


### Features

* **agents:** issue-683-product-updates-persist-frozen-digests-a ([f52bc11](https://github.com/mctlhq/mctl-telegram/commit/f52bc1103da4d97edaccc2071a97ab77eccb3f4c))


### Bug Fixes

* **agents:** address P1/P2 codex findings on issue-683-product-updates-persist-frozen-digests-a ([f5055fd](https://github.com/mctlhq/mctl-telegram/commit/f5055fdcaa24d12a3c4ebb18ca2b3528b75d7f01))
* **ci:** fix failing required checks on issue-683-product-updates-persist-frozen-digests-a ([0038615](https://github.com/mctlhq/mctl-telegram/commit/00386153a93d20e516fa4b3b6309de17ce775e80))
* **db:** skip the source digest DDL when both constraints exist ([dfce2bf](https://github.com/mctlhq/mctl-telegram/commit/dfce2bfaa5fd20530df4d1b9537acb58f1bc5003))

## [0.74.0](https://github.com/mctlhq/mctl-telegram/compare/0.73.0...0.74.0) (2026-09-30)


### Features

* **agents:** issue-703-follow-ups-from-700-mcp-tool-call-failur ([4fcc662](https://github.com/mctlhq/mctl-telegram/commit/4fcc662b8f0e8713534b472a56121f9d9e74d521))


### Bug Fixes

* **agents:** issue-703-follow-ups-from-700-mcp-tool-call-failur ([aaccfd6](https://github.com/mctlhq/mctl-telegram/commit/aaccfd63af8cda8a955f58d3ea2774454e26a705))
* **mcp:** keep refusals out of Rule 1's completed-action branch ([c6b9963](https://github.com/mctlhq/mctl-telegram/commit/c6b9963cff1974f178c7d9374636f71ff37af1e4))
* **mcp:** record refusals as SLO-exempt errors ([fdd8ed2](https://github.com/mctlhq/mctl-telegram/commit/fdd8ed2ec34dbbf4214eb2b28a1b96e57acc2fdb))

## [0.73.0](https://github.com/mctlhq/mctl-telegram/compare/0.72.0...0.73.0) (2026-09-30)


### Features

* **agents:** issue-701-connect-oauth-follow-ups-from-698-review ([4c51811](https://github.com/mctlhq/mctl-telegram/commit/4c51811d6b88f23fa80414b06c635c25002aa3cc))
* **agents:** issue-704-search-messages-cover-the-handler-to-tel ([32cd064](https://github.com/mctlhq/mctl-telegram/commit/32cd064fccc6548501e697995c283aa4d06cb4ac))
* **oauth:** connect/OAuth follow-ups from [#698](https://github.com/mctlhq/mctl-telegram/issues/698) review ([063f990](https://github.com/mctlhq/mctl-telegram/commit/063f990ebafb2122c9b673ec1b60c7d1ce3c9640))


### Bug Fixes

* **oauth:** address [#713](https://github.com/mctlhq/mctl-telegram/issues/713) review findings ([edc9526](https://github.com/mctlhq/mctl-telegram/commit/edc9526a3cf42906c1c91e2843be2b3f190ce947)), closes [#701](https://github.com/mctlhq/mctl-telegram/issues/701)

## [0.72.0](https://github.com/mctlhq/mctl-telegram/compare/0.71.0...0.72.0) (2026-09-29)


### Features

* **agents:** issue-707-follow-ups-from-706-media-gate-and-confi ([72b3aad](https://github.com/mctlhq/mctl-telegram/commit/72b3aad6d772d17e33226935c6bd5c28afb77c87))


### Bug Fixes

* **config:** clamp negative MEDIA_TEXT_INLINE_CAP_BYTES to the safe default ([0dcb262](https://github.com/mctlhq/mctl-telegram/commit/0dcb2628d5e928710f655a093b08ade7c0f47068)), closes [#707](https://github.com/mctlhq/mctl-telegram/issues/707)
* **config:** fall back to the default for negative MEDIA_MAX_CONCURRENT ([caed133](https://github.com/mctlhq/mctl-telegram/commit/caed133df7c12e3c1abb1992e20314058ea8af40)), closes [#707](https://github.com/mctlhq/mctl-telegram/issues/707)

## [0.71.0](https://github.com/mctlhq/mctl-telegram/compare/0.70.0...0.71.0) (2026-09-29)


### Features

* **agents:** issue-705-media-responses-amplify-memory-10x-fetch ([165491f](https://github.com/mctlhq/mctl-telegram/commit/165491f055ed535cbec9fd8fd1de745832d36600))
* **agents:** issue-705-media-responses-amplify-memory-10x-fetch ([6bd066b](https://github.com/mctlhq/mctl-telegram/commit/6bd066b8cfb2a11f844d51462416d8a98c44b530))


### Bug Fixes

* **705:** cite the 0.70.0 baseline; drop the platform-dependent alloc ceiling ([6aca3bf](https://github.com/mctlhq/mctl-telegram/commit/6aca3bf067309041f295908df42e2d5b3fe363ab))
* address review findings ([16b878e](https://github.com/mctlhq/mctl-telegram/commit/16b878e0c2508eb6085f37ceadfb3eb8554d87f1))
* **mcp,config:** lazy text view, shared gate refusal, config and doc gaps ([4abb563](https://github.com/mctlhq/mctl-telegram/commit/4abb563c10fbbe4a4f047d935660801e04fde219))
* **mcp:** report a cancelled media-gate wait as cancellation, not capacity ([180aa87](https://github.com/mctlhq/mctl-telegram/commit/180aa8786cf4bbaa9779bf365bd7b14271469817))
* **metrics,mcp,config:** zero-baseline gate rejections; gauge test; faster gate tests ([f0e1757](https://github.com/mctlhq/mctl-telegram/commit/f0e17573b2ea2594e2ecc2da667c9a20e87d750a))

## [0.70.0](https://github.com/mctlhq/mctl-telegram/compare/0.69.0...0.70.0) (2026-09-28)


### Features

* **agents:** issue-695-connect-oauth-reused-single-use-links-sh ([06e0d7e](https://github.com/mctlhq/mctl-telegram/commit/06e0d7e777e5eb1d9d33ff8c6f8f63adb2bf4ea7))
* **agents:** issue-696-mcp-tool-call-failures-before-audit-and ([864fdd4](https://github.com/mctlhq/mctl-telegram/commit/864fdd4c359d47847e2c75287f3c7bdb8d0ef9cd))
* **agents:** issue-697-search-messages-add-min-date-max-date-to ([0480a43](https://github.com/mctlhq/mctl-telegram/commit/0480a439da5235cad059835f2459939de3a04886))
* bound search_messages with min_date/max_date ([9c96969](https://github.com/mctlhq/mctl-telegram/commit/9c9696997ed247ecf190103f4b8b0cafd2f10216))
* **db:** thread an operator-only reason column through audit_logs ([ac201ed](https://github.com/mctlhq/mctl-telegram/commit/ac201ed974b3ac74e12ede4499e1db08ce245b0d))
* **mcp:** a single recording path for every tools/call outcome ([d3e59d4](https://github.com/mctlhq/mctl-telegram/commit/d3e59d485e6488dfffb1e71684145b95e9ae9649))


### Bug Fixes

* address review findings ([53f5a12](https://github.com/mctlhq/mctl-telegram/commit/53f5a12664287aab64a343f11c463f0390d53bd6))
* address review findings ([0de0eb1](https://github.com/mctlhq/mctl-telegram/commit/0de0eb12f4e381cd518dd3b11856b8dfe105f501))
* **agents:** address P1/P2 codex findings on issue-695-connect-oauth-reused-single-use-links-sh ([2c9ff9d](https://github.com/mctlhq/mctl-telegram/commit/2c9ff9d396a2e4ecd057b54806b29777a7337c35))
* **agents:** address P1/P2 codex findings on issue-697-search-messages-add-min-date-max-date-to ([d1ab796](https://github.com/mctlhq/mctl-telegram/commit/d1ab79671e162d20cfe0282bdcaf427ec530ad80))
* **mcp:** guard search_messages date bounds against int32 shift and wrong types ([80b281d](https://github.com/mctlhq/mctl-telegram/commit/80b281d84505871d14f9c034d0928a1d2db6c1aa))
* **mcp:** name each date argument's own plain-date range in the range error ([959c37c](https://github.com/mctlhq/mctl-telegram/commit/959c37c50fcc8c82740b444e38fc854b9678d978))
* **oauth:** address review on reused-link recovery ([30cd8da](https://github.com/mctlhq/mctl-telegram/commit/30cd8da59cab2f1ced499ec54dcc3c7b929dea6f))
* **oauth:** clearer auth-provider startup error, document callback reasons ([1005a0d](https://github.com/mctlhq/mctl-telegram/commit/1005a0dae6fe503d530f2bd4fa77c917b2642bd8))
* **oauth:** make reused connect/oauth links observable and recoverable ([1b27a8e](https://github.com/mctlhq/mctl-telegram/commit/1b27a8e14ca512b22853b1be58e8071b62b0b6d3))
* **search:** name the exact supported range and enforce it in the telegram layer ([a327723](https://github.com/mctlhq/mctl-telegram/commit/a32772311e3188716d0c1d4a1e2a47425e3e9bb7))

## [0.69.0](https://github.com/mctlhq/mctl-telegram/compare/0.68.0...0.69.0) (2026-09-26)


### Features

* **agent:** add WorkHandler for /mctl work and /mctl link ([5b88c3f](https://github.com/mctlhq/mctl-telegram/commit/5b88c3f8e3a0d2f337b97a63d1d2d245e69322b2))
* **agents:** issue-443-feat-work-context-bind-telegram-threads ([4bfde72](https://github.com/mctlhq/mctl-telegram/commit/4bfde728402d23223a7e15f31039b5adbd254e2f))
* **agent:** widen Saved Messages dispatch with SavedMeta, add work/link parsing ([e3ed4a9](https://github.com/mctlhq/mctl-telegram/commit/e3ed4a93d27d46722040e478ddc98414ff0e4ec8))
* **agent:** wire the work-context adapter behind WORK_CONTEXT_ENABLED ([1fde4c3](https://github.com/mctlhq/mctl-telegram/commit/1fde4c3433a7bb1901d16debe620b94f652adbc7))
* **db:** add work_item_bindings table and TelegramIDByUserID ([84ae564](https://github.com/mctlhq/mctl-telegram/commit/84ae56421cfe35b47b4176f814e234135a1721c3))
* **oauth:** exact-match DCR redirect allowlist for the MCP portal ([f8004b4](https://github.com/mctlhq/mctl-telegram/commit/f8004b49d84a6835a72a96222e03ee840e71cf36))
* **oauth:** exact-match DCR redirect allowlist for the MCP portal ([d0bf000](https://github.com/mctlhq/mctl-telegram/commit/d0bf000ec6f2229c53de7afa5aab5c829a2fc171))
* **product-updates:** curated feed, schema validator and release gate ([6cea8e1](https://github.com/mctlhq/mctl-telegram/commit/6cea8e1a92b41ebd75a58e0c9f7b339cdd1fe3ef))
* **product-updates:** curated feed, schema validator and release gate ([#440](https://github.com/mctlhq/mctl-telegram/issues/440)) ([d1133e8](https://github.com/mctlhq/mctl-telegram/commit/d1133e8d512df140f733eea501ce749c3aab8745))
* **product-updates:** persist frozen digests, publication dedupe and campaign source_ref ([3caf023](https://github.com/mctlhq/mctl-telegram/commit/3caf0233b642a52b185e0699acd3af86e2cef875))
* **product-updates:** persist frozen digests, publication dedupe and campaign source_ref ([12d4784](https://github.com/mctlhq/mctl-telegram/commit/12d4784a49d7de9fb833004b1d72b7db5d775e8d))
* **product-updates:** snapshot the MCP tool surface and diff it between releases ([29da1f5](https://github.com/mctlhq/mctl-telegram/commit/29da1f5261cc7bae388f87056669b639d4afd4dd))
* **product-updates:** snapshot the MCP tool surface and diff it between releases ([0df1857](https://github.com/mctlhq/mctl-telegram/commit/0df1857194b8d17deb74724b624805374918dd9d)), closes [#440](https://github.com/mctlhq/mctl-telegram/issues/440)
* **workctx:** add outbound mctl-api work-context client ([f8d9f9b](https://github.com/mctlhq/mctl-telegram/commit/f8d9f9bae6798ddd97a707d5e953e47afe07ed3d))


### Bug Fixes

* address review findings ([5947064](https://github.com/mctlhq/mctl-telegram/commit/59470643b5ba70b1a6dc8df2cd24d2cec5dab63d))
* **agents:** address P1/P2 codex findings on issue-443-feat-work-context-bind-telegram-threads ([de79498](https://github.com/mctlhq/mctl-telegram/commit/de794984f50dd975c5de22be9f420d697b367ee5))
* **agents:** address P1/P2 codex findings on issue-443-feat-work-context-bind-telegram-threads ([bde809c](https://github.com/mctlhq/mctl-telegram/commit/bde809c31c2865e6db8d733236bed50f79f1bce8))
* **agents:** address P1/P2 codex findings on issue-443-feat-work-context-bind-telegram-threads ([9284339](https://github.com/mctlhq/mctl-telegram/commit/928433944367a01e97730606bfb97fe93740da8f))
* **ci:** portal allowlist dispatch runs from main only; link the vendor run ([fca4133](https://github.com/mctlhq/mctl-telegram/commit/fca4133b5a9de3ab17faf9e660e94de0eefb425e))
* **oauth:** no cap eviction and write-once name for pinned DCR clients ([f783dad](https://github.com/mctlhq/mctl-telegram/commit/f783dad2b12028ea87173bed549318b9e822fcd2))
* **oauth:** server-assigned client_name for pinned DCR clients ([0322b89](https://github.com/mctlhq/mctl-telegram/commit/0322b89d843bc76d15572481c7eded72ea04a31e))
* **product-updates:** a product update always cites the diff ([5c4636f](https://github.com/mctlhq/mctl-telegram/commit/5c4636fc5518d14467dc5177fa6c8a49fea6d792))
* **product-updates:** check what the bootstrap window can check ([e23fc1b](https://github.com/mctlhq/mctl-telegram/commit/e23fc1b74900179c919b9b64401117808fc48b8d))
* **product-updates:** citations pass as unverified before the first baseline; notices are not held to HEAD ([663e927](https://github.com/mctlhq/mctl-telegram/commit/663e927a46ca252a65632f5e96adc16bb624d157))
* **product-updates:** compare digest entry ids in byte order; hold entry ownership in the database ([f7f6db0](https://github.com/mctlhq/mctl-telegram/commit/f7f6db02cb01ee711423e7b21f97b907aff3871b))
* **product-updates:** enforce the no-tools and self-name rules on every path ([2f5298d](https://github.com/mctlhq/mctl-telegram/commit/2f5298da511598e00c6017f1f43dfbc66c3ac16c))
* **product-updates:** hold bootstrap entries to their tools, not only their claims ([b6ef707](https://github.com/mctlhq/mctl-telegram/commit/b6ef707a46e282c130aee8b3cdec05ced657043e))
* **product-updates:** label the snapshot with the surface actually enumerated ([83f13a3](https://github.com/mctlhq/mctl-telegram/commit/83f13a3158a9414397459a45065ef14a45da6a4e))
* **product-updates:** one dedupe authority, same-key race answers as a retry, hash-checked refs ([526f778](https://github.com/mctlhq/mctl-telegram/commit/526f778cb124f9b7f00ff04a158550b5b6ab157c))
* **product-updates:** refuse a shallow clone, announce only shipped updates ([7a534ef](https://github.com/mctlhq/mctl-telegram/commit/7a534eff5f4a2745688d30c1ed942c39da37fd55))
* **product-updates:** refuse an empty snapshot, canonicalise on write, one surface spelling ([c7ed12f](https://github.com/mctlhq/mctl-telegram/commit/c7ed12f12bffa44823f27223f9c6109dc21e386c))
* **productupdates:** require a bootstrap citation to name an existing release tag ([acaa702](https://github.com/mctlhq/mctl-telegram/commit/acaa702ec45cc18edc659b3757cbcd8bd48b1542))
* **productupdates:** require a bootstrap citation to name an existing release tag ([1107e76](https://github.com/mctlhq/mctl-telegram/commit/1107e76b19cf0ac216255c6c3643dd83c64749b2)), closes [#685](https://github.com/mctlhq/mctl-telegram/issues/685)
* **work:** bare /mctl link usage reply and carried review P3s ([e9d351e](https://github.com/mctlhq/mctl-telegram/commit/e9d351e2ed55c881d9ce9557466b43bde2901f13))
* **work:** redo an unrecorded start on redelivery; cover /mctl link ([16ffc6d](https://github.com/mctlhq/mctl-telegram/commit/16ffc6d3fdade61b89dbe7dddeff4125c5c2bd7d))

## [0.68.0](https://github.com/mctlhq/mctl-telegram/compare/0.67.0...0.68.0) (2026-09-23)


### Features

* **agents:** issue-438-feat-clients-model-notification-identity ([04b461d](https://github.com/mctlhq/mctl-telegram/commit/04b461db66c720a9e788ac8b36e6b4f8c426ef2a))
* **agents:** issue-438-feat-clients-model-notification-identity ([73ae9bc](https://github.com/mctlhq/mctl-telegram/commit/73ae9bcaa0b39ffad232e5fb31caca592b70fc83))
* **agents:** issue-569-spike-mcp-apps-prototype-a-telegram-rese ([2fdf9af](https://github.com/mctlhq/mctl-telegram/commit/2fdf9af711ff02eba3d5b81ac21420aa01ffe12b))
* **agents:** issue-569-spike-mcp-apps-prototype-a-telegram-rese ([7c3e1f9](https://github.com/mctlhq/mctl-telegram/commit/7c3e1f9c82f4a8cd5844260b3f4046679a2e3b25))
* **agents:** issue-605-mcpprobe-four-p3s-left-open-when-604-mer ([2c065a6](https://github.com/mctlhq/mctl-telegram/commit/2c065a6d6518568e6bf1d138b35ea8ed8a904dcd))
* **agents:** issue-617-feat-audit-measure-what-reaches-tg-mctl ([0896685](https://github.com/mctlhq/mctl-telegram/commit/0896685d60c399be9b6670ba996dfd5a8d601685))
* **agents:** issue-617-feat-audit-measure-what-reaches-tg-mctl ([d0bfb8d](https://github.com/mctlhq/mctl-telegram/commit/d0bfb8d7e8ce26468330e7afcac9affa0b1f98a9))
* **agents:** issue-668-feat-observability-audit-rejected-client ([e77d16a](https://github.com/mctlhq/mctl-telegram/commit/e77d16aa3de07dd0947d2c2f3a8ed6b354e86c63))
* **agents:** issue-668-feat-observability-audit-rejected-client ([42c8139](https://github.com/mctlhq/mctl-telegram/commit/42c813918120546656039f24cf15303bf08eb730))
* **agents:** issue-669-docs-troubleshooting-page-for-the-error ([40e36ce](https://github.com/mctlhq/mctl-telegram/commit/40e36ce1db5a7e2e5123b2c610d681419bf39ba0))
* **bot:** inbound update receiver for the login bot ([00fec8c](https://github.com/mctlhq/mctl-telegram/commit/00fec8c43d6df227451e689cc2a223eebb3a9617))
* **bot:** inbound update receiver for the login bot ([0da0619](https://github.com/mctlhq/mctl-telegram/commit/0da06199a08e10a8ff6123d1fff228b5fbe87b27))
* **broadcast:** campaign store with server-side audience and bound approval ([1f33eca](https://github.com/mctlhq/mctl-telegram/commit/1f33eca4a7c962877740c819a332496cee5235ac)), closes [#439](https://github.com/mctlhq/mctl-telegram/issues/439)
* **broadcast:** campaign store with server-side audience and bound approval ([#439](https://github.com/mctlhq/mctl-telegram/issues/439), 1/3) ([0379364](https://github.com/mctlhq/mctl-telegram/commit/0379364826a31abbf94146b3f3b8b25030bf179f))
* **broadcast:** operator MCP tools and browser-only approval page ([6056cbb](https://github.com/mctlhq/mctl-telegram/commit/6056cbbcfb37b89db29c270ab27530366cea30cb))
* **broadcast:** operator MCP tools and browser-only approval page ([e534ecd](https://github.com/mctlhq/mctl-telegram/commit/e534ecdee6e6e1407cec93578bd0f7bd695008d2))
* **broadcast:** rate-limited, idempotent delivery of approved campaigns ([6307058](https://github.com/mctlhq/mctl-telegram/commit/630705871192554ece646d19caaa1d76310d2d9a)), closes [#439](https://github.com/mctlhq/mctl-telegram/issues/439)
* **broadcast:** rate-limited, idempotent delivery of approved campaigns ([#439](https://github.com/mctlhq/mctl-telegram/issues/439), 2/3) ([1010a5c](https://github.com/mctlhq/mctl-telegram/commit/1010a5c7ac91e01bd5fc6ddbcd4695f02c118a5e))
* **events:** publish telegram.message.created to Valkey Streams ([d9a3f7f](https://github.com/mctlhq/mctl-telegram/commit/d9a3f7ff9b824cd7b320489dc33fa8f94dc62af8))
* **events:** publish telegram.message.created to Valkey Streams ([ab16626](https://github.com/mctlhq/mctl-telegram/commit/ab166266b4e1ac079c02f7cbadcc8e7100b7f3b4)), closes [#646](https://github.com/mctlhq/mctl-telegram/issues/646)
* **web:** server-rendered notification preferences on the manage page ([96634d5](https://github.com/mctlhq/mctl-telegram/commit/96634d57efe52bb545bece439690c72c39bca618))
* **web:** server-rendered notification preferences on the manage page ([4633dff](https://github.com/mctlhq/mctl-telegram/commit/4633dffae5fe388190286f9cd2718ee5e8338e49))


### Bug Fixes

* address review findings ([c0222ec](https://github.com/mctlhq/mctl-telegram/commit/c0222ec085c92bdeeaa7468011ac82e7c4611bcc))
* address review findings ([e192ce7](https://github.com/mctlhq/mctl-telegram/commit/e192ce758b9fd2876f0680af6fafc4a3aec10158))
* address review findings ([adfdfb0](https://github.com/mctlhq/mctl-telegram/commit/adfdfb055270c9701585114f9b78f76af1b1fa12))
* address review findings ([deab197](https://github.com/mctlhq/mctl-telegram/commit/deab1975066d96158de1e1683e565205ed499710))
* **agents:** address P1/P2 codex findings on issue-669-docs-troubleshooting-page-for-the-error ([98b47ff](https://github.com/mctlhq/mctl-telegram/commit/98b47ff0bab22b7ce79b0ba11b94ea037475986e))
* **bot:** scrub handler error text before logging ([b39ec98](https://github.com/mctlhq/mctl-telegram/commit/b39ec9889e7e209fd9d6efd3c0ccd7445cc20327))
* **bot:** stop the batch when an update fails to become durable ([1c3b138](https://github.com/mctlhq/mctl-telegram/commit/1c3b1386162ae11203057785cb6cb8dded458662))
* **bot:** sweep in the poll loop, drain the whole backlog, redact the URL ([4afce6a](https://github.com/mctlhq/mctl-telegram/commit/4afce6a24b3c99a74cb550bb74e7ea27cf8a9dd4))
* **broadcast:** address review P3s on the campaign store ([ac75760](https://github.com/mctlhq/mctl-telegram/commit/ac75760c684cd24ad83772e37ae1b17ce84193ed))
* **broadcast:** claim exactly the batch on Postgres, release unattempted rows ([d1dfa1d](https://github.com/mctlhq/mctl-telegram/commit/d1dfa1dbeca562d7991778e69196ff9f684c2ba4))
* **broadcast:** finish the batch on shutdown, bound a failing row ([eee7432](https://github.com/mctlhq/mctl-telegram/commit/eee74325e43c18402368e721b611fbb42e1b1c89))
* **broadcast:** refuse cancel without a known actor; cover connected_via end to end ([79c4793](https://github.com/mctlhq/mctl-telegram/commit/79c4793ee0ebbaa47ea878b78c0d53d9b1cd7e55))
* **broadcast:** refuse revoked operators on every tool; keep live campaigns visible ([d9f9b60](https://github.com/mctlhq/mctl-telegram/commit/d9f9b6017f8be52d1a73bf84fd059a010c6a02ef))
* **broadcast:** review round on the operator surface ([fd527f7](https://github.com/mctlhq/mctl-telegram/commit/fd527f777e42a4f778218e20b9eaf22dd5c3cb81))
* **ci:** fix failing required checks on issue-438-feat-clients-model-notification-identity ([83e1a52](https://github.com/mctlhq/mctl-telegram/commit/83e1a5231698f076556b1475b51c60f192c95460))
* **db:** backfill telegram_login_id on the legacy capture fallback ([262c3ac](https://github.com/mctlhq/mctl-telegram/commit/262c3ac63fad718eda7833163bae3edb0691ccd8))
* **db:** stamp revoked_reason from the TTL sweeps; correct the value list and runbook ([bcb7408](https://github.com/mctlhq/mctl-telegram/commit/bcb7408b22deb78365e3cab4dbd22eeaad181ff9))
* **events:** bind the cancel callback to its own connection ([979b4a3](https://github.com/mctlhq/mctl-telegram/commit/979b4a3eddfd54570d21a22736b2ad679f596ca8))
* **events:** bound best-effort audit, coalesce lease retries, synthetic fixture id ([8108783](https://github.com/mctlhq/mctl-telegram/commit/81087838e6f00b778e5816b81e0b1edd0b8314a6))
* **events:** context-aware client, rune-safe truncation, nil userinfo guard ([9ba8db9](https://github.com/mctlhq/mctl-telegram/commit/9ba8db9e1cfc4a2718bb4dc60a80959ebf74fdfd))
* **events:** one relay owns the outbox across replicas, backoff holds, one deadline per call ([afaf5bf](https://github.com/mctlhq/mctl-telegram/commit/afaf5bf85a0c19158ada51109713deeff019e9e1))
* **events:** reject a Valkey user without a password ([975c60e](https://github.com/mctlhq/mctl-telegram/commit/975c60e849347428c3a08f2fd86d0b1ca486b854))
* **events:** Telegram account id in the subject; keep relay ownership during a batch ([4c6d51a](https://github.com/mctlhq/mctl-telegram/commit/4c6d51acd626bf70141acdbdb5de47a99b43f19e))
* **events:** validate the whole listener event id; bound relay database calls and bulk replies ([591cfb1](https://github.com/mctlhq/mctl-telegram/commit/591cfb16e019089b75ec801aeaa54d53dd4bb886))
* **events:** wake the relay only for written rows; guard stale failure marks ([efa224f](https://github.com/mctlhq/mctl-telegram/commit/efa224f32efed41e7fb239733d26e5ed51882ae9))
* **mcpprobe:** classify Apps.* string fields in the report origin table ([b94d59a](https://github.com/mctlhq/mctl-telegram/commit/b94d59a1d80787a9c774856a979057a3b5bb2fe2))
* **oauth:** carry a pre-registered client's display name onto refresh tokens ([58be55e](https://github.com/mctlhq/mctl-telegram/commit/58be55e985433b382c693217487393b3a47e2e14))
* **observability:** address review findings on the issue-668 implementation ([1f285eb](https://github.com/mctlhq/mctl-telegram/commit/1f285eb5f785d8458be76e3751b07f13ec494bd3))
* **oidc:** document the unsplit name fallback and isolate the test decode ([d70b4ff](https://github.com/mctlhq/mctl-telegram/commit/d70b4ff71628a2adc6187f7f650647d0e91c7614))
* **oidc:** read profile claims under the names Telegram actually sends ([760568d](https://github.com/mctlhq/mctl-telegram/commit/760568d7e3503cf3cfe124fe90956fa060699c7f))
* **oidc:** read profile claims under the names Telegram actually sends ([dc5e509](https://github.com/mctlhq/mctl-telegram/commit/dc5e509c9ad19b50bd033d649d56ef25a9683c37)), closes [#667](https://github.com/mctlhq/mctl-telegram/issues/667)
* **web:** audit the manage-page consent write and reject non-form bodies ([943680b](https://github.com/mctlhq/mctl-telegram/commit/943680b68ad3833984d68134a5f59f609f5a5f8b))
* **web:** name the real table in the privacy matrix ([d67784d](https://github.com/mctlhq/mctl-telegram/commit/d67784d6287f2268b7552469af0ff72c83697e48))

## [0.67.0](https://github.com/mctlhq/mctl-telegram/compare/0.66.0...0.67.0) (2026-09-12)


### Features

* **agents:** issue-632-portal-allowlist-apply-sh-has-no-check-s ([09d834c](https://github.com/mctlhq/mctl-telegram/commit/09d834c34b99068acc07174ab90359fd53d8ea4b))
* **scripts:** add --check drift detection to portal-allowlist-apply.sh ([401ba25](https://github.com/mctlhq/mctl-telegram/commit/401ba257aaf9c722379e286348905366306f4254))


### Bug Fixes

* **mcp:** close the review's findings on the open-schema option ([b112f86](https://github.com/mctlhq/mctl-telegram/commit/b112f8694c8958040aec7ec63d01db9ceb7a9163)), closes [#637](https://github.com/mctlhq/mctl-telegram/issues/637)
* **mcp:** make the guards deliver what their comments claim ([c8349bc](https://github.com/mctlhq/mctl-telegram/commit/c8349bc4591ec39026e26f9eea296d17cda65908)), closes [#637](https://github.com/mctlhq/mctl-telegram/issues/637)
* **mcp:** stop publishing closed output schemas ([fff82bd](https://github.com/mctlhq/mctl-telegram/commit/fff82bdd5db74522019c55978b77196edff20489))
* **mcp:** stop publishing closed output schemas ([398b09d](https://github.com/mctlhq/mctl-telegram/commit/398b09da429b5dbfb860ed358ce5c9293ba474c6)), closes [#637](https://github.com/mctlhq/mctl-telegram/issues/637)

## [0.66.0](https://github.com/mctlhq/mctl-telegram/compare/0.65.0...0.66.0) (2026-09-12)


### Features

* **audit:** record how an MCP call arrived, and retire the probe ([2d98120](https://github.com/mctlhq/mctl-telegram/commit/2d9812008c8f08eaa8b49961e9f145dbd0cab942))
* **audit:** record how an MCP call arrived, and retire the probe ([461400a](https://github.com/mctlhq/mctl-telegram/commit/461400a36d19352e763be20daa5963116b30772e))
* **portal:** enable every tg tool on the aggregate portal, upstream gate decides ([ca14933](https://github.com/mctlhq/mctl-telegram/commit/ca149331dca5f986fd7574a86f59a3d3f84d45ef))
* **portal:** enable every tg tool on the aggregate portal, upstream gate decides ([c6ec0b8](https://github.com/mctlhq/mctl-telegram/commit/c6ec0b88f552398d8576a9c65fd9b8fa3b7b44b5))


### Bug Fixes

* **audit:** correct the capture claim, document the admin tool, index the join ([9fc474f](https://github.com/mctlhq/mctl-telegram/commit/9fc474ff95cfaa9f056c3cf0f7ca72cf740700a0))
* **portal:** a reported gate is not a gate ([64b1517](https://github.com/mctlhq/mctl-telegram/commit/64b151782342bed1364d2312a92c632d118bdaf0))
* **portal:** record the destructive-tool decision and close the scan's blind spots ([ba44176](https://github.com/mctlhq/mctl-telegram/commit/ba441766a72db12228b4a522f2f330db3bdd95c2))

## [0.65.0](https://github.com/mctlhq/mctl-telegram/compare/0.64.2...0.65.0) (2026-09-12)


### Features

* **observability:** temporary inbound-header probe on MCP_PATH for [#617](https://github.com/mctlhq/mctl-telegram/issues/617) Slice 1 ([ef09452](https://github.com/mctlhq/mctl-telegram/commit/ef0945202991bd5a74109a814fa65ec39912693e))
* **observability:** temporary inbound-header probe on MCP_PATH for [#617](https://github.com/mctlhq/mctl-telegram/issues/617) Slice 1 ([0b272f6](https://github.com/mctlhq/mctl-telegram/commit/0b272f681828bca27f359c86e2ff05069b497c2a))


### Bug Fixes

* **observability:** bound the address branch and stop inventing content-length ([172da7f](https://github.com/mctlhq/mctl-telegram/commit/172da7f8e54f1ff1e193db54b3eff2b46d3116a5))
* **observability:** bound the keep list per prefix so it cannot be flooded ([a3ab0c2](https://github.com/mctlhq/mctl-telegram/commit/a3ab0c25bba104e0e6664f800a855a6cf0f327b5))
* **observability:** complete the probe's header set, cap and key it ([568f1b2](https://github.com/mctlhq/mctl-telegram/commit/568f1b27456202ec24d6ab88b34c538a3a754152))

## [0.64.2](https://github.com/mctlhq/mctl-telegram/compare/0.64.1...0.64.2) (2026-09-11)


### Bug Fixes

* **scripts:** close the two ways the pre-flight could pass an unchecked file ([cd82731](https://github.com/mctlhq/mctl-telegram/commit/cd8273168dddaa883e945b562100bd83a8b9ab1e))
* **scripts:** keep the credential out of the guard test, apply the committed blob ([1650c98](https://github.com/mctlhq/mctl-telegram/commit/1650c982fa2f117784a4c1090e386d5e2ad964ea))
* **scripts:** pin the apply to its own portal mapping ([ecccbe0](https://github.com/mctlhq/mctl-telegram/commit/ecccbe0f28702b461a45be30d2e667dfad6e3a53))
* **scripts:** portal-allowlist apply refuses a file the guard test has not passed ([d2dab49](https://github.com/mctlhq/mctl-telegram/commit/d2dab49bcb1f440c0e38eb913dfa693c98503bd6))
* **scripts:** the apply refuses a file the guard test has not passed ([d77dc16](https://github.com/mctlhq/mctl-telegram/commit/d77dc16fdbdf6f54f2436db9cd53117a0ce2c3f8)), closes [#614](https://github.com/mctlhq/mctl-telegram/issues/614)

## [0.64.1](https://github.com/mctlhq/mctl-telegram/compare/0.64.0...0.64.1) (2026-09-11)


### Bug Fixes

* **alerts:** mirror the MctlBridgeAuthFailing shape the cluster runs ([bc0a5d6](https://github.com/mctlhq/mctl-telegram/commit/bc0a5d6096a5799a7665bb9fe0223dc2b3d37f73))
* **alerts:** mirror the shape the cluster runs — lookback shorter than the hold ([6ef9938](https://github.com/mctlhq/mctl-telegram/commit/6ef99380803abb3966387addc5cf90e4b5c0630b)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)

## [0.64.0](https://github.com/mctlhq/mctl-telegram/compare/0.63.1...0.64.0) (2026-09-10)


### Features

* **mcp:** pin the portal tool allowlist in the repository ([73508d0](https://github.com/mctlhq/mctl-telegram/commit/73508d058fa9134a988c8c6eb6d134b534bfe745))


### Bug Fixes

* **alerts:** count every post-verification refusal, give a revoked token its own reason ([c64a588](https://github.com/mctlhq/mctl-telegram/commit/c64a588ce3cc1a8e62f41440ba65731ac3bffdc8)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **alerts:** MctlBridgeAuthFailing counts only reasons that need a signed token ([6fe64f3](https://github.com/mctlhq/mctl-telegram/commit/6fe64f3cce4107b8f128b383d3fc3d1b6afbd6c5)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **alerts:** no_token cannot fire MctlBridgeAuthFailing; activate hint on the loop's warning ([25cf9ed](https://github.com/mctlhq/mctl-telegram/commit/25cf9ed8a5267517ca6d121a2b93b2824b4ec3e3)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **bridge:** a refused refresh stops the daemon, and a refused daemon is counted and named ([87f930b](https://github.com/mctlhq/mctl-telegram/commit/87f930b032d76c8deff34c8d22265f5be7510fab))
* **bridge:** a refused refresh stops the daemon, and a refused daemon is counted and named ([46cc236](https://github.com/mctlhq/mctl-telegram/commit/46cc236a5fd606ed0e01cb60bb354e012391c69a)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **bridge:** count and name every refusal, bound the claimed identity, same verdict on the device path ([505a1f9](https://github.com/mctlhq/mctl-telegram/commit/505a1f99c3325abf8698a5e85dd8aeaf1e0feb4f))
* **bridge:** count the hub-blocked refusal, name the right log fields in the runbook ([c06f571](https://github.com/mctlhq/mctl-telegram/commit/c06f5719a72c297d683d31b776cea8f2d2787dc2)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **bridge:** device path keeps retrying (its 403 is generic), numeric claims only, counters pinned by tests ([d3acbbc](https://github.com/mctlhq/mctl-telegram/commit/d3acbbc13e533b14148f3446b134f7d65473f10b))
* **bridge:** log the device actually refused, connect line after registration, runbook labels ([c601a86](https://github.com/mctlhq/mctl-telegram/commit/c601a860d540ad85c6609daa19fd687bedd6ce87)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **bridge:** read exp/iat of a refused token as NumericDate ([9c7aecc](https://github.com/mctlhq/mctl-telegram/commit/9c7aecc426931e6a0db0d720287d42b8724460b9))
* **local:** never prime the loop with a token the startup refresh could not renew ([fe56dfc](https://github.com/mctlhq/mctl-telegram/commit/fe56dfcf24c9f49be543fcf78b0302bcdec31eb6)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **local:** startup refresh distinguishes a refusal from a blip ([6eacd7f](https://github.com/mctlhq/mctl-telegram/commit/6eacd7f8a5f9cbd1d6de38a2980a109ef6ad1b42)), closes [#612](https://github.com/mctlhq/mctl-telegram/issues/612)
* **scripts:** compare the applied decisions as a set, pin comm locale, name the reason floor ([ad43772](https://github.com/mctlhq/mctl-telegram/commit/ad437727518e39450304e5224dabc03f9883025c))
* **scripts:** verify the apply response carries every decision sent, pin sort locale ([bf4c640](https://github.com/mctlhq/mctl-telegram/commit/bf4c640d4b4fdf616e8ade6f79768d0dee546b94))

## [0.63.1](https://github.com/mctlhq/mctl-telegram/compare/0.63.0...0.63.1) (2026-09-10)


### Bug Fixes

* **oauth:** bound the authorization_code grant to the requested scope ([76deccf](https://github.com/mctlhq/mctl-telegram/commit/76deccfd908018e120d101b2789daa14d206a37e))
* **oauth:** bound the authorization_code grant to the requested scope ([01df585](https://github.com/mctlhq/mctl-telegram/commit/01df585996d15437b67547d5198b50a110b2e329))

## [0.63.0](https://github.com/mctlhq/mctl-telegram/compare/0.62.3...0.63.0) (2026-09-10)


### Features

* **agents:** issue-575-docs-runbook-document-the-tg-login-looku ([6ca3867](https://github.com/mctlhq/mctl-telegram/commit/6ca386780b71498e491d4570eb6000ccb34bf5aa))
* **agents:** issue-580-feat-agent-worker-policy-denial-and-job ([b41b16c](https://github.com/mctlhq/mctl-telegram/commit/b41b16c0d97ca926e011b00698860d5d608da322))
* **agents:** issue-580-feat-agent-worker-policy-denial-and-job ([78df1e4](https://github.com/mctlhq/mctl-telegram/commit/78df1e4f7ec52be88a651ae3cf04e149e18a5540))
* **agents:** issue-581-fix-agent-autopilot-paused-also-silences ([a126437](https://github.com/mctlhq/mctl-telegram/commit/a12643779320f6f612fd18c4bab7eebb6a14ab7e))
* **agents:** issue-587-feat-alerts-quota-policy-denial-and-job ([6086ae6](https://github.com/mctlhq/mctl-telegram/commit/6086ae6fc20607327c1a7f988ce6b56d8f086169))
* **agents:** issue-590-test-alerts-the-denial-floor-promtool-ca ([f40d44a](https://github.com/mctlhq/mctl-telegram/commit/f40d44abb2aaba0685357c35ac22ad674e8daf57))
* **alerts:** quota, policy-denial and job-cost alerts for the communication agent ([f06d32b](https://github.com/mctlhq/mctl-telegram/commit/f06d32b878987197f638205f2708fadcbfb3529d))
* **mcpprobe:** command-line front end and operator documentation ([5fa02d8](https://github.com/mctlhq/mctl-telegram/commit/5fa02d8fa7db8adaa762cb96df67be055a043233))
* **mcpprobe:** modern and legacy MCP conformance probe ([a9d2195](https://github.com/mctlhq/mctl-telegram/commit/a9d2195200130a054cd330aa762aa93c64eb43d9))
* **mcpprobe:** modern/legacy MCP conformance probe and pre-registered OAuth clients ([2afa713](https://github.com/mctlhq/mctl-telegram/commit/2afa7131a43ade5311a6079b3ac840f781d9a4d7))
* **oauth:** pre-registered exact-redirect public clients ([1f394af](https://github.com/mctlhq/mctl-telegram/commit/1f394af4a5182e01d58136f643377fcc5f31ca77))
* **ui:** pin the design-system stylesheet to a version ([af8fe30](https://github.com/mctlhq/mctl-telegram/commit/af8fe309ea8383c2aaa78bad29b90815166aee16))
* **ui:** pin the design-system stylesheet to a version ([3d03a45](https://github.com/mctlhq/mctl-telegram/commit/3d03a45732864d0d1359f9195c9c1f438c0ef3ff))


### Bug Fixes

* address review findings ([0073625](https://github.com/mctlhq/mctl-telegram/commit/0073625cebedb3c870be2c276d0b637488e26624))
* **agent-worker:** persist job cost even without a metrics registry ([92d6a11](https://github.com/mctlhq/mctl-telegram/commit/92d6a11646e02ce4b7cfeaedc6b82b74e2a86e87))
* **agent-worker:** split the owner denial surface, test the fail-closed CIDR branch ([f2d6a5e](https://github.com/mctlhq/mctl-telegram/commit/f2d6a5efea8a7644f0d61242eb0b4053bfbd459b))
* **agent:** drive the pause alert from durable state and let conversation gates outrank pause ([a6482a7](https://github.com/mctlhq/mctl-telegram/commit/a6482a75191690136b4e014877e08367e54cef70))
* **agents:** correct auth token and gofmt in new cost tests ([c19db8e](https://github.com/mctlhq/mctl-telegram/commit/c19db8e5159046b956f1a4d7dc17fb090c7f8ac7))
* **agents:** issue-581-fix-agent-autopilot-paused-also-silences ([56815be](https://github.com/mctlhq/mctl-telegram/commit/56815be86e531c956a3209d475364cf460683a79))
* **agent:** throttle the pause alert, and stop telling the owner to do something they cannot ([d996c4a](https://github.com/mctlhq/mctl-telegram/commit/d996c4a23f340f4f39019c608309217d13b212d1))
* **alerts:** guard the absent-denominator paths the reviewers found ([9b750d9](https://github.com/mctlhq/mctl-telegram/commit/9b750d97da6b0f99c3110241bba05b0c255ffb4f))
* **alerts:** mirror the job-cost denominator fix and the measured thresholds ([b3d8d51](https://github.com/mctlhq/mctl-telegram/commit/b3d8d5177085a5477151163fd40f9cbc82885036))
* **alerts:** mirror the job-cost denominator fix and the measured thresholds ([384cc91](https://github.com/mctlhq/mctl-telegram/commit/384cc91d3504e6d9a28ca05926937039a58a16ac)), closes [#596](https://github.com/mctlhq/mctl-telegram/issues/596)
* **db:** scan SELECT EXISTS into a bool, and cover it on Postgres ([074958f](https://github.com/mctlhq/mctl-telegram/commit/074958fa461564ee74fa07f8465162824cc4bac8))
* **mcpprobe:** a negative probe needs a working baseline to mean anything ([587093c](https://github.com/mctlhq/mctl-telegram/commit/587093c6455775d4a0180561fb707b3f65d24e9f))
* **mcpprobe:** an unmeasured run must not exit zero ([cea352c](https://github.com/mctlhq/mctl-telegram/commit/cea352c55bf02c38fca392629e267fb023af8e04))
* **mcpprobe:** close the outstanding review nits ([63851e0](https://github.com/mctlhq/mctl-telegram/commit/63851e0a4c753b1dd285eaddea1b98b1297ba98d))
* **mcpprobe:** keep the verdict inside its own enum ([57c0c5b](https://github.com/mctlhq/mctl-telegram/commit/57c0c5b9bff6a5b7b4a44380ace453aaa2f2da7f))
* **mcpprobe:** parse escaped quotes in the WWW-Authenticate challenge ([d821884](https://github.com/mctlhq/mctl-telegram/commit/d82188425e93198e22a3167fb7215b3aa30bad2a))
* **mcpprobe:** parse escaped quotes in the WWW-Authenticate challenge ([7cb800e](https://github.com/mctlhq/mctl-telegram/commit/7cb800e2e2dcacef3c888b51730ca527819cb8d1))
* **metrics:** baseline policy denials too, and stop exporting a mutable slice ([f6db8cf](https://github.com/mctlhq/mctl-telegram/commit/f6db8cf2131239864b0c7cfeb1d7803a2234567d))
* **metrics:** baseline the job-status denominator, and correct the runbook ([d4b47ea](https://github.com/mctlhq/mctl-telegram/commit/d4b47ea4c560454d089d70400b8eacc9426a781f))
* **metrics:** give the two agent counters a zero baseline at startup ([b23f045](https://github.com/mctlhq/mctl-telegram/commit/b23f045575e5aa70788d9fda6491819af65c2b56))
* **metrics:** give the two agent counters a zero baseline at startup ([ced25a3](https://github.com/mctlhq/mctl-telegram/commit/ced25a3de6c9a5ce34998adac5e5c205555e1e03)), closes [#591](https://github.com/mctlhq/mctl-telegram/issues/591)
* **oauth:** judge a degraded family by its history, not by one signal ([769f056](https://github.com/mctlhq/mctl-telegram/commit/769f0562402937403ce94aec54e1ef2b40eddbb2))
* **oauth:** refuse a refresh whose grant degrades to no scopes ([85a3a21](https://github.com/mctlhq/mctl-telegram/commit/85a3a21f4335e148898093e4259c59b359249c44))
* **oauth:** refuse a refresh whose grant degrades to no scopes ([009df91](https://github.com/mctlhq/mctl-telegram/commit/009df917c0e3cbeb2cf43c3d4141d070d250b473)), closes [#584](https://github.com/mctlhq/mctl-telegram/issues/584)
* **oauth:** refuse legacy families the old handler already flattened ([87b0c4c](https://github.com/mctlhq/mctl-telegram/commit/87b0c4c14b6a1b203d658c390a170c3a3a22694c))


### Performance Improvements

* **oauth:** read the access tier only on the path that needs it ([680858f](https://github.com/mctlhq/mctl-telegram/commit/680858fee3e2a84a57867d5cd4321d6f8b3b5ffa))

## [0.62.3](https://github.com/mctlhq/mctl-telegram/compare/0.62.2...0.62.3) (2026-09-08)


### Bug Fixes

* **bridge:** close device revocation admission race ([985f03a](https://github.com/mctlhq/mctl-telegram/commit/985f03acedc1e5ed99d8f9f8a57f3f226b5f2883))
* **bridge:** preserve recovery token support with device binding ([2667c0c](https://github.com/mctlhq/mctl-telegram/commit/2667c0cd60ca1b69395be6d68dad7a1f42fc552e))
* **bridge:** require store-backed device binding ([9160785](https://github.com/mctlhq/mctl-telegram/commit/9160785df07be03e9ab0660f97781cd1a5b47b5a))
* close Local Bridge authorization gaps ([27e10f6](https://github.com/mctlhq/mctl-telegram/commit/27e10f624d57de7f04377a762b3b41b915e0651d))
* **mcp:** audit blocked pin attempts ([b45b48b](https://github.com/mctlhq/mctl-telegram/commit/b45b48b1d2bcdb73e388ff7d6b0f63c42c5883a2))
* **mcp:** enforce send consent for pinning ([4bcce32](https://github.com/mctlhq/mctl-telegram/commit/4bcce32e636ac8331da36fcd10b794ea9593655e))
* **oauth:** prevent scope expansion on refresh ([f25d46f](https://github.com/mctlhq/mctl-telegram/commit/f25d46f64d230a3b564b9f2d476b305e7d3b933d))
* **oauth:** reject refresh scope promotions ([88ffd4e](https://github.com/mctlhq/mctl-telegram/commit/88ffd4e75e6a1ca07bd97893bd51fcd51a9f457d))

## [0.62.2](https://github.com/mctlhq/mctl-telegram/compare/0.62.1...0.62.2) (2026-09-08)


### Bug Fixes

* **oauth:** allow local bridge oauth redirect ([4d25cf1](https://github.com/mctlhq/mctl-telegram/commit/4d25cf1c79c46423cdfc8bf1905fa5f8e6a7be22))

## [0.62.1](https://github.com/mctlhq/mctl-telegram/compare/0.62.0...0.62.1) (2026-09-07)


### Bug Fixes

* **db:** drop the never-written bridge_token_hash column ([#553](https://github.com/mctlhq/mctl-telegram/issues/553)) ([0ab6daa](https://github.com/mctlhq/mctl-telegram/commit/0ab6daadb272551817fc85c96e09606e71c79a8d))
* **local:** restrict Windows on-disk secrets with an explicit ACL ([#564](https://github.com/mctlhq/mctl-telegram/issues/564)) ([7c83145](https://github.com/mctlhq/mctl-telegram/commit/7c83145f4885a2e9f885e319a14aa63aa63cd2e4))

## [0.62.0](https://github.com/mctlhq/mctl-telegram/compare/0.61.0...0.62.0) (2026-09-06)


### Features

* **telegram:** bound send_media file_path to Local Bridge and add voice ([#543](https://github.com/mctlhq/mctl-telegram/issues/543)) ([4a2d81d](https://github.com/mctlhq/mctl-telegram/commit/4a2d81dd1e179e4045ab9af989ba2734cbd4aa8c))


### Bug Fixes

* **agent:** say when /mctl conversations is truncated ([#539](https://github.com/mctlhq/mctl-telegram/issues/539)) ([a5fe5f0](https://github.com/mctlhq/mctl-telegram/commit/a5fe5f07d298685d56d358b33f49777797573441))
* **auth:** declare Vary and no-store on the 401, and type the rejection reason ([#538](https://github.com/mctlhq/mctl-telegram/issues/538)) ([931616c](https://github.com/mctlhq/mctl-telegram/commit/931616ce36d7531d5728e8246ff090421eeb2a31))
* **oauth:** avoid mid-flight modeCheckFn write in mismatch test ([#545](https://github.com/mctlhq/mctl-telegram/issues/545)) ([9baf2a5](https://github.com/mctlhq/mctl-telegram/commit/9baf2a56573e8746f1d41482baea73cc0a16be0e))
* **oauth:** persist client tier after enable_access and add get_my_identity ([#540](https://github.com/mctlhq/mctl-telegram/issues/540)) ([c030ddf](https://github.com/mctlhq/mctl-telegram/commit/c030ddf96850ec01d59b134cd4ecd5a56c000049))
* **oauth:** surface identity-mismatch cleanup failure and detach its context ([#536](https://github.com/mctlhq/mctl-telegram/issues/536)) ([d19c91f](https://github.com/mctlhq/mctl-telegram/commit/d19c91f6cd2dfcfe8565c83ab61de8057a701735))
* **security:** remediate remaining audit-2026-08 items ([#542](https://github.com/mctlhq/mctl-telegram/issues/542)) ([8a3e812](https://github.com/mctlhq/mctl-telegram/commit/8a3e812c291545cead66a07aad686738bfe4a6c1))
* **web:** show connect page instead of JSON on /telegram/connect/manage ([#534](https://github.com/mctlhq/mctl-telegram/issues/534)) ([5918515](https://github.com/mctlhq/mctl-telegram/commit/5918515b1ec4775f7ffa07619c9a52b7b6786342))

## [0.61.0](https://github.com/mctlhq/mctl-telegram/compare/0.60.1...0.61.0) (2026-09-05)


### Features

* **agent-control:** address /mctl targets by [@username](https://github.com/username) or user:&lt;id&gt; and list conversations ([#513](https://github.com/mctlhq/mctl-telegram/issues/513)) ([4de7196](https://github.com/mctlhq/mctl-telegram/commit/4de71961a997217f7ecc0abad25b2085dd3711b9))
* **agents:** issue-400-admins-openclaw-bot-can-t-answer-who-is ([#511](https://github.com/mctlhq/mctl-telegram/issues/511)) ([567478c](https://github.com/mctlhq/mctl-telegram/commit/567478ce020910ce055e16be3c9e7516f3eeba2b))
* **agents:** issue-441-communication-agent-taken-over-conversat ([#507](https://github.com/mctlhq/mctl-telegram/issues/507)) ([e3a310b](https://github.com/mctlhq/mctl-telegram/commit/e3a310b728874362327421ac2600bad0bada0c1a))
* **agents:** issue-454-feat-local-accept-the-mcp-token-from-a-f ([#509](https://github.com/mctlhq/mctl-telegram/issues/509)) ([be20ca7](https://github.com/mctlhq/mctl-telegram/commit/be20ca7459f06cf98237ba52600025484ec1621a))
* **agents:** issue-487-audit-per-account-send-enabled-false-in ([#505](https://github.com/mctlhq/mctl-telegram/issues/505)) ([fbcc94b](https://github.com/mctlhq/mctl-telegram/commit/fbcc94b7bd984e431cd12b4fca16d7652d171bd0))


### Bug Fixes

* **control:** close the three remaining P3s from [#513](https://github.com/mctlhq/mctl-telegram/issues/513)'s review ([#523](https://github.com/mctlhq/mctl-telegram/issues/523)) ([7623cd5](https://github.com/mctlhq/mctl-telegram/commit/7623cd5b2d9bce880fbf551dd0b609be38fc6b38))
* **oauth:** refuse a hosted connect while a Local Bridge account is active ([#512](https://github.com/mctlhq/mctl-telegram/issues/512)) ([0c52d57](https://github.com/mctlhq/mctl-telegram/commit/0c52d5723fcdef790bfcae29a2c6ba9460c39810))

## [0.60.1](https://github.com/mctlhq/mctl-telegram/compare/0.60.0...0.60.1) (2026-09-04)


### Bug Fixes

* **local:** name the missing server when daemon starts with none configured ([#502](https://github.com/mctlhq/mctl-telegram/issues/502)) ([aff2025](https://github.com/mctlhq/mctl-telegram/commit/aff20251523d06472ea7bb372bb1156a2b1319f5))

## [0.60.0](https://github.com/mctlhq/mctl-telegram/compare/0.59.0...0.60.0) (2026-09-04)


### Features

* **agents:** issue-481-feat-local-bridge-device-registry-and-an ([#486](https://github.com/mctlhq/mctl-telegram/issues/486)) ([cc57eab](https://github.com/mctlhq/mctl-telegram/commit/cc57eab3f13ed33a34d166201462c4dfa45f8292))
* **agents:** issue-482-feat-local-bridge-self-service-device-ac ([#493](https://github.com/mctlhq/mctl-telegram/issues/493)) ([929a725](https://github.com/mctlhq/mctl-telegram/commit/929a725f4138f6a4e140050de12eb8b01cb5827e))
* **agents:** issue-483-feat-local-bridge-owner-send-consent-dev ([#494](https://github.com/mctlhq/mctl-telegram/issues/494)) ([4d78224](https://github.com/mctlhq/mctl-telegram/commit/4d78224c0a281e98349a0d2f27dc1ac5aabd6953))
* **agents:** issue-484-feat-local-bridge-local-activate-cli-dev ([#496](https://github.com/mctlhq/mctl-telegram/issues/496)) ([c055bf3](https://github.com/mctlhq/mctl-telegram/commit/c055bf3f128ce068eed0fef1aec658de23607493))
* **mcp:** report send-gate status without attempting a send ([#488](https://github.com/mctlhq/mctl-telegram/issues/488)) ([6cff90a](https://github.com/mctlhq/mctl-telegram/commit/6cff90af09435e67865a48a1dc2458db820e0373))


### Bug Fixes

* **bridge:** close Hub.Call lifecycle race ([#497](https://github.com/mctlhq/mctl-telegram/issues/497)) ([f750138](https://github.com/mctlhq/mctl-telegram/commit/f7501380dd57e20d1497699beb54d82984520b2e))
* **db:** revoking a Local Bridge device made it unre-registerable ([#490](https://github.com/mctlhq/mctl-telegram/issues/490)) ([1db3cb2](https://github.com/mctlhq/mctl-telegram/commit/1db3cb2379bbee92ebf58cc1b6b2e172b60578a3))
* **release:** open release PRs with an App token, not GITHUB_TOKEN ([#498](https://github.com/mctlhq/mctl-telegram/issues/498)) ([3fd7810](https://github.com/mctlhq/mctl-telegram/commit/3fd78105a306ed6b3d9698a3f8054a27fa98a1e8))

## [0.59.0](https://github.com/mctlhq/mctl-telegram/compare/0.58.0...0.59.0) (2026-09-03)


### Features

* **agents:** issue-472-fix-security-a-minted-worker-token-canno ([#474](https://github.com/mctlhq/mctl-telegram/issues/474)) ([ad86a65](https://github.com/mctlhq/mctl-telegram/commit/ad86a6557780c2261a613fd2d7eb53573ff53da0))
* **mcp:** mint_worker_token, and one mint policy behind both transports ([#478](https://github.com/mctlhq/mctl-telegram/issues/478)) ([78da323](https://github.com/mctlhq/mctl-telegram/commit/78da3235d4bdb742219de47987ec810c41e81e34))
* **web:** publish the Local Bridge guide at /docs/local-bridge ([#480](https://github.com/mctlhq/mctl-telegram/issues/480)) ([b4a009f](https://github.com/mctlhq/mctl-telegram/commit/b4a009fb21d17e5ec645996999c81c30f3dc7515))


### Bug Fixes

* **alerts:** MctlBridgeDaemonsFlapping watched a signal that could not fire ([#475](https://github.com/mctlhq/mctl-telegram/issues/475)) ([7d964f1](https://github.com/mctlhq/mctl-telegram/commit/7d964f1c809e3f99b99d9ff00d16e9554c95a16a))

## [0.58.0](https://github.com/mctlhq/mctl-telegram/compare/0.57.0...0.58.0) (2026-09-02)


### Features

* **agents:** issue-466-fix-server-retry-the-initial-database-co ([#469](https://github.com/mctlhq/mctl-telegram/issues/469)) ([55b394f](https://github.com/mctlhq/mctl-telegram/commit/55b394fdc7c65623dfe4402fa46c4518d192b554))
* **agents:** issue-468-feat-bridge-make-local-mode-a-first-clas ([#471](https://github.com/mctlhq/mctl-telegram/issues/471)) ([1539379](https://github.com/mctlhq/mctl-telegram/commit/15393798ad1a83f4ca1e313efdd3ff638c02f470))

## [0.57.0](https://github.com/mctlhq/mctl-telegram/compare/0.56.0...0.57.0) (2026-09-02)


### Features

* **agents:** issue-459-feat-workertoken-mint-local-bridge-token ([#463](https://github.com/mctlhq/mctl-telegram/issues/463)) ([ffd053c](https://github.com/mctlhq/mctl-telegram/commit/ffd053caf94144001516589dd6529882edbd6925))

## [0.56.0](https://github.com/mctlhq/mctl-telegram/compare/0.55.1...0.56.0) (2026-09-02)


### Features

* **agents:** issue-458-feat-mcp-set-account-mode-so-enabling-lo ([#460](https://github.com/mctlhq/mctl-telegram/issues/460)) ([23079e0](https://github.com/mctlhq/mctl-telegram/commit/23079e0e9a4d7bc9f39d0df09aae87822c30d30c))


### Bug Fixes

* **mcp:** audit refused set_account_mode calls ([#462](https://github.com/mctlhq/mctl-telegram/issues/462)) ([f698db2](https://github.com/mctlhq/mctl-telegram/commit/f698db26934a10ffb670e35301fe68a605b4b1c5))

## [0.55.1](https://github.com/mctlhq/mctl-telegram/compare/0.55.0...0.55.1) (2026-09-02)


### Bug Fixes

* **local:** set the umask at startup and stamp the real version ([#453](https://github.com/mctlhq/mctl-telegram/issues/453)) ([0039b63](https://github.com/mctlhq/mctl-telegram/commit/0039b63b2c0a0f1df368d41b0e637aa08057c6da))

## [0.55.0](https://github.com/mctlhq/mctl-telegram/compare/0.54.0...0.55.0) (2026-09-01)


### Features

* **local:** let the daemon start unattended ([#450](https://github.com/mctlhq/mctl-telegram/issues/450)) ([d951571](https://github.com/mctlhq/mctl-telegram/commit/d9515713326bf8160a18e3eaed9eb601a8e5ecab))
* **release:** publish mctl-telegram-local binaries with each release ([a14d70e](https://github.com/mctlhq/mctl-telegram/commit/a14d70e6f505104bf90cb48ecd50f5cee373df69))


### Bug Fixes

* **local:** build the SQLite DSN as a URI instead of concatenating ([bf6cea7](https://github.com/mctlhq/mctl-telegram/commit/bf6cea779fadfb00e9d0a7bbd35a1bbbde1447f9))
* **local:** require a separator after the drive letter ([07474fb](https://github.com/mctlhq/mctl-telegram/commit/07474fba861f80cb1b99d0ce50d537f91accecbe))

## [0.54.0](https://github.com/mctlhq/mctl-telegram/compare/0.53.0...0.54.0) (2026-09-01)


### Features

* **agents:** issue-426-boot-guard-refuse-to-start-in-local-dev ([616659f](https://github.com/mctlhq/mctl-telegram/commit/616659f804a676a0ba7c2910981cc631164b260c))
* **agents:** issue-427-ssrf-block-cgnat-100-64-0-0-10-in-isdisa ([786f0a6](https://github.com/mctlhq/mctl-telegram/commit/786f0a671db7f6c05753c15a37176bdf9e8f1709))
* **canary:** let the canary renew its own bearer token ([#424](https://github.com/mctlhq/mctl-telegram/issues/424)) ([d055366](https://github.com/mctlhq/mctl-telegram/commit/d05536672fde21a4d747ed44c6f9070bdede607c))


### Bug Fixes

* address review findings ([5491796](https://github.com/mctlhq/mctl-telegram/commit/5491796033628e33ab0092b0fe76363c12cc3fcc))
* address review findings ([29317c0](https://github.com/mctlhq/mctl-telegram/commit/29317c05f92ff597d43fa7ec8d0d5c9e1cf2cf8a))
* **agent:** stop appending the disclosure twice ([#430](https://github.com/mctlhq/mctl-telegram/issues/430)) ([4ea8259](https://github.com/mctlhq/mctl-telegram/commit/4ea82599bee8053e84658fd1df6b63f9d3882ed1))
* **docs:** name the real flood-wait metric and allow derived series ([456fc51](https://github.com/mctlhq/mctl-telegram/commit/456fc516d938445c00cca02cb3fcca1df9f7da6e))

## [0.53.0](https://github.com/mctlhq/mctl-telegram/compare/0.52.1...0.53.0) (2026-08-24)


### Features

* **canary:** report how much life the bearer token has left ([ed6d73d](https://github.com/mctlhq/mctl-telegram/commit/ed6d73df5a2260609c75f8d3e935b95a7c33ac2e))


### Bug Fixes

* **canary:** tolerate re-registration and cover the happy path ([67060dc](https://github.com/mctlhq/mctl-telegram/commit/67060dcdf770c6d8deed0991be35731848299eb6))

## [0.52.1](https://github.com/mctlhq/mctl-telegram/compare/0.52.0...0.52.1) (2026-08-24)


### Bug Fixes

* **oauth:** keep refresh rotation grace window at 1m, lock in reuse semantics ([#401](https://github.com/mctlhq/mctl-telegram/issues/401)) ([8f54e47](https://github.com/mctlhq/mctl-telegram/commit/8f54e47c6164a3586b1c44b5da4650675e2a1a01))

## [0.52.0](https://github.com/mctlhq/mctl-telegram/compare/0.51.0...0.52.0) (2026-08-24)


### Features

* **agents:** issue-399-oauth-no-way-to-revoke-an-issued-access ([84812cc](https://github.com/mctlhq/mctl-telegram/commit/84812cc0e54112aacf4d879ec1d59812b7f2e505))
* **agents:** issue-412-read-only-mcp-jwt ([#414](https://github.com/mctlhq/mctl-telegram/issues/414)) ([6627cf0](https://github.com/mctlhq/mctl-telegram/commit/6627cf034bdda94221d5bc0d8abb4dd90140441a))
* **agents:** issue-413-ttl-idle-ttl-identity ([#417](https://github.com/mctlhq/mctl-telegram/issues/417)) ([a2bcd41](https://github.com/mctlhq/mctl-telegram/commit/a2bcd41a733c3181dab17ea26c17a14f60c83ff8))

## [0.51.0](https://github.com/mctlhq/mctl-telegram/compare/0.50.1...0.51.0) (2026-08-23)


### Features

* **session:** exempt named identities from the absolute session TTL ([ed1ad65](https://github.com/mctlhq/mctl-telegram/commit/ed1ad6503af4c04ccbb85d8b65f4ad49688f67c2))


### Bug Fixes

* **session:** keep exempt rows out of the Migrate backfill ([b9e4739](https://github.com/mctlhq/mctl-telegram/commit/b9e47397ea5d62260436fea3f63ad4bf908e4409))

## [0.50.1](https://github.com/mctlhq/mctl-telegram/compare/0.50.0...0.50.1) (2026-08-18)


### Bug Fixes

* **config:** cap OAUTH_ACCESS_TOKEN_TTL ([#398](https://github.com/mctlhq/mctl-telegram/issues/398)) ([78b3fc6](https://github.com/mctlhq/mctl-telegram/commit/78b3fc62d28684aae47d6b23c664214fe38c00e2))
* **mcp:** prioritize DMs in unread fetch and set last_message_date ([#396](https://github.com/mctlhq/mctl-telegram/issues/396)) ([dca0996](https://github.com/mctlhq/mctl-telegram/commit/dca0996d822b17e6abb172cff9f8b48602117e46))

## [0.50.0](https://github.com/mctlhq/mctl-telegram/compare/0.49.0...0.50.0) (2026-08-16)


### Features

* **oauth:** make the implicit-host allowlist configurable ([#394](https://github.com/mctlhq/mctl-telegram/issues/394)) ([3513176](https://github.com/mctlhq/mctl-telegram/commit/35131762a926aab167ebd84f316b9d7e8dd51f6a))

## [0.49.0](https://github.com/mctlhq/mctl-telegram/compare/0.48.0...0.49.0) (2026-08-15)


### Features

* **ui:** Onest, terracotta default, remove accent picker ([b54ef4d](https://github.com/mctlhq/mctl-telegram/commit/b54ef4dc299e06da2ff76f03a6cae348fa868693))
* **ui:** remove the header accent color picker ([2b63717](https://github.com/mctlhq/mctl-telegram/commit/2b637179a1ae5076d784f0ed1518a324db6e40ad))


### Bug Fixes

* replace leftover cyan local favicon with terracotta T ([a6882cf](https://github.com/mctlhq/mctl-telegram/commit/a6882cfdd9376fb81b3d076c5a63928b45fe9b30))
* replace leftover cyan local favicon with terracotta T ([7655beb](https://github.com/mctlhq/mctl-telegram/commit/7655beb295bf02dfcceb65ef6df298d0aa9f21da))

## [0.48.0](https://github.com/mctlhq/mctl-telegram/compare/0.47.0...0.48.0) (2026-08-15)


### Features

* **ui:** load the telegram favicon from the design CDN ([e467a45](https://github.com/mctlhq/mctl-telegram/commit/e467a458013704172c055d2f485e245d2bf09cdc))
* **ui:** load the telegram favicon from the design CDN ([fd1a27c](https://github.com/mctlhq/mctl-telegram/commit/fd1a27c61c92367cac02b837894fd9b9626ee701))


### Bug Fixes

* cache-bust the CDN telegram favicon ([dc321e0](https://github.com/mctlhq/mctl-telegram/commit/dc321e0f2bb4b03d46ebe84e0a6f828b60fb8156))

## [0.47.0](https://github.com/mctlhq/mctl-telegram/compare/0.46.0...0.47.0) (2026-08-14)


### Features

* **agent:** add TEST-ONLY crash-after-reserve hook for the random_id drill ([2b519dd](https://github.com/mctlhq/mctl-telegram/commit/2b519dda08710f4373b0d78744fda0b9740e4560))
* **agent:** add TEST-ONLY crash-after-reserve hook for the random_id drill ([51b7215](https://github.com/mctlhq/mctl-telegram/commit/51b7215eb23dffcf198cd20a2a273e800385d25e))
* **db:** use display name as fallback for telegram_username ([545b572](https://github.com/mctlhq/mctl-telegram/commit/545b5723d4c93b31620ebc7c89e810a79d395bcb))
* **db:** use display name as fallback for telegram_username ([19fdc52](https://github.com/mctlhq/mctl-telegram/commit/19fdc52a6435a2143a2b62f50c19b59300f37952))
* **docs:** add context7.json configuration for AI search indexer ([61f7090](https://github.com/mctlhq/mctl-telegram/commit/61f70904c9acc24510f2a2f48666a692dbf71d68))
* **docs:** add context7.json configuration for AI search indexer ([d0fd962](https://github.com/mctlhq/mctl-telegram/commit/d0fd962a0a72fe78473a7b4f956d7bd491e085f2))


### Bug Fixes

* **agent:** stop trusting msg.Out for Saved Messages live-push commands ([a49a0b9](https://github.com/mctlhq/mctl-telegram/commit/a49a0b9570e9544f619a3a339bf756fa6664aa78))
* **agent:** stop trusting msg.Out for Saved Messages live-push commands ([59c0ec4](https://github.com/mctlhq/mctl-telegram/commit/59c0ec4d9bfe659a6be635a980d50d6fdd5434a5))
* **auth:** emit WWW-Authenticate resource_metadata on invalid token ([170002a](https://github.com/mctlhq/mctl-telegram/commit/170002ae8f6f4564ed8bca540756345d5eea06b4))
* **auth:** emit WWW-Authenticate resource_metadata on invalid token ([b27f706](https://github.com/mctlhq/mctl-telegram/commit/b27f7060a3cb90a54f6b781939d0163cfedeb0bb))
* **oauth:** reject userinfo and backslash in implicit redirect URIs ([#377](https://github.com/mctlhq/mctl-telegram/issues/377)) ([dba713e](https://github.com/mctlhq/mctl-telegram/commit/dba713ee767d2490c44d963e55d704a52f29675a))

## [0.46.0](https://github.com/mctlhq/mctl-telegram/compare/0.45.0...0.46.0) (2026-07-31)


### Features

* **agent:** add bounded C1 validation controls ([#317](https://github.com/mctlhq/mctl-telegram/issues/317)) ([925b67f](https://github.com/mctlhq/mctl-telegram/commit/925b67f3561ff27240fc35f96deb6d395612c858))
* **agentapi:** admin-scoped PUT /api/admin/agent/profile ([#315](https://github.com/mctlhq/mctl-telegram/issues/315)) ([ca3deb4](https://github.com/mctlhq/mctl-telegram/commit/ca3deb48b2936209f8261a9af1e3eb2a39c9e105))
* **agent:** store tenant owner profiles encrypted ([#328](https://github.com/mctlhq/mctl-telegram/issues/328)) ([061933b](https://github.com/mctlhq/mctl-telegram/commit/061933b261410bc45aa85ed57930814ceaaf94ab))


### Bug Fixes

* **agent-worker:** suppress adversarial prompt echoes ([c5900eb](https://github.com/mctlhq/mctl-telegram/commit/c5900eb2f1c0c912fc3d56f36e5b1f386eaf806d))
* **agent-worker:** suppress adversarial prompt echoes ([ddc1686](https://github.com/mctlhq/mctl-telegram/commit/ddc1686c8c2021fe5d1376feb7b173805892041f))
* **agent:** bind job completion to durable result ([#331](https://github.com/mctlhq/mctl-telegram/issues/331)) ([c2fcf32](https://github.com/mctlhq/mctl-telegram/commit/c2fcf327e1328b405c83a52ab97d50a7fb290d59))
* **agent:** claim jobs with POST ([#327](https://github.com/mctlhq/mctl-telegram/issues/327)) ([314b759](https://github.com/mctlhq/mctl-telegram/commit/314b759c6ef71997896ed6c4141c0ff665945c1d))
* **agent:** poll Saved Messages commands from history ([#319](https://github.com/mctlhq/mctl-telegram/issues/319)) ([c66ae91](https://github.com/mctlhq/mctl-telegram/commit/c66ae9168fba0a54b2e5ec7070199fc4d87938dc))
* **agent:** protect approval codes at rest ([#326](https://github.com/mctlhq/mctl-telegram/issues/326)) ([54f0aab](https://github.com/mctlhq/mctl-telegram/commit/54f0aabf26baed84729898734d74ee080a83c85a))
* **agent:** saved-history poller must not gate on msg.Out ([#322](https://github.com/mctlhq/mctl-telegram/issues/322)) ([ea04c8f](https://github.com/mctlhq/mctl-telegram/commit/ea04c8fd387e87fc993a91a86dea0db58936e31f))
* **agent:** verify durable MCP job completion ([#316](https://github.com/mctlhq/mctl-telegram/issues/316)) ([d92939d](https://github.com/mctlhq/mctl-telegram/commit/d92939dcafa68bce70f0dd99f7deaa87245e95e1))
* **ci:** fail incomplete Claude reviews ([#323](https://github.com/mctlhq/mctl-telegram/issues/323)) ([2acc457](https://github.com/mctlhq/mctl-telegram/commit/2acc457baab81439e95249d7a0ad1c929116cc32))
* **oauth:** complete RFC 9728 discovery and fix scope metadata drift ([#345](https://github.com/mctlhq/mctl-telegram/issues/345)) ([6e2970b](https://github.com/mctlhq/mctl-telegram/commit/6e2970bc09f9b80c2209743f9c5754db1bbc8556))
* **oauth:** recover refresh-token rotation races instead of failing them ([#343](https://github.com/mctlhq/mctl-telegram/issues/343)) ([355cb96](https://github.com/mctlhq/mctl-telegram/commit/355cb965b37795957fabc3060b54d4dab48f3bbf))
* **telegram:** retire duplicated auth sessions ([#324](https://github.com/mctlhq/mctl-telegram/issues/324)) ([0438490](https://github.com/mctlhq/mctl-telegram/commit/0438490d2e2bbf680e2891dce997ec2637378502))

## [0.45.0](https://github.com/mctlhq/mctl-telegram/compare/0.44.1...0.45.0) (2026-07-30)


### Features

* **agent-worker:** add /livez /readyz health endpoints ([#312](https://github.com/mctlhq/mctl-telegram/issues/312)) ([665a83d](https://github.com/mctlhq/mctl-telegram/commit/665a83dc11a35350287485344f478c725459d592))
* **agent:** add bounded C1 validation controls ([#317](https://github.com/mctlhq/mctl-telegram/issues/317)) ([925b67f](https://github.com/mctlhq/mctl-telegram/commit/925b67f3561ff27240fc35f96deb6d395612c858))
* **agent:** agent-facing HTTP surface /api/agent/v1 (A-PR6) ([#306](https://github.com/mctlhq/mctl-telegram/issues/306)) ([c4864f6](https://github.com/mctlhq/mctl-telegram/commit/c4864f67c04aec6a958a2ce71c2b3449589061ac))
* **agentapi:** admin-scoped PUT /api/admin/agent/profile ([#315](https://github.com/mctlhq/mctl-telegram/issues/315)) ([ca3deb4](https://github.com/mctlhq/mctl-telegram/commit/ca3deb48b2936209f8261a9af1e3eb2a39c9e105))
* **agent:** headless worker for the communication agent (A-PR8, Option C) ([#308](https://github.com/mctlhq/mctl-telegram/issues/308)) ([98b338e](https://github.com/mctlhq/mctl-telegram/commit/98b338ecfb0e98d341bef89ca537b5e4daa50fe4))
* **agents:** add opt-in flag for auto-fetching media ([#295](https://github.com/mctlhq/mctl-telegram/issues/295)) ([f2d8cce](https://github.com/mctlhq/mctl-telegram/commit/f2d8ccea46cd2b1f2f07b92d47671f71da692525))
* **agent:** saved-messages control plane, executor, owner profile (A-PR7) ([#307](https://github.com/mctlhq/mctl-telegram/issues/307)) ([33311bf](https://github.com/mctlhq/mctl-telegram/commit/33311bf1ab3cccff3c58f676d3b427e3ee8343e0))
* **agent:** store tenant owner profiles encrypted ([#328](https://github.com/mctlhq/mctl-telegram/issues/328)) ([061933b](https://github.com/mctlhq/mctl-telegram/commit/061933b261410bc45aa85ed57930814ceaaf94ab))
* **docker:** add dedicated agent-worker runtime image ([#313](https://github.com/mctlhq/mctl-telegram/issues/313)) ([afe5823](https://github.com/mctlhq/mctl-telegram/commit/afe58231f2aa64b95808aeb43f35717f096caaff))


### Bug Fixes

* **agent-worker:** bind the health listener synchronously, not on a timer ([#314](https://github.com/mctlhq/mctl-telegram/issues/314)) ([cdadc2c](https://github.com/mctlhq/mctl-telegram/commit/cdadc2cf993cbb2661899407f8f7753d1e03529e))
* **agent-worker:** suppress adversarial prompt echoes ([c5900eb](https://github.com/mctlhq/mctl-telegram/commit/c5900eb2f1c0c912fc3d56f36e5b1f386eaf806d))
* **agent-worker:** suppress adversarial prompt echoes ([ddc1686](https://github.com/mctlhq/mctl-telegram/commit/ddc1686c8c2021fe5d1376feb7b173805892041f))
* **agent:** bind job completion to durable result ([#331](https://github.com/mctlhq/mctl-telegram/issues/331)) ([c2fcf32](https://github.com/mctlhq/mctl-telegram/commit/c2fcf327e1328b405c83a52ab97d50a7fb290d59))
* **agent:** claim jobs with POST ([#327](https://github.com/mctlhq/mctl-telegram/issues/327)) ([314b759](https://github.com/mctlhq/mctl-telegram/commit/314b759c6ef71997896ed6c4141c0ff665945c1d))
* **agent:** close remaining policy gaps and sent-marker gap from [#290](https://github.com/mctlhq/mctl-telegram/issues/290)/[#299](https://github.com/mctlhq/mctl-telegram/issues/299) ([#304](https://github.com/mctlhq/mctl-telegram/issues/304)) ([cb544ce](https://github.com/mctlhq/mctl-telegram/commit/cb544cecda3e0d5aa80511e9faa9e15d8f37042f))
* **agent:** poll Saved Messages commands from history ([#319](https://github.com/mctlhq/mctl-telegram/issues/319)) ([c66ae91](https://github.com/mctlhq/mctl-telegram/commit/c66ae9168fba0a54b2e5ec7070199fc4d87938dc))
* **agent:** protect approval codes at rest ([#326](https://github.com/mctlhq/mctl-telegram/issues/326)) ([54f0aab](https://github.com/mctlhq/mctl-telegram/commit/54f0aabf26baed84729898734d74ee080a83c85a))
* **agent:** saved-history poller must not gate on msg.Out ([#322](https://github.com/mctlhq/mctl-telegram/issues/322)) ([ea04c8f](https://github.com/mctlhq/mctl-telegram/commit/ea04c8fd387e87fc993a91a86dea0db58936e31f))
* **agent:** verify durable MCP job completion ([#316](https://github.com/mctlhq/mctl-telegram/issues/316)) ([d92939d](https://github.com/mctlhq/mctl-telegram/commit/d92939dcafa68bce70f0dd99f7deaa87245e95e1))
* **ci:** dedupe claude-review runs and drop blind fallback retry ([#309](https://github.com/mctlhq/mctl-telegram/issues/309)) ([e9e3db1](https://github.com/mctlhq/mctl-telegram/commit/e9e3db1c6bc2d9ecad61437ff71390ff965e7f1f))
* **ci:** fail incomplete Claude reviews ([#323](https://github.com/mctlhq/mctl-telegram/issues/323)) ([2acc457](https://github.com/mctlhq/mctl-telegram/commit/2acc457baab81439e95249d7a0ad1c929116cc32))
* **ci:** preserve zero diff-line count in Claude review ([#291](https://github.com/mctlhq/mctl-telegram/issues/291)) ([5133a87](https://github.com/mctlhq/mctl-telegram/commit/5133a87d734cf5c2932096cfca1cbb5e7838fea3))
* **db:** add job_leads.job_id via idempotent ALTER, not inline CREATE TABLE ([#310](https://github.com/mctlhq/mctl-telegram/issues/310)) ([e4e7928](https://github.com/mctlhq/mctl-telegram/commit/e4e792857ea8a441183ac376d9cbbc0370d2cf45))
* **oauth:** recover refresh-token rotation races instead of failing them ([#343](https://github.com/mctlhq/mctl-telegram/issues/343)) ([355cb96](https://github.com/mctlhq/mctl-telegram/commit/355cb965b37795957fabc3060b54d4dab48f3bbf))
* **telegram:** retire duplicated auth sessions ([#324](https://github.com/mctlhq/mctl-telegram/issues/324)) ([0438490](https://github.com/mctlhq/mctl-telegram/commit/0438490d2e2bbf680e2891dce997ec2637378502))

## [0.44.1](https://github.com/mctlhq/mctl-telegram/compare/0.44.0...0.44.1) (2026-07-20)


### Bug Fixes

* **web:** align landing privacy claims with agent storage ([#301](https://github.com/mctlhq/mctl-telegram/issues/301)) ([e7662e1](https://github.com/mctlhq/mctl-telegram/commit/e7662e13680c64a80a2c56442755426060359a03))

## [0.44.0](https://github.com/mctlhq/mctl-telegram/compare/0.43.0...0.44.0) (2026-07-20)


### Features

* add edit, delete, forward, search, and react message tools ([cf6ba2d](https://github.com/mctlhq/mctl-telegram/commit/cf6ba2d5dd392f6376fcddc0045e01c883e0436a))
* **agent:** add server-side policy engine ([#290](https://github.com/mctlhq/mctl-telegram/issues/290)) ([edbf4aa](https://github.com/mctlhq/mctl-telegram/commit/edbf4aa0cc4f4b0e70bfe1c580a7e6be115c6cd1))
* **agent:** incoming update listener ([#299](https://github.com/mctlhq/mctl-telegram/issues/299)) ([c48559f](https://github.com/mctlhq/mctl-telegram/commit/c48559f9b55fdb838a0479d3a95f7e3f65982575))
* **agents:** issue-282-get-media-single-shot-confirmation-consu ([af7a024](https://github.com/mctlhq/mctl-telegram/commit/af7a024522f23896735be98cdc91a76aad8718ff))
* **agents:** issue-287-add-send-media-mcp-tool-for-photo-video ([#293](https://github.com/mctlhq/mctl-telegram/issues/293)) ([c8ce74e](https://github.com/mctlhq/mctl-telegram/commit/c8ce74ed7db76149e57a1c5b871665ab53d4b50d))
* **db:** agent domain schema and repos for the communication agent ([#286](https://github.com/mctlhq/mctl-telegram/issues/286)) ([4d574ec](https://github.com/mctlhq/mctl-telegram/commit/4d574ecdb05069bb41bd0fd22e2d4fb9485bafa4))
* **db:** durable agent job queue with claim, retry, and dead-letter ([#288](https://github.com/mctlhq/mctl-telegram/issues/288)) ([d124c00](https://github.com/mctlhq/mctl-telegram/commit/d124c00dbfdca9eef9af9f17f625f241ec21bec7))
* **telegram:** pinned pool entries with agent update handlers ([#289](https://github.com/mctlhq/mctl-telegram/issues/289)) ([4b01a56](https://github.com/mctlhq/mctl-telegram/commit/4b01a5623838b971333e753f79bd86273eb0b6c1))
* **web:** reorient landing for non-technical users ([cde493f](https://github.com/mctlhq/mctl-telegram/commit/cde493fb99c397f7fafbe81f450e82b67fbb18f2))


### Bug Fixes

* **local-bridge:** defer get_media confirmation teardown until download completes ([6b27897](https://github.com/mctlhq/mctl-telegram/commit/6b27897f990590a273ca69dfe2f04da71959753f))
* **mcp:** collapse expired-identity leak, skip in-flight in sweep, delete stale media refs ([d697c19](https://github.com/mctlhq/mctl-telegram/commit/d697c19d9ed9f9602023d086d2aed341a293ded7))
* **mcp:** defer get_media confirmation teardown until download completes ([b72a88b](https://github.com/mctlhq/mctl-telegram/commit/b72a88bd3db846a1ffdb63f68ce1564a1213727f))
* **mcp:** make Claim's in-flight check win over expiry, burn token on wrong-user/mismatch ([4bda81e](https://github.com/mctlhq/mctl-telegram/commit/4bda81ee83f31dec7142274297a7e3ed3872b60a))
* **mcp:** survive cancellation on get_media, classify wrong-user during in-flight ([fbdbbbe](https://github.com/mctlhq/mctl-telegram/commit/fbdbbbe4b1ed22fce01a49c60c490ff9d3def3a1))
* **mcp:** verify peer ownership before non-channel delete, cost forward rate-limit by batch size ([60b6422](https://github.com/mctlhq/mctl-telegram/commit/60b6422ff938e37aa880bfd2a3d452c302f072bb))
* **oauth:** auto-persist tier=client to DB on sign-in when AUTO_APPROVE_CLIENTS=true ([0083bea](https://github.com/mctlhq/mctl-telegram/commit/0083beab909f3a6b9968a11cb4615f0949878b9b))
* **oauth:** make GetAccessTier best-effort, add DB materialization tests ([01d0338](https://github.com/mctlhq/mctl-telegram/commit/01d03387ea5357c2b18f894cc89aabd580276551))

## [0.43.0](https://github.com/mctlhq/mctl-telegram/compare/0.42.0...0.43.0) (2026-07-14)


### Features

* **telegram:** add before_id pagination to get_messages with a raw-page cursor ([#280](https://github.com/mctlhq/mctl-telegram/issues/280)) ([1f1dcad](https://github.com/mctlhq/mctl-telegram/commit/1f1dcadaff1efc7ff80ee4d4e70f183c6e7385c4))
* **telegram:** surface media metadata and add prepare_get_media/get_media tools ([#279](https://github.com/mctlhq/mctl-telegram/issues/279)) ([3470292](https://github.com/mctlhq/mctl-telegram/commit/34702923bb8e51c6ccf997a13b3ef47e66e85b61))


### Bug Fixes

* **ci:** detect claude-review SDK failure the outcome field misses ([9452f1a](https://github.com/mctlhq/mctl-telegram/commit/9452f1ae404985a49d985d49077b1b1d00061779))
* **ci:** detect claude-review SDK failure the outcome field misses ([982098c](https://github.com/mctlhq/mctl-telegram/commit/982098ce6b374454957c48306e54d4d659f079b5))
* **ci:** upgrade Go toolchain to 1.26.5 ([fae73e3](https://github.com/mctlhq/mctl-telegram/commit/fae73e3ba2af998e4e15d1b21ad677c75cbbaa51))
* **docs:** address submission accuracy review ([1717631](https://github.com/mctlhq/mctl-telegram/commit/1717631d3aae06153e1d4ca0e22ac1a15765fe1f))

## [0.42.0](https://github.com/mctlhq/mctl-telegram/compare/0.41.2...0.42.0) (2026-07-03)


### Features

* **web:** refresh demo walkthrough ([4071b55](https://github.com/mctlhq/mctl-telegram/commit/4071b555d7d6e8a9270949837ff38fe0b264aa6a))
* **web:** refresh demo walkthrough ([95df6f3](https://github.com/mctlhq/mctl-telegram/commit/95df6f3213ef852ce1b44e79b4f8c3748d01fa12))


### Bug Fixes

* **mcp:** mark admin tool telegram_id/tier params as required ([#272](https://github.com/mctlhq/mctl-telegram/issues/272)) ([0166fca](https://github.com/mctlhq/mctl-telegram/commit/0166fcab3068028c88f550d99251e74e1fad2a24))
* **mcp:** redact telegram login secrets ([98912ab](https://github.com/mctlhq/mctl-telegram/commit/98912abe44b193f307d0e1c167b5904fadba852f))
* **mcp:** redact telegram login secrets ([343cd77](https://github.com/mctlhq/mctl-telegram/commit/343cd770541eb0e5e08d97834d52e1e218b6687b))

## [0.41.2](https://github.com/mctlhq/mctl-telegram/compare/0.41.1...0.41.2) (2026-06-04)


### Bug Fixes

* **mcp:** block disconnect/delete for demo reviewer identity ([#260](https://github.com/mctlhq/mctl-telegram/issues/260)) ([a5a4c3d](https://github.com/mctlhq/mctl-telegram/commit/a5a4c3df86120d8b5a20648ac77184d6a0419ef7))

## [0.41.1](https://github.com/mctlhq/mctl-telegram/compare/0.41.0...0.41.1) (2026-05-30)


### Bug Fixes

* **telegram:** skip min peers when seeding peer cache ([#254](https://github.com/mctlhq/mctl-telegram/issues/254)) ([70e44e2](https://github.com/mctlhq/mctl-telegram/commit/70e44e2383903286595938ad3e54f9a38e5e8573))

## [0.41.0](https://github.com/mctlhq/mctl-telegram/compare/0.40.0...0.41.0) (2026-05-30)


### Features

* add fileutil.Allowed path sandbox guard ([5fed725](https://github.com/mctlhq/mctl-telegram/commit/5fed7253620e3b4f8639c66a50e32a48f61e7f2c))
* add MCP_TOOL_FILTER env var to expose only read-only tools ([2cc30c7](https://github.com/mctlhq/mctl-telegram/commit/2cc30c71fde551afd108127dc0314a5e4657cffd))
* add QR code login to cmd/login via --qr flag ([1e4af94](https://github.com/mctlhq/mctl-telegram/commit/1e4af947c837167d3b3e55c529d14ac3c9b7df3f))
* **mcp:** add connected_via to list_telegram_identities ([3de32fd](https://github.com/mctlhq/mctl-telegram/commit/3de32fd4faeaa5879a68c1b53e696d484e2ff5e4))
* **mcp:** add Origin-header validation and Claude connector submission prep ([b687bfd](https://github.com/mctlhq/mctl-telegram/commit/b687bfdd422998b4afb13adf6be94bbebe796e03))
* **mcp:** mark user read tools readOnly for Claude auto-permissions ([4b707d4](https://github.com/mctlhq/mctl-telegram/commit/4b707d4d02d3b1d404f03f10a8b40c8022032571))
* sanitize Telegram message content before MCP wrapping ([606b762](https://github.com/mctlhq/mctl-telegram/commit/606b762f529545b351293fea980a14b1bb4c181c))
* **telegram:** add api_id-wide rate limit and login floodwait ([f341f6f](https://github.com/mctlhq/mctl-telegram/commit/f341f6f8742cc89ab17926eeb5bce560bf46325d))
* **ui:** polish frontend — SVG icons, hero glow, entrance animations ([6036d97](https://github.com/mctlhq/mctl-telegram/commit/6036d97f92d124d4f7ac9706b2fd1516b0c3104e))


### Bug Fixes

* **auth:** remove telegram:bot_access scope from OIDC login ([6d38cd9](https://github.com/mctlhq/mctl-telegram/commit/6d38cd913ff5a8132725eea13253f60306037c5b))
* **config:** address P3 review nits on OriginGuard ([6401be0](https://github.com/mctlhq/mctl-telegram/commit/6401be0db237a343fa5f798f00af7d320010aae3))
* **db:** add migration for oauth_refresh_tokens.client_name; test revoked token ([5ae4f72](https://github.com/mctlhq/mctl-telegram/commit/5ae4f72d810bcb71b109a6a3841162b9c166c225))
* **db:** denormalize client_name onto oauth_refresh_tokens; add connected_via test ([3cb136e](https://github.com/mctlhq/mctl-telegram/commit/3cb136ee18f2d77a3954e0ae27cdb53cd1b94c04))
* **fileutil:** deny broken symlinks in Allowed path sandbox ([182abeb](https://github.com/mctlhq/mctl-telegram/commit/182abeb99536be22c9078bb41a80ee374968515f))
* **fileutil:** deny intermediate broken symlinks in realPath parent-walk loop ([41b4f82](https://github.com/mctlhq/mctl-telegram/commit/41b4f82c1f33a30d0a81ff97ee78e9537f938ac1))
* **fileutil:** skip empty-string roots to prevent silent CWD expansion ([d2f6388](https://github.com/mctlhq/mctl-telegram/commit/d2f638893b19ef9ee996c117591549b8878d17d0))
* **login:** wire Migrate callback and reject --phone+--qr combination ([bc70eaf](https://github.com/mctlhq/mctl-telegram/commit/bc70eaf01c7aa9b0703e55d564cfec23d3c700e0))
* **mcp:** guard From and PeerTitle against [empty] sentinel in wrapMessages ([4b572d1](https://github.com/mctlhq/mctl-telegram/commit/4b572d192e403a7464291e97585c4cfb8f0b4920))
* **mcp:** mark admin read tools readOnly; sync submission artifacts ([#251](https://github.com/mctlhq/mctl-telegram/issues/251)) ([1eb6884](https://github.com/mctlhq/mctl-telegram/commit/1eb68846bbf189fd1fba2402b6f3a8461c74fa78))
* **mcp:** preserve empty text for media-only messages in wrapMessages ([8a8104d](https://github.com/mctlhq/mctl-telegram/commit/8a8104da44c179f964016131fed69e3fc718bf36))
* **metrics:** forward WriteHeader only once to avoid superfluous call ([f8caac9](https://github.com/mctlhq/mctl-telegram/commit/f8caac9f9e44853ee86a2c6805567f812926eaeb))
* **oauth:** show success interstitial after connect instead of bare 302 ([00e228d](https://github.com/mctlhq/mctl-telegram/commit/00e228d09693221c98376dd2f3d29a218f24b65c))
* **oauth:** tighten connect app-name host match + log issuer parse failure ([8918824](https://github.com/mctlhq/mctl-telegram/commit/891882437c39e6f4ef988090c884b168b8fb1b56))
* **telegram:** seed peer cache from dialogs to fix get_messages PEER_ID_INVALID ([e6eaa59](https://github.com/mctlhq/mctl-telegram/commit/e6eaa593d0516b2dab0e48ed256e74d068c57cd2))
* **telegram:** skip zero-AccessHash entities when seeding peer cache ([b8c873d](https://github.com/mctlhq/mctl-telegram/commit/b8c873d181ebde7aa17ce7b6ee39af8487688c3d))
* **ui:** add prefers-reduced-motion guard for entrance animations ([273fd3a](https://github.com/mctlhq/mctl-telegram/commit/273fd3aba090eec4be4ea0aad2548cf2e18cee0f))

## [0.40.0](https://github.com/mctlhq/mctl-telegram/compare/0.39.0...0.40.0) (2026-05-26)


### Features

* **mcp:** explicit tool annotations + ChatGPT Apps submission readiness ([a121f5a](https://github.com/mctlhq/mctl-telegram/commit/a121f5af7fdee5f4c33eff5899e0fb54627d8ee3))
* **mcp:** explicit tool annotations and ChatGPT Apps submission readiness ([d59c45a](https://github.com/mctlhq/mctl-telegram/commit/d59c45a2076329a87803fa5eeee4eef4777ea0e7))

## [0.39.0](https://github.com/mctlhq/mctl-telegram/compare/0.38.2...0.39.0) (2026-05-25)


### Features

* **telegram:** bound login RPCs and instrument the SendCode step ([6273c78](https://github.com/mctlhq/mctl-telegram/commit/6273c78183a726b008e74e0794b4ec2c71ff6163))
* **telegram:** bound login RPCs and instrument the SendCode step ([d4a4ae5](https://github.com/mctlhq/mctl-telegram/commit/d4a4ae59f5b5aa6e829f7165c6d65269c9a955c4))


### Bug Fixes

* **oauth:** classify per-RPC deadline as timeout so the stall alert fires ([0e6e196](https://github.com/mctlhq/mctl-telegram/commit/0e6e196606661e517f3f9fe8c270103875806e20))

## [0.38.2](https://github.com/mctlhq/mctl-telegram/compare/0.38.1...0.38.2) (2026-05-25)


### Bug Fixes

* **oauth:** log telegram login outcome and raise send-code wait to 90s ([15da019](https://github.com/mctlhq/mctl-telegram/commit/15da0197292047645d22549d2067568b6e89d22c))
* **oauth:** log telegram login outcome and raise send-code wait to 90s ([285b1cb](https://github.com/mctlhq/mctl-telegram/commit/285b1cb377448989c8a4048742bed4d1408cb807))

## [0.38.1](https://github.com/mctlhq/mctl-telegram/compare/0.38.0...0.38.1) (2026-05-25)


### Bug Fixes

* **oauth:** don't reset es.step when a duplicate code/password submit races ([4343645](https://github.com/mctlhq/mctl-telegram/commit/4343645edc1f172cfd806f2a162d187cb2aaaa83))
* **oauth:** guard handleEnableStart against duplicate /start cancelling live flow ([ef27626](https://github.com/mctlhq/mctl-telegram/commit/ef276269061219897ff7b150c442876bcad3f83c))
* **oauth:** recover from concurrent enable-step submits instead of dead-ending ([00e2683](https://github.com/mctlhq/mctl-telegram/commit/00e2683eee7e708f8ceb9f0f6afdc624c42c0bdf))
* **oauth:** recover from concurrent enable-step submits instead of dead-ending ([1f9995c](https://github.com/mctlhq/mctl-telegram/commit/1f9995cdc0f31127f6aa24b797dbef8031e4668f))

## [0.38.0](https://github.com/mctlhq/mctl-telegram/compare/0.37.2...0.38.0) (2026-05-25)


### Features

* **agents:** issue-202-mctl-telegram-canary-cronjob-stuck-on-im ([#211](https://github.com/mctlhq/mctl-telegram/issues/211)) ([9d77c82](https://github.com/mctlhq/mctl-telegram/commit/9d77c826b90b9cc610d653b8ac83208f6d4d0ae5))

## [0.37.2](https://github.com/mctlhq/mctl-telegram/compare/0.37.1...0.37.2) (2026-05-25)


### Features

* **web:** refresh /demo walkthrough video (full 8-step run) ([51cab8c](https://github.com/mctlhq/mctl-telegram/commit/51cab8cef21db9d2008bcdbc8b86631f558695f7))
* **web:** refresh /demo walkthrough video (full 8-step run) ([a86cde1](https://github.com/mctlhq/mctl-telegram/commit/a86cde1691c2e142539ac10a4e8832912b3353c0))


### Miscellaneous Chores

* force release for refreshed /demo walkthrough video ([829d55a](https://github.com/mctlhq/mctl-telegram/commit/829d55aeb91d7a895551a7ab6dd5739cfc8c5f64))

## [0.37.1](https://github.com/mctlhq/mctl-telegram/compare/0.37.0...0.37.1) (2026-05-25)


### Miscellaneous Chores

* release 0.37.1 ([56a0446](https://github.com/mctlhq/mctl-telegram/commit/56a0446c1fb82713d09415338a904d3ae960e87f))

## [0.37.0](https://github.com/mctlhq/mctl-telegram/compare/0.36.0...0.37.0) (2026-05-25)


### Features

* **web:** serve demo walkthrough video on /demo ([fa5c498](https://github.com/mctlhq/mctl-telegram/commit/fa5c498ccc51e947f3fe81538c1d4b0dd18ce6aa))
* **web:** serve demo walkthrough video on /demo ([1d9085d](https://github.com/mctlhq/mctl-telegram/commit/1d9085d60b881cb63c598a5816ca3200ddecccb7))

## [0.36.0](https://github.com/mctlhq/mctl-telegram/compare/0.35.1...0.36.0) (2026-05-25)


### Features

* **mcp:** force dry-run for reviewer/demo account sends ([ecc3459](https://github.com/mctlhq/mctl-telegram/commit/ecc345946e3e2e1a82c5bc47c188f636efdfe124))
* **mcp:** force dry-run for the reviewer/demo account's sends ([8b10a4d](https://github.com/mctlhq/mctl-telegram/commit/8b10a4da1ec76439abb70ff5eb66fac3b222fb38))

## [0.35.1](https://github.com/mctlhq/mctl-telegram/compare/0.35.0...0.35.1) (2026-05-24)


### Bug Fixes

* **oauth:** allow cross-origin redirect after sign-in (CSP form-action) ([8d4dabc](https://github.com/mctlhq/mctl-telegram/commit/8d4dabcbec3f0da4016ed4d3113f0d5988b725af))
* **oauth:** allow cross-origin redirect after sign-in (CSP form-action) ([080e6a8](https://github.com/mctlhq/mctl-telegram/commit/080e6a834f3f93449025e69fc2d123558fa4d5fb))

## [0.35.0](https://github.com/mctlhq/mctl-telegram/compare/0.34.1...0.35.0) (2026-05-24)


### Features

* **oauth:** add password-gated reviewer/demo auth-mode ([e15a552](https://github.com/mctlhq/mctl-telegram/commit/e15a5522aeed726b8cf8ef3ac95f289a68884be6))
* **oauth:** password-gated reviewer/demo auth-mode ([de12127](https://github.com/mctlhq/mctl-telegram/commit/de12127634d76daec9b9c4cdbe0e96035028c8c5))


### Bug Fixes

* **oauth:** harden demo reviewer login per review ([d33ac80](https://github.com/mctlhq/mctl-telegram/commit/d33ac806629fa6616cfe2da164a1068978fd8802))

## [0.34.1](https://github.com/mctlhq/mctl-telegram/compare/0.34.0...0.34.1) (2026-05-24)


### Bug Fixes

* **ui:** tidy footer layout on mobile ([2009448](https://github.com/mctlhq/mctl-telegram/commit/20094485391410ba452d3d4b70634b87721e6a9e))
* **ui:** tidy footer layout on mobile ([48cd8dc](https://github.com/mctlhq/mctl-telegram/commit/48cd8dc4fed5333bfa2ad876073c7833bcc0fc59))

## [0.34.0](https://github.com/mctlhq/mctl-telegram/compare/0.33.0...0.34.0) (2026-05-24)


### Features

* **ui:** add demo link to topbar nav ([9c3bae0](https://github.com/mctlhq/mctl-telegram/commit/9c3bae0248c85ba9123aa077a5896549b6006f76))
* **ui:** add demo link to topbar nav ([2e773f0](https://github.com/mctlhq/mctl-telegram/commit/2e773f01d569154006863ddc1f572456cd890f27))

## [0.33.0](https://github.com/mctlhq/mctl-telegram/compare/0.32.0...0.33.0) (2026-05-24)


### Features

* **web:** add /demo page for ChatGPT App review recording ([43f5a94](https://github.com/mctlhq/mctl-telegram/commit/43f5a9487fa7a1a40f80d85614bdfe190c9723fc))
* **web:** add /demo page for ChatGPT App review recording ([aeefd00](https://github.com/mctlhq/mctl-telegram/commit/aeefd0008a8252eaca1f0fbf41d84565c0f1e7e7))

## [0.32.0](https://github.com/mctlhq/mctl-telegram/compare/0.31.0...0.32.0) (2026-05-24)


### Features

* **mcp:** add outputSchema to all MCP tool descriptors ([25d9c22](https://github.com/mctlhq/mctl-telegram/commit/25d9c2219e35a414c1861af592122a3520c5a3fc))
* **mcp:** add outputSchema to tool descriptors ([8f2efdd](https://github.com/mctlhq/mctl-telegram/commit/8f2efdd0a5e745896900cc8cf531876f706b9f3c))

## [0.31.0](https://github.com/mctlhq/mctl-telegram/compare/0.30.6...0.31.0) (2026-05-24)


### Features

* **web:** add /terms terms-of-service page ([5e7f0b1](https://github.com/mctlhq/mctl-telegram/commit/5e7f0b1413db4ec103a1afce0ff9df57aac41a16))
* **web:** serve OpenAI Apps domain-verification token ([5f102bf](https://github.com/mctlhq/mctl-telegram/commit/5f102bf1152a1d1f3172a6eb1bf61d0df4ea0188))


### Bug Fixes

* **mcp:** mark Telegram-reading tools as open-world ([d1d69a7](https://github.com/mctlhq/mctl-telegram/commit/d1d69a779820593b53031d9346067ef80ec02183))
* **oauth:** raise authorize state cap to 4096 for OpenAI Apps relay ([41b1f37](https://github.com/mctlhq/mctl-telegram/commit/41b1f37d735da360e57e026dfb070938753bda17))

## [0.30.6](https://github.com/mctlhq/mctl-telegram/compare/0.30.5...0.30.6) (2026-05-23)


### Bug Fixes

* **mcp:** annotate send_message as destructive/open-world for submission ([c7a8bcc](https://github.com/mctlhq/mctl-telegram/commit/c7a8bcc5e6f0e72173a051d4e20b510e300227f7))
* **mcp:** annotate send_message as destructive/open-world for submission ([56f8864](https://github.com/mctlhq/mctl-telegram/commit/56f886450b06d4bd00149f897df2be71f88aec6a))

## [0.30.5](https://github.com/mctlhq/mctl-telegram/compare/0.30.4...0.30.5) (2026-05-23)


### Bug Fixes

* **web:** reorder CTA buttons — install actions first, Copy MCP URL after ([1105240](https://github.com/mctlhq/mctl-telegram/commit/1105240c88713e0ccc50cae0bcf05eab999d21a6))

## [0.30.4](https://github.com/mctlhq/mctl-telegram/compare/0.30.3...0.30.4) (2026-05-23)


### Bug Fixes

* **send:** preserve draft-preview contract, fix bridge propagation ([93fd781](https://github.com/mctlhq/mctl-telegram/commit/93fd7817f1250a4501f62e98f094e9dbb10ff1cd))
* **send:** preserve draft-preview contract, fix bridge propagation ([23ba8a1](https://github.com/mctlhq/mctl-telegram/commit/23ba8a1a3884c71502a183f34280cec79d6b37e7))
* set destructiveHint=false and openWorldHint=false on send_message ([877d0e0](https://github.com/mctlhq/mctl-telegram/commit/877d0e04e293c32011c22edcedc2e97e4292e016))

## [0.30.3](https://github.com/mctlhq/mctl-telegram/compare/0.30.2...0.30.3) (2026-05-23)


### Bug Fixes

* **mcp:** correct tool annotation hints for ChatGPT App submission ([700ac53](https://github.com/mctlhq/mctl-telegram/commit/700ac530037ca9c6a945ec29c8b16900655658a9))
* **mcp:** correct tool annotation hints for ChatGPT App submission ([929d6dd](https://github.com/mctlhq/mctl-telegram/commit/929d6dd4ee2ea64dc9831224dc66f282c8421a2f))
* remove mode=draft from send_message — always send for real ([3f66f8b](https://github.com/mctlhq/mctl-telegram/commit/3f66f8b03188df49e246b8fa65f62cf5f8ce670b))

## [0.30.2](https://github.com/mctlhq/mctl-telegram/compare/0.30.1...0.30.2) (2026-05-23)


### Bug Fixes

* remove prepare_send_message to fix mobile ChatGPT send stall ([c19f73e](https://github.com/mctlhq/mctl-telegram/commit/c19f73e8f126cb62a511ea5184eeebebf0c558f2))
* remove prepare_send_message to fix mobile ChatGPT send stall ([273d903](https://github.com/mctlhq/mctl-telegram/commit/273d9035b657ed73705267ae7588ebc97468bb0b))

## [0.30.1](https://github.com/mctlhq/mctl-telegram/compare/0.30.0...0.30.1) (2026-05-23)


### Bug Fixes

* address review on set_account_send + TTL drift ([9bc70e0](https://github.com/mctlhq/mctl-telegram/commit/9bc70e0e7ccf0e1362fa6072771538e263d7076a))
* send-by-default connect + ChatGPT prepare/send flow ([88ea49b](https://github.com/mctlhq/mctl-telegram/commit/88ea49bfe3ffa3b287943b418f67e521773319d8))
* send-by-default connect + ChatGPT prepare/send flow ([39c00ae](https://github.com/mctlhq/mctl-telegram/commit/39c00ae9fd41b09a9597d74b9385f4179a34ec8f))

## [0.30.0](https://github.com/mctlhq/mctl-telegram/compare/0.29.4...0.30.0) (2026-05-23)


### Features

* **agents:** issue-154-nav-replace-github-text-link-with-a-gith ([577eb84](https://github.com/mctlhq/mctl-telegram/commit/577eb843febfad08b3483f54a04a4fd5fda0c44e))
* **agents:** issue-158-non-deterministic-safety-block-on-get-me ([#162](https://github.com/mctlhq/mctl-telegram/issues/162)) ([72ab309](https://github.com/mctlhq/mctl-telegram/commit/72ab309d45998206220c683e9170c06e70bc5a6a))
* **agents:** issue-159-live-send-unusable-when-prepare-send-mes ([63f433d](https://github.com/mctlhq/mctl-telegram/commit/63f433db8a04a3ea6743b93283bc1caf3292026f))
* **mcp:** re-introduce prepare_send_message as read-only tool ([fae8e93](https://github.com/mctlhq/mctl-telegram/commit/fae8e93a06fa93ee83c33cb12678f22d180ca466))
* **ui:** replace GitHub text link with inline SVG icon in topbar ([2568a30](https://github.com/mctlhq/mctl-telegram/commit/2568a3018c51498b27cd24ef91541598c84c1617))


### Bug Fixes

* **docs:** audit-log retention sweeper ships, not planned ([#164](https://github.com/mctlhq/mctl-telegram/issues/164)) ([82db999](https://github.com/mctlhq/mctl-telegram/commit/82db9995ec3d214077c8cced84ba998926225f46))
* **docs:** mark Local Bridge mode as beta-available in ROADMAP ([#151](https://github.com/mctlhq/mctl-telegram/issues/151)) ([545ac17](https://github.com/mctlhq/mctl-telegram/commit/545ac171dc9267a3bfd848a6ee5c73074d8e86ab))
* **ui:** add .gh-link rule to align nav GitHub icon ([30e129f](https://github.com/mctlhq/mctl-telegram/commit/30e129fbe1cfdb626122dc6e4bfd7068928124ff))

## [0.29.4](https://github.com/mctlhq/mctl-telegram/compare/0.29.3...0.29.4) (2026-05-22)


### Bug Fixes

* address P3 nits from review ([212535a](https://github.com/mctlhq/mctl-telegram/commit/212535a9d85f7f30f6268017a04f887c41d031ec))
* change send_message default mode from draft to send ([24cfa06](https://github.com/mctlhq/mctl-telegram/commit/24cfa06b5dc27f7acc0b60a5ef6b5b5dc5f19ab8))
* change send_message default mode from draft to send ([67e18a2](https://github.com/mctlhq/mctl-telegram/commit/67e18a2e189568451c4b962ae225720a480a08cc))

## [0.29.3](https://github.com/mctlhq/mctl-telegram/compare/0.29.2...0.29.3) (2026-05-22)


### Bug Fixes

* remove destructiveHint from send_message for ChatGPT compatibility ([d7db9d8](https://github.com/mctlhq/mctl-telegram/commit/d7db9d88b00dfa0366845c751d2738e556ab7cd1))
* remove destructiveHint from send_message for ChatGPT compatibility ([5266bad](https://github.com/mctlhq/mctl-telegram/commit/5266badfc477bcee8338758a7e1e1af4f01c1f54))

## [0.29.2](https://github.com/mctlhq/mctl-telegram/compare/0.29.1...0.29.2) (2026-05-22)


### Bug Fixes

* **mcp:** address P2/P3 review findings ([76fc59c](https://github.com/mctlhq/mctl-telegram/commit/76fc59c0b0f1db8103f9e024478d2b70e16137d0))
* **mcp:** address remaining P2/P3 review findings ([f88f192](https://github.com/mctlhq/mctl-telegram/commit/f88f192b4977ed6d2549454fbc68dab2a13dbfea))
* **mcp:** remove prepare_send_message tool and raise confirmation TTL to 5m ([e855111](https://github.com/mctlhq/mctl-telegram/commit/e8551112d4bb46df2bc8b27b3353c82797f981ab))
* **mcp:** remove prepare_send_message tool, raise confirmation TTL to 5m ([67370d2](https://github.com/mctlhq/mctl-telegram/commit/67370d288cc846745235e228b306d41243940d51))

## [0.29.1](https://github.com/mctlhq/mctl-telegram/compare/0.29.0...0.29.1) (2026-05-22)


### Bug Fixes

* **mcp:** apply per-peer rate limit on direct send_message path ([59b9aaf](https://github.com/mctlhq/mctl-telegram/commit/59b9aafb199bc8b7944acefff7541db132d441e4))
* **mcp:** extract evaluateDirectSendLimiter and add unit tests ([04f6004](https://github.com/mctlhq/mctl-telegram/commit/04f6004c60db8fefd4b0e9359f21cda20e36179b))
* **mcp:** make confirmation_id optional in send_message ([10ae76c](https://github.com/mctlhq/mctl-telegram/commit/10ae76c2b66e376cdaba2696919b8b6e82133167))
* **mcp:** make confirmation_id optional in send_message ([3e42287](https://github.com/mctlhq/mctl-telegram/commit/3e42287bf0d9f54ce51805df09be33f00d5f9ceb))

## [0.29.0](https://github.com/mctlhq/mctl-telegram/compare/0.28.1...0.29.0) (2026-05-22)


### Features

* **ingress:** Layer-1 sticky routing manifests + acceptance gate ([76825f3](https://github.com/mctlhq/mctl-telegram/commit/76825f3401d685d85224cbb5ce1f22847038edfb))
* **ingress:** Layer-1 sticky routing manifests + acceptance gate ([0a1be8e](https://github.com/mctlhq/mctl-telegram/commit/0a1be8e990e57ae4dcf052031176f90ef15dbf2d))


### Bug Fixes

* **ingress:** plain find() in envoy base64 decoder + harden gate JWT ([78affe1](https://github.com/mctlhq/mctl-telegram/commit/78affe1c12d8f2dbff07b08a6f477a271f327969))

## [0.28.1](https://github.com/mctlhq/mctl-telegram/compare/0.28.0...0.28.1) (2026-05-22)


### Miscellaneous Chores

* release 0.28.1 ([6d67f27](https://github.com/mctlhq/mctl-telegram/commit/6d67f27b8df41289067e7b5cffa073da943d5f6d))

## [0.28.0](https://github.com/mctlhq/mctl-telegram/compare/0.27.0...0.28.0) (2026-05-22)


### Features

* sticky-routing replica-identity observability ([#91](https://github.com/mctlhq/mctl-telegram/issues/91) Layer 2) ([d589cc8](https://github.com/mctlhq/mctl-telegram/commit/d589cc8726dcecf5eb05d82edc8de270418dfa13))


### Bug Fixes

* **bridge,mcp:** clear P3 nits from [#125](https://github.com/mctlhq/mctl-telegram/issues/125) review ([2b54d37](https://github.com/mctlhq/mctl-telegram/commit/2b54d37216297c2aadc1a8419b9404bf606b26ea))

## [0.27.0](https://github.com/mctlhq/mctl-telegram/compare/0.26.2...0.27.0) (2026-05-22)


### Features

* **agents:** issue-94-local-bridge-m4-finish-community-release ([7a6279a](https://github.com/mctlhq/mctl-telegram/commit/7a6279a434c11ea8838d816e948aa541bcad34f9))


### Bug Fixes

* scope privacy page contact to privacy inquiries only ([9d8bce3](https://github.com/mctlhq/mctl-telegram/commit/9d8bce3c4ea5662b23dc90a6cdbcb54a3dd45587))
* topic-specific contact emails on security/privacy ([298f531](https://github.com/mctlhq/mctl-telegram/commit/298f53170b97a957ceab0808cec0c4b32cdf84e7))
* use topic-specific contact emails on security/privacy pages ([75ecf2c](https://github.com/mctlhq/mctl-telegram/commit/75ecf2c5b3b84d9b0ecf47d29d37b2bc1d6e2744))

## [0.26.2](https://github.com/mctlhq/mctl-telegram/compare/0.26.1...0.26.2) (2026-05-22)


### Bug Fixes

* show accent picker on mobile + support@mctl.ai contact ([4953376](https://github.com/mctlhq/mctl-telegram/commit/49533763ec69df9d9c151686d35d4c8ccb4c46b2))
* show accent picker on mobile and use support@mctl.ai contact ([4e5ba55](https://github.com/mctlhq/mctl-telegram/commit/4e5ba554105f839c626cfcf63437f56da7bde9f4))

## [0.26.1](https://github.com/mctlhq/mctl-telegram/compare/0.26.0...0.26.1) (2026-05-22)


### Bug Fixes

* **web:** make all pages mobile-responsive ([eec51ee](https://github.com/mctlhq/mctl-telegram/commit/eec51eef98e84b0051a12435f7ce696d6b50acef))
* **web:** make all pages mobile-responsive ([45f3fdb](https://github.com/mctlhq/mctl-telegram/commit/45f3fdb9efc8ccc436672120ebb973d8bfa84d05))

## [0.26.0](https://github.com/mctlhq/mctl-telegram/compare/0.25.0...0.26.0) (2026-05-22)


### Features

* **web:** restore light/dark theme toggle in shared chrome ([e21d7d8](https://github.com/mctlhq/mctl-telegram/commit/e21d7d863ccaebb87e37e1ea68384f69dd72ef87))
* **web:** restore light/dark theme toggle in shared chrome ([8c91110](https://github.com/mctlhq/mctl-telegram/commit/8c911105884976a791781df3d31f866d3e5b26e0))

## [0.25.0](https://github.com/mctlhq/mctl-telegram/compare/0.24.0...0.25.0) (2026-05-22)


### Features

* **web:** unify visual style across all pages via shared chrome ([6ebc8cf](https://github.com/mctlhq/mctl-telegram/commit/6ebc8cfc8167aeef0327c948eb4d2361eafb9677))
* **web:** unify visual style across all pages via shared chrome ([99d12a3](https://github.com/mctlhq/mctl-telegram/commit/99d12a3976259cb94c5cd919da2f9d8a0df2f00b))


### Bug Fixes

* **metrics:** add 2s/4s latency buckets for SLO p95 accuracy ([de56c7b](https://github.com/mctlhq/mctl-telegram/commit/de56c7bffa1c5231f7241550854934ebc5b687bf))
* **web:** address P3 review nits — stale comment + lite color-scheme ([c7651f1](https://github.com/mctlhq/mctl-telegram/commit/c7651f12d714413d5ac7514a1fc9adbbbd71483c))
* **web:** theme always follows OS, drop stale mctl-theme preference ([2684d8b](https://github.com/mctlhq/mctl-telegram/commit/2684d8b1202dddf5cf4f953a7c997177e923ca81))

## [0.24.0](https://github.com/mctlhq/mctl-telegram/compare/0.23.1...0.24.0) (2026-05-21)


### Features

* add Beta SLOs, burn-rate alerts, and session borrow counter ([f3d6240](https://github.com/mctlhq/mctl-telegram/commit/f3d62400e79eaea2712bcb86af694de2ea953e32))
* add Beta SLOs, burn-rate alerts, and session borrow counter ([#88](https://github.com/mctlhq/mctl-telegram/issues/88)) ([f9e29ce](https://github.com/mctlhq/mctl-telegram/commit/f9e29ce2fb6ecd202d1e225662c3c6b7a9621f63))
* add PrometheusRule manifest for production alerts ([#86](https://github.com/mctlhq/mctl-telegram/issues/86)) ([ec3b116](https://github.com/mctlhq/mctl-telegram/commit/ec3b11687b09125a9f4ecf01e84fecdb8801cb9a))
* **agents:** issue-86-ship-prometheusrule-manifests-for-produc ([e5b61fd](https://github.com/mctlhq/mctl-telegram/commit/e5b61fdd8c42fc6b3b1e57f27c45ec4ab1893eff))
* **agents:** issue-90-beta-capacity-profile-load-test-tuned-co ([d6fd303](https://github.com/mctlhq/mctl-telegram/commit/d6fd303b8c530866aae371d0d8edf74d455a29e1))
* **agents:** issue-92-operational-runbook-for-beta-top-n-incid ([62af604](https://github.com/mctlhq/mctl-telegram/commit/62af6044f738826da0fe09334421c9d0d3ca09d3))
* **db,config:** add configurable DB pool knobs and load-test binary ([ef47b02](https://github.com/mctlhq/mctl-telegram/commit/ef47b02d981479fed1b15077baa95bce050526f5))
* **web:** make landing page LLM-provider agnostic ([4ebc096](https://github.com/mctlhq/mctl-telegram/commit/4ebc0961d8c5cd4bb2aa8b1b1bee33e84750879e))
* **web:** make landing page LLM-provider agnostic ([8058bf4](https://github.com/mctlhq/mctl-telegram/commit/8058bf4804d39edd158284908b091b0eceeeae93))


### Bug Fixes

* **alerts:** add upper-bound guards on warning variants + humanize ([87cd94e](https://github.com/mctlhq/mctl-telegram/commit/87cd94e6f0af01b5f37eab1d496107c0b58e5a96))
* **auth:** unknown AUTH_MODE is now a fatal startup error ([5872cbc](https://github.com/mctlhq/mctl-telegram/commit/5872cbce8beb6d9c597b013f491acaa4cc6833fc))
* **grafana:** coalesce absent error series to zero in SLO panels ([2e992c6](https://github.com/mctlhq/mctl-telegram/commit/2e992c69e2f4c8f5d9c18222c1e15a10c151ef6e))
* **load-test:** count isError results, warn on metrics non-200, delta flood-wait ([060112d](https://github.com/mctlhq/mctl-telegram/commit/060112dbedf512c2049fe2626c5adb76fc174169))
* **load-test:** guard send_message, fix SSE extraction + poller timing ([40f6850](https://github.com/mctlhq/mctl-telegram/commit/40f68504e5c8b6885349f57fa56eb671ae4f96a6))
* **load-test:** MCP initialize handshake + token/draft correctness ([c587f98](https://github.com/mctlhq/mctl-telegram/commit/c587f980dc5b8444cb13a9f73e23c5da69c53b31))
* **oss:** remove internal infra references from SECURITY.md, CLI, issue template ([9b0489d](https://github.com/mctlhq/mctl-telegram/commit/9b0489d3a30b46ef7faef0c8f3a0b71eb2332d2e))
* **oss:** remove internal infra references from SECURITY.md, local CLI, issue template ([10f8034](https://github.com/mctlhq/mctl-telegram/commit/10f80343716f01bc68004a5f40bec5e97cda9dd8))
* point alert runbook_url at existing docs/hpa.md#alerts ([a007129](https://github.com/mctlhq/mctl-telegram/commit/a00712948ed17312a50a68cd0dc01b4676106eeb))
* **web:** address P3 review nits on landing page ([bb917fb](https://github.com/mctlhq/mctl-telegram/commit/bb917fb89fbe11a0bf2d7f192a7d86d482db9c7f))

## [0.23.1](https://github.com/mctlhq/mctl-telegram/compare/0.23.0...0.23.1) (2026-05-21)


### Bug Fixes

* **canary:** address P3 review findings ([f5e6cac](https://github.com/mctlhq/mctl-telegram/commit/f5e6cac0cba4c7c7a19c4c4e889e95e46511008a))
* **canary:** initialize MCP session before tools/call ([11b2795](https://github.com/mctlhq/mctl-telegram/commit/11b2795e6a37417706af354724df0ed3a7f869d1))
* **canary:** initialize MCP session before tools/call ([5f0ca47](https://github.com/mctlhq/mctl-telegram/commit/5f0ca47ad3a9fbf3966282626667a1f06765e07a))
* **web:** remove accent color picker from navbar ([1e13883](https://github.com/mctlhq/mctl-telegram/commit/1e13883285d130b8749e68b2b9668e10bc48c702))

## [0.23.0](https://github.com/mctlhq/mctl-telegram/compare/0.22.0...0.23.0) (2026-05-20)


### Features

* **agents:** issue-87-grafana-dashboard-for-beta-operations ([dbbbd10](https://github.com/mctlhq/mctl-telegram/commit/dbbbd1014e92e72b802813a84c6d204125cf93ca))
* **agents:** issue-93-unified-connect-wizard-oidc-enable-acces ([e3dc686](https://github.com/mctlhq/mctl-telegram/commit/e3dc686820005e099c30d9612519154c6102809c))
* **ops:** add Grafana dashboard for beta operations ([f82f47f](https://github.com/mctlhq/mctl-telegram/commit/f82f47fc18cd2e9a01f0dbf580b0bfca154a094c))
* **web:** unified connect wizard with OIDC permissions step and audit trail ([1afa5da](https://github.com/mctlhq/mctl-telegram/commit/1afa5daef999fbfd50a077dd3cc127ba920daa3e))


### Bug Fixes

* **connect-wizard:** address P1/P2 review findings ([630dc5f](https://github.com/mctlhq/mctl-telegram/commit/630dc5f97d0a3a90aee44ccb37143ab62397cdbf))
* **connect-wizard:** complete wizard step indicator on code and password screens ([3feaa1b](https://github.com/mctlhq/mctl-telegram/commit/3feaa1bd49572653f048506e68372954e50e6bad))
* **connect-wizard:** derive Secure cookie flag + clear cookie on disconnect ([6c1a022](https://github.com/mctlhq/mctl-telegram/commit/6c1a022b1d513f7564d48c378b7aafcfc30e407c))
* **connect-wizard:** preserve wizard mode on empty-code re-render ([1c8ef15](https://github.com/mctlhq/mctl-telegram/commit/1c8ef15001bd62ec3cea891daa94ba69c2317907))
* **connect-wizard:** unblock CI + address P2/P3 review findings ([d3eceb4](https://github.com/mctlhq/mctl-telegram/commit/d3eceb4ae4460a4edbcfc58d6f8d494dc53486c0))
* **grafana:** rename __requires__ to __requires (P1 follow-up) ([ac23e7a](https://github.com/mctlhq/mctl-telegram/commit/ac23e7a3bf56ee2863223ba911b54f50ba77c7e7))
* **grafana:** rename dashboard import key to __inputs (P1 follow-up to [#95](https://github.com/mctlhq/mctl-telegram/issues/95)) ([4717277](https://github.com/mctlhq/mctl-telegram/commit/471727778c57e853cbac59e20877fad7095fd299))
* **grafana:** rename dashboard import key to __inputs (P1 follow-up to [#95](https://github.com/mctlhq/mctl-telegram/issues/95)) ([e096870](https://github.com/mctlhq/mctl-telegram/commit/e09687042c18e9ce0bd9283d242f6190e60e1b3f))

## [0.22.0](https://github.com/mctlhq/mctl-telegram/compare/0.21.0...0.22.0) (2026-05-20)


### Features

* **agents:** issue-67-build-browser-based-telegram-account-onb ([d2826e4](https://github.com/mctlhq/mctl-telegram/commit/d2826e42db4652becadeb16c865d70883e53aa26))
* **agents:** issue-69-improve-mobile-responsiveness-of-tg-mctl ([4c2ccaa](https://github.com/mctlhq/mctl-telegram/commit/4c2ccaa05f871f5b8bb35abe1b7749ffc68b883e))
* **agents:** issue-70-add-user-friendly-error-message-catalog ([dd28a43](https://github.com/mctlhq/mctl-telegram/commit/dd28a43f23b7c746112ff55420f4951ae3828313))


### Bug Fixes

* address P1/P2/P3 review findings in ExchangeConnect and validateClient ([fd85b79](https://github.com/mctlhq/mctl-telegram/commit/fd85b7989ee4fe9cf4d051fbdff49f60bb0191ab))
* **mcp:** swap slog field names: message=rpcErr.Message, code=rpcErr.Code ([6a9b3bb](https://github.com/mctlhq/mctl-telegram/commit/6a9b3bb4b2420c0a849a2f5669635b2cbf8096fa))
* **web:** reorder media queries largest-to-smallest (768→640→480) ([91aa239](https://github.com/mctlhq/mctl-telegram/commit/91aa239896ca5630375b7cf3e8ae5d8517a540e0))

## [0.21.0](https://github.com/mctlhq/mctl-telegram/compare/0.20.1...0.21.0) (2026-05-19)


### Features

* **agents:** issue-68-redesign-tg-mctl-ai-landing-page-for-cli ([1eae213](https://github.com/mctlhq/mctl-telegram/commit/1eae2133f8f504c946b7f36ff3fc262903985cfa))
* **web:** redesign landing page, add /docs route, fix stale auth copy ([9009776](https://github.com/mctlhq/mctl-telegram/commit/9009776e6aef6b087c569d2f9cef9fca3c4e89a8))


### Bug Fixes

* **telegram:** nil-safe SessionStore when Store is nil (test harness) ([61bf4ed](https://github.com/mctlhq/mctl-telegram/commit/61bf4edc5e88001c2c844bc734ca21486f984af1))
* **web:** correct docs.go comment four-&gt;three ([1573fe4](https://github.com/mctlhq/mctl-telegram/commit/1573fe44f7ba8731f9b3c734a9874f1d4657d68a))
* **web:** fix duplicate Telegram bullet in privacy, remove debug comment in landing ([ddf4c12](https://github.com/mctlhq/mctl-telegram/commit/ddf4c129e9cb1f20149f489dddfba9499d8e56cb))

## [0.20.1](https://github.com/mctlhq/mctl-telegram/compare/0.20.0...0.20.1) (2026-05-19)


### Bug Fixes

* **oauth:** drop admin:users from public scopes_supported ([1a2680d](https://github.com/mctlhq/mctl-telegram/commit/1a2680d139521a1d7937cf2b6e9065ccacaa06c7))
* **oauth:** drop admin:users from public scopes_supported ([153beb3](https://github.com/mctlhq/mctl-telegram/commit/153beb312651e1abebba532ca275dca3762f880a))

## [0.20.0](https://github.com/mctlhq/mctl-telegram/compare/0.19.0...0.20.0) (2026-05-19)


### Features

* **agents:** issue-66-scalability-audit-and-hardening-for-100 ([c497eb4](https://github.com/mctlhq/mctl-telegram/commit/c497eb4aaf777cea8431e6a6251dde34b4c04b3c))
* **scalability:** issue-66-scalability-audit-and-hardening-for-100 ([6ddfd1b](https://github.com/mctlhq/mctl-telegram/commit/6ddfd1b0657e0b6bee8194309fbf914bfc6698f1))


### Bug Fixes

* **oauth:** address P1/P2 review findings for DB-backed OAuth paths ([c70319c](https://github.com/mctlhq/mctl-telegram/commit/c70319cf282850638b811711163cc35262925355))
* **oauth:** address P2 findings — FLOOD_PREMIUM_WAIT and evict-insert comment ([e46f0b0](https://github.com/mctlhq/mctl-telegram/commit/e46f0b0a2fc9a38d7d6870108d5e297eff655086))
* **oauth:** fix TOCTOU in Consume* methods and evict live-row mismatch ([79386e7](https://github.com/mctlhq/mctl-telegram/commit/79386e78217a3301d772d974ab985c5fecfe4077))

## [0.19.0](https://github.com/mctlhq/mctl-telegram/compare/0.18.0...0.19.0) (2026-05-19)


### Features

* **oauth:** allow chatgpt.com redirect_uri in implicit-host allowlist ([dea99a8](https://github.com/mctlhq/mctl-telegram/commit/dea99a8d6050f67ffb3dc0ba29d8493fe6362512))
* **oauth:** allow chatgpt.com redirect_uri in implicit-host allowlist ([fbb925f](https://github.com/mctlhq/mctl-telegram/commit/fbb925f1f77391828c3ecf64ca44a097f7f978b0))

## [0.18.0](https://github.com/mctlhq/mctl-telegram/compare/0.17.0...0.18.0) (2026-05-18)


### Features

* **agents:** issue-59-add-observability-and-alerting-for-mctl ([#61](https://github.com/mctlhq/mctl-telegram/issues/61)) ([bb767b1](https://github.com/mctlhq/mctl-telegram/commit/bb767b162d81d4e6cb5151ace65b4021fe7918d5))

## [0.17.0](https://github.com/mctlhq/mctl-telegram/compare/0.16.1...0.17.0) (2026-05-18)


### Bug Fixes

* address codex review on partial-session PR ([4cc0cbc](https://github.com/mctlhq/mctl-telegram/commit/4cc0cbcfd18e23df7de60439636be028c94da599))
* detect unauthorized sessions and log MCP tool calls ([800f45c](https://github.com/mctlhq/mctl-telegram/commit/800f45cf06aaafedf91dbe107c04b34e5a17451a))
* detect unauthorized sessions and log MCP tool calls ([6cc2d83](https://github.com/mctlhq/mctl-telegram/commit/6cc2d83bd312e1bfdcecad908dd56f48ad1599eb))
* distinguish revoked sessions from unfinished ones ([8f21094](https://github.com/mctlhq/mctl-telegram/commit/8f21094ba30c7fcdb75d9ea1fd65c66ce272ef7c))
* **oauth:** clarify 2FA screen and add show-password toggle ([421f8a4](https://github.com/mctlhq/mctl-telegram/commit/421f8a449f958378075bede787ca0dc30896b094))
* **oauth:** clarify 2FA screen and add show-password toggle ([ccde0d1](https://github.com/mctlhq/mctl-telegram/commit/ccde0d1c4625647c2fd328d8158ae0d959e081b8))

## [0.16.1](https://github.com/mctlhq/mctl-telegram/compare/0.16.0...0.16.1) (2026-05-18)


### Bug Fixes

* **oidc:** tolerate Telegram's secp256k1 JWKS key ([#57](https://github.com/mctlhq/mctl-telegram/issues/57)) ([ffa7ede](https://github.com/mctlhq/mctl-telegram/commit/ffa7ede758e94cab72c3aa2beff45126996f05a9))

## [0.16.0](https://github.com/mctlhq/mctl-telegram/compare/0.15.0...0.16.0) (2026-05-18)


### ⚠ BREAKING CHANGES

* **oauth:** requires TELEGRAM_OIDC_CLIENT_ID and TELEGRAM_OIDC_CLIENT_SECRET; TELEGRAM_LOGIN_BOT_USERNAME is removed and TELEGRAM_LOGIN_BOT_TOKEN is now used only for the daily digest. The login bot must have OpenID Connect enabled in BotFather.

### Features

* **auth:** scaffold Telegram OIDC relying party (dormant) ([#54](https://github.com/mctlhq/mctl-telegram/issues/54)) ([e426aab](https://github.com/mctlhq/mctl-telegram/commit/e426aab2e4f23580f6798eb1b54874aeebd99757))
* **oauth:** migrate login from legacy widget to Telegram OIDC ([#56](https://github.com/mctlhq/mctl-telegram/issues/56)) ([5f49593](https://github.com/mctlhq/mctl-telegram/commit/5f49593ab0d6710244770e7d3cb86fcd26a916a3))

## [0.15.0](https://github.com/mctlhq/mctl-telegram/compare/0.14.0...0.15.0) (2026-05-17)


### Features

* **oauth:** add refresh-token grant and dedicate the JWT signing key ([#51](https://github.com/mctlhq/mctl-telegram/issues/51)) ([b255958](https://github.com/mctlhq/mctl-telegram/commit/b255958a53053e7e710631fdf22bdcf2f339eb64))

## [0.14.0](https://github.com/mctlhq/mctl-telegram/compare/0.13.0...0.14.0) (2026-05-17)


### Features

* **web:** redesign landing page on the mctl design system ([#49](https://github.com/mctlhq/mctl-telegram/issues/49)) ([944524f](https://github.com/mctlhq/mctl-telegram/commit/944524fcdecc30b1d823ebd75a1f25f607b8f6d9))

## 0.1.0 (2026-05-13)

### Features

* initial scaffold — Go HTTP server with `/healthz` and `/readyz` returning 200
* multi-stage Dockerfile (golang:1.25-alpine -> alpine:3.20, non-root)
* release-please + centralized mctl-gitops release-deploy wiring
