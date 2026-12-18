# Changelog

## [0.4.18](https://github.com/mrsimpson/agentic-office/compare/v0.4.17...v0.4.18) (2026-12-18)


### Features

* **ears:** show with --debug how a recording tells the voices apart ([#465](https://github.com/mrsimpson/agentic-office/issues/465)) ([b4baefb](https://github.com/mrsimpson/agentic-office/commit/b4baefb382e764d520099ce4a342e5075239647e))
* **ears:** show with voice debug how the ears judge each sentence ([59a44fb](https://github.com/mrsimpson/agentic-office/commit/59a44fb6d999fcf99be16cd01778fd79dd266ca5)), closes [#467](https://github.com/mrsimpson/agentic-office/issues/467)


### Bug fixes

* **ears:** let the voice print gate accept a lower match for short sentences ([bf418b9](https://github.com/mrsimpson/agentic-office/commit/bf418b9e9a567f3161b6302751bdb07788ea26af)), closes [#467](https://github.com/mrsimpson/agentic-office/issues/467)

## [0.4.17](https://github.com/mrsimpson/agentic-office/compare/v0.4.16...v0.4.17) (2026-12-14)


### Features

* **agent:** let the harness read the skills that the runner hands to it ([d29c7ac](https://github.com/mrsimpson/agentic-office/commit/d29c7acc96a518f69bba143accc8e065fb8aa233))
* **ears:** record a conversation in the room for a later import ([a500aed](https://github.com/mrsimpson/agentic-office/commit/a500aedb8e97a41ff1ceb29be1769b24bb6acc13))


### Bug fixes

* **agent:** allow the ingest tools under the default permission rule ([d7f4fee](https://github.com/mrsimpson/agentic-office/commit/d7f4fee001ea1ea1a38dc80a9c505001d21a95c9))
* **agent:** do not check the wake key in a run with a task ([254a492](https://github.com/mrsimpson/agentic-office/commit/254a492597a37e09e049b807d1dd8697380cbeae))

## [0.4.16](https://github.com/mrsimpson/agentic-office/compare/v0.4.15...v0.4.16) (2026-12-11)


### Features

* **agent:** name the kind of harness and start each kind the way the sandbox can confine it ([f6af2a0](https://github.com/mrsimpson/agentic-office/commit/f6af2a0535d3ae0922455e911f51a6396d7d35b4))
* **agent:** start the harness of an agent in a nono sandbox ([c00e297](https://github.com/mrsimpson/agentic-office/commit/c00e297e3e475af43f7d7978f84dab1c2229d0f7))
* **portal:** show the session ID in the details next to the minutes ([#451](https://github.com/mrsimpson/agentic-office/issues/451)) ([d90ab0f](https://github.com/mrsimpson/agentic-office/commit/d90ab0f770798ae758405b4fc868f26691f53f37))
* **portal:** show the session ID in the More panel of a titled session ([#450](https://github.com/mrsimpson/agentic-office/issues/450)) ([696f210](https://github.com/mrsimpson/agentic-office/commit/696f21089f3a752577d1929fa9fd8317da1437b8))
* **portal:** show the title of an imported session ([#445](https://github.com/mrsimpson/agentic-office/issues/445)) ([3df1943](https://github.com/mrsimpson/agentic-office/commit/3df1943cbe9f61d802ac6b5a08a6e867b58df5ca))
* **records:** the ingest state of a session decides the ingest queue ([#449](https://github.com/mrsimpson/agentic-office/issues/449)) ([f41c3ed](https://github.com/mrsimpson/agentic-office/commit/f41c3ed9ec6f454424277f989ca92c03d0044b64))
* **team-agents:** add office team-agent update ([7c9896e](https://github.com/mrsimpson/agentic-office/commit/7c9896e45b0d4ddb99ac7fc78df7dfa98517c9d8)), closes [#452](https://github.com/mrsimpson/agentic-office/issues/452)
* **voice:** speak agent utterances on the participant's device ([#456](https://github.com/mrsimpson/agentic-office/issues/456)) ([dea5e69](https://github.com/mrsimpson/agentic-office/commit/dea5e693d64cf3062fedad8d0b0a0532fa721266))


### Bug fixes

* **identity:** show a team agent without the version of its definition ([8e25608](https://github.com/mrsimpson/agentic-office/commit/8e25608c01dde8a579300d294e3957c1beaded44)), closes [#453](https://github.com/mrsimpson/agentic-office/issues/453)


### Documentation

* **architecture:** propose an ingest mark for sources that add nothing new ([#448](https://github.com/mrsimpson/agentic-office/issues/448)) ([360bf81](https://github.com/mrsimpson/agentic-office/commit/360bf81b83bbfb6e91ea0abe7c3e8ab3670bcf8a)), closes [#447](https://github.com/mrsimpson/agentic-office/issues/447)

## [0.4.15](https://github.com/mrsimpson/agentic-office/compare/v0.4.14...v0.4.15) (2026-12-07)


### Features

* let the author of a note say when its statement was made ([bc1691d](https://github.com/mrsimpson/agentic-office/commit/bc1691d914796885cc6c6c8dd02576155fe194a9)), closes [#442](https://github.com/mrsimpson/agentic-office/issues/442)


### Documentation

* **skill:** order imported sessions by their original time ([2d27999](https://github.com/mrsimpson/agentic-office/commit/2d27999c0d7fe310a2fad5a4d17f5ed15e326af1)), closes [#437](https://github.com/mrsimpson/agentic-office/issues/437)

## [0.4.14](https://github.com/mrsimpson/agentic-office/compare/v0.4.13...v0.4.14) (2026-12-06)


### Features

* **hub:** note taker condenses the stored minutes after the end ([da0affa](https://github.com/mrsimpson/agentic-office/commit/da0affa05f91dd4540a632f8ec9f3b2ed71c4a86)), closes [#435](https://github.com/mrsimpson/agentic-office/issues/435)
* **hub:** note taker writes lasting statements, curator promotes only those ([f9a8097](https://github.com/mrsimpson/agentic-office/commit/f9a809737e5341e7aca1c3ea30fee513c0476d5e)), closes [#435](https://github.com/mrsimpson/agentic-office/issues/435)
* **hub:** say in the role how to condense, and let the import skill follow it ([1676363](https://github.com/mrsimpson/agentic-office/commit/167636361c5ef234882a20086a778aa7f0163ec6)), closes [#435](https://github.com/mrsimpson/agentic-office/issues/435)
* keep the original time of imported sessions and their records ([2e55ceb](https://github.com/mrsimpson/agentic-office/commit/2e55ceb974e3b4b744050306e0632e3230b57434)), closes [#437](https://github.com/mrsimpson/agentic-office/issues/437)

## [0.4.13](https://github.com/mrsimpson/agentic-office/compare/v0.4.12...v0.4.13) (2026-12-02)


### Features

* **artifacts:** one render for artifacts on stage, portal and wiki ([#416](https://github.com/mrsimpson/agentic-office/issues/416)) ([8e5da6c](https://github.com/mrsimpson/agentic-office/commit/8e5da6cb12c13b5b37827002db2d69e70fb32d57))
* **ears:** choose the microphone and warn when it is silent ([#413](https://github.com/mrsimpson/agentic-office/issues/413)) ([d7587b6](https://github.com/mrsimpson/agentic-office/commit/d7587b6bbe8c2dbdb33bf7399482ebd4a172716d)), closes [#411](https://github.com/mrsimpson/agentic-office/issues/411)
* **slides:** store slide decks as Markdown in the Slidev format ([#405](https://github.com/mrsimpson/agentic-office/issues/405)) ([#409](https://github.com/mrsimpson/agentic-office/issues/409)) ([7431f60](https://github.com/mrsimpson/agentic-office/commit/7431f600b20e5f64e7183666c25330f70c0b2167))


### Bug fixes

* **stage:** end the turn after a typed message, one message list ([#415](https://github.com/mrsimpson/agentic-office/issues/415)) ([9c2b3fa](https://github.com/mrsimpson/agentic-office/commit/9c2b3faaf408b15a20136d581992f6ee66f45853))

## [0.4.12](https://github.com/mrsimpson/agentic-office/compare/v0.4.11...v0.4.12) (2026-12-02)


### Features

* add a script to end and release the imported sessions ([d99db90](https://github.com/mrsimpson/agentic-office/commit/d99db9091afedf8d9a85382070c7321f0fbe5b4d))
* add protokollant skill ([ff84f22](https://github.com/mrsimpson/agentic-office/commit/ff84f228cc3c6bf37819fe7911a657bb8cb6b415))
* base the protokollant on the note-taker and curator templates ([d92f1de](https://github.com/mrsimpson/agentic-office/commit/d92f1de3df174f3051cdafafbbf94ea8bb81aaed))
* capture Claude Code sessions in the office ([3dc3681](https://github.com/mrsimpson/agentic-office/commit/3dc36811c3cb00a2e67dadf4e77d320da352e15d))
* let the protokollant record decisions on its own ([a66671b](https://github.com/mrsimpson/agentic-office/commit/a66671b35f2424dccb7fc3fc789762a26042d15a))
* record decisions with title, context and consequences ([d3997db](https://github.com/mrsimpson/agentic-office/commit/d3997dbfb7da3d714c8c8e018cc7d32ddce6f6be))
* record guiding principles as decisions ([6c42349](https://github.com/mrsimpson/agentic-office/commit/6c423497316a765f18e2d6dde8608827a4bfa638))
* **skill:** add export2office script for exported session files ([f16b678](https://github.com/mrsimpson/agentic-office/commit/f16b678cc572ed608dad59fa20a70df10604f8a9))
* write minutes instead of a protocol note ([bc5c71b](https://github.com/mrsimpson/agentic-office/commit/bc5c71b9e2da7207eeef624db23eecf68a32b64d))
* write notes, minutes and pages in English ([54307d6](https://github.com/mrsimpson/agentic-office/commit/54307d658635618c1b166e613fe355221bea8d96))


### Bug fixes

* do not check the architecture status of a decision ([5f9c06f](https://github.com/mrsimpson/agentic-office/commit/5f9c06f0c435f6776c574f2d9f5ffaf9c78307cd))
* **docs:** fetch the demo videos from the right address ([#394](https://github.com/mrsimpson/agentic-office/issues/394)) ([71ebf80](https://github.com/mrsimpson/agentic-office/commit/71ebf805b6452d4373acdc0374513d3e4152c8b8))
* keep only human messages in the import of the running session ([48c1277](https://github.com/mrsimpson/agentic-office/commit/48c127771d1149ac2dca06cfd1c8e5d2bd19787a))
* keep the import of the running session stable ([14c19a2](https://github.com/mrsimpson/agentic-office/commit/14c19a276dfeeb644e8cd198105f61cd6e9e52cf))
* **portal:** make notes, wiki documents and the minutes panel readable ([#403](https://github.com/mrsimpson/agentic-office/issues/403)) ([e5b67f6](https://github.com/mrsimpson/agentic-office/commit/e5b67f6b515625cbe856dcbbe3ee47e406b3ceff))
* **stage:** let a guest enter with a browser, and add a film about guests ([#398](https://github.com/mrsimpson/agentic-office/issues/398)) ([678c8ad](https://github.com/mrsimpson/agentic-office/commit/678c8ad3dc2d9086ea85fe1b4299e760360edd19))


### Documentation

* add the handbook and the prompt templates to the skill ([364057a](https://github.com/mrsimpson/agentic-office/commit/364057a349fedf50d2ec813ce7658973957eb5c7))
* every parallel agent works in its own worktree ([4337671](https://github.com/mrsimpson/agentic-office/commit/4337671d5d46b0afd268164b1b44970d30106cb4))
* give the docsite a square icon and the start page a title ([#400](https://github.com/mrsimpson/agentic-office/issues/400)) ([3380603](https://github.com/mrsimpson/agentic-office/commit/33806031a20ebe5637cff5e46799e2ee89422fad))
* give the docsite the look of the demo videos and a lighter start page ([6ac5e9b](https://github.com/mrsimpson/agentic-office/commit/6ac5e9b9e6bd8516d965e2fd44ab0ed3e15b3a26))
* say that the office works next to the video call, and move the films to a page ([f6d9521](https://github.com/mrsimpson/agentic-office/commit/f6d9521e8c28dd2436e4564397bb0250e7b5375e))
* show two demo videos on the start page, and add the tool that films them ([#391](https://github.com/mrsimpson/agentic-office/issues/391)) ([d0b5ba7](https://github.com/mrsimpson/agentic-office/commit/d0b5ba756f43a43e2ecf89c45f57eda75cfaba04))
* translate the coding-sessions-to-office skill to English ([c2bcb83](https://github.com/mrsimpson/agentic-office/commit/c2bcb83ae26d9516a8c6581cb5f815feb5853e78))


### Refactoring

* rename the skill to coding-sessions-to-office and move its scripts into it ([55bbfac](https://github.com/mrsimpson/agentic-office/commit/55bbfac604ffabf55ab5bf2e2fb8ca91f21340af))

## [0.4.11](https://github.com/mrsimpson/agentic-office/compare/v0.4.10...v0.4.11) (2026-12-01)


### Features

* **cli:** show the session in the terminal on meeting join ([#388](https://github.com/mrsimpson/agentic-office/issues/388)) ([188c3cc](https://github.com/mrsimpson/agentic-office/commit/188c3cc1a10dd277da2dcc16c43192eff89e733a)), closes [#387](https://github.com/mrsimpson/agentic-office/issues/387) [#277](https://github.com/mrsimpson/agentic-office/issues/277)
* **hub:** expose the hub version at GET /version ([#390](https://github.com/mrsimpson/agentic-office/issues/390)) ([b82e8c8](https://github.com/mrsimpson/agentic-office/commit/b82e8c8f4a4a4a4edab50fc54a114aa30de4e5fe))

## [0.4.10](https://github.com/mrsimpson/agentic-office/compare/v0.4.9...v0.4.10) (2026-12-01)


### Features

* guests in a session, typing on the stage, end with the last member ([#369](https://github.com/mrsimpson/agentic-office/issues/369)) ([80c6d43](https://github.com/mrsimpson/agentic-office/commit/80c6d437b257d6e4740e774a120c4f30b9f04fe3))
* **session:** migrate sessions of an older schema to the schema of the hub ([#371](https://github.com/mrsimpson/agentic-office/issues/371)) ([e4491bd](https://github.com/mrsimpson/agentic-office/commit/e4491bd5e5e57b201d8e8afd83beaf3a73ac5eb1))
* **stage:** give a guest a prompt for a coding agent, and a guide for guests ([#386](https://github.com/mrsimpson/agentic-office/issues/386)) ([2f6199e](https://github.com/mrsimpson/agentic-office/commit/2f6199e525fa10f7043c653514178cc12d06ad1f))

## [0.4.9](https://github.com/mrsimpson/agentic-office/compare/v0.4.8...v0.4.9) (2026-11-30)


### Features

* **agent:** extra MCP servers and a startup command ([#363](https://github.com/mrsimpson/agentic-office/issues/363)) ([2f42407](https://github.com/mrsimpson/agentic-office/commit/2f42407b939706e59b370a7c803bf8f7d056cf9d))
* **agent:** run one task without a session ([#356](https://github.com/mrsimpson/agentic-office/issues/356)) ([1fa0a69](https://github.com/mrsimpson/agentic-office/commit/1fa0a6996c74f987e2dd13dac150574b33050581))
* **cli:** add --open to office portal link ([#348](https://github.com/mrsimpson/agentic-office/issues/348)) ([88f2faa](https://github.com/mrsimpson/agentic-office/commit/88f2faa943c9a365558642973ea3d8f6448a31ee))
* **records:** add Nygard sections to decision records ([#359](https://github.com/mrsimpson/agentic-office/issues/359)) ([9e9227a](https://github.com/mrsimpson/agentic-office/commit/9e9227ae8bc1ba9388942e021a2dce7af25165f5)), closes [#355](https://github.com/mrsimpson/agentic-office/issues/355)
* **session:** let a participant correct an utterance ([#357](https://github.com/mrsimpson/agentic-office/issues/357)) ([9e84692](https://github.com/mrsimpson/agentic-office/commit/9e84692e772e00884d95baad25b44a8a9ff2a9f5)), closes [#354](https://github.com/mrsimpson/agentic-office/issues/354)
* **tenant:** ship agent templates and assign them to team agents ([#361](https://github.com/mrsimpson/agentic-office/issues/361)) ([4f35444](https://github.com/mrsimpson/agentic-office/commit/4f35444e8b5f718b9bbc3d20bb9197d9558237ca))


### Documentation

* make "give your agent the skill" the first advice ([#367](https://github.com/mrsimpson/agentic-office/issues/367)) ([c1735c0](https://github.com/mrsimpson/agentic-office/commit/c1735c0f36261a00f83be83edea10a480649f7c1))
* structure the documentation after Diátaxis ([#365](https://github.com/mrsimpson/agentic-office/issues/365)) ([04c80bb](https://github.com/mrsimpson/agentic-office/commit/04c80bb2dea92a5fcf1c76a14f3de0a6dafc0dcc))

## [0.4.8](https://github.com/mrsimpson/agentic-office/compare/v0.4.7...v0.4.8) (2026-11-30)


### Bug fixes

* **ci:** check out the signing script in the release job ([#346](https://github.com/mrsimpson/agentic-office/issues/346)) ([da77bd8](https://github.com/mrsimpson/agentic-office/commit/da77bd89bda9529ccffd553377b9df20b74a2abb))

## [0.4.7](https://github.com/mrsimpson/agentic-office/compare/v0.4.6...v0.4.7) (2026-11-30)


### Features

* **client:** add office update with signed release manifests ([#343](https://github.com/mrsimpson/agentic-office/issues/343)) ([38be38a](https://github.com/mrsimpson/agentic-office/commit/38be38a271e693bdf2de1219b4273ba734908a72))
* **client:** pin the production release key ([#344](https://github.com/mrsimpson/agentic-office/issues/344)) ([7e6a075](https://github.com/mrsimpson/agentic-office/commit/7e6a0751f8a188415b73291c1ab09878fca9ee87))
* **session:** list returns the time of the last message ([#339](https://github.com/mrsimpson/agentic-office/issues/339)) ([6290e12](https://github.com/mrsimpson/agentic-office/commit/6290e1205716d81e16ff670366a72df1ca3f1ad7)), closes [#338](https://github.com/mrsimpson/agentic-office/issues/338)

## [0.4.6](https://github.com/mrsimpson/agentic-office/compare/v0.4.5...v0.4.6) (2026-11-29)


### Features

* **cli:** set, show and remove the theme of a tenant ([#336](https://github.com/mrsimpson/agentic-office/issues/336)) ([06c17d2](https://github.com/mrsimpson/agentic-office/commit/06c17d274052490c3d72e6de2346d28e044617b0))
* **portal:** open on the wiki of the tenant and add a navigation shell ([#312](https://github.com/mrsimpson/agentic-office/issues/312)) ([037bdbf](https://github.com/mrsimpson/agentic-office/commit/037bdbf592d04ecfb560ebbc726a82c2e7fb5517))
* **portal:** show one view of a session at a time and the minutes as a page ([#313](https://github.com/mrsimpson/agentic-office/issues/313)) ([9897768](https://github.com/mrsimpson/agentic-office/commit/9897768a56f15b2cff22a6891fa6c7af3e4fea64))
* **stage:** show the minutes first, then bots and what needs a human ([#311](https://github.com/mrsimpson/agentic-office/issues/311)) ([affa727](https://github.com/mrsimpson/agentic-office/commit/affa7276c3c566439a70ff2eb262ff502f4c3e34))
* **tenant:** accept, check and store a theme bundle for a tenant ([#334](https://github.com/mrsimpson/agentic-office/issues/334)) ([23db15a](https://github.com/mrsimpson/agentic-office/commit/23db15a4b39d5e438006f5dd551a0d369f78cd81))
* **ui:** add a fixture preview of the stage and portal pages ([#309](https://github.com/mrsimpson/agentic-office/issues/309)) ([21323af](https://github.com/mrsimpson/agentic-office/commit/21323af97e5775efcf80f14ba9a1856a5b7e2ced))
* **ui:** apply the theme of the tenant on the stage and the portal ([af4e644](https://github.com/mrsimpson/agentic-office/commit/af4e644eeb015aa8bd68fa0f5695f6d85e5420f0))
* **ui:** build the DB theme as a bundle for a tenant, and remove the build-time theme ([#337](https://github.com/mrsimpson/agentic-office/issues/337)) ([769d918](https://github.com/mrsimpson/agentic-office/commit/769d918297823357f352c955beb6016b66719b03))
* **ui:** preview the pages in the DB theme, as an opt-in local build ([#317](https://github.com/mrsimpson/agentic-office/issues/317)) ([e36db5b](https://github.com/mrsimpson/agentic-office/commit/e36db5b2492b7fb3639b0ba3fd690ed768e1f7bc))
* **ui:** serve the DB UX base style sheet and a neutral theme ([#310](https://github.com/mrsimpson/agentic-office/issues/310)) ([23e7254](https://github.com/mrsimpson/agentic-office/commit/23e725430be154af906a89fcc21afdc0f676b00d))


### Bug fixes

* **ui:** remove the doubled trim notice and raise contrast of muted text and danger buttons ([#324](https://github.com/mrsimpson/agentic-office/issues/324)) ([91a3a09](https://github.com/mrsimpson/agentic-office/commit/91a3a097fecbda0322659b7d4866a9cce9c64ad7))
* **ui:** use one surface style for boxes, white with a border ([#320](https://github.com/mrsimpson/agentic-office/issues/320)) ([11c23ed](https://github.com/mrsimpson/agentic-office/commit/11c23edf087cab45c442dba5cb76562dd24bfbcc))


### Documentation

* **arch:** propose dec-tenant-theme, a checked theme bundle for each tenant ([#327](https://github.com/mrsimpson/agentic-office/issues/327)) ([23eddd1](https://github.com/mrsimpson/agentic-office/commit/23eddd15425fb9a65b009fc205e06bd45cbbf395))
* **arch:** propose dec-ui-base, the DB UX style sheets for stage and portal ([#304](https://github.com/mrsimpson/agentic-office/issues/304)) ([e120e12](https://github.com/mrsimpson/agentic-office/commit/e120e1277b1634dce54661b5976551bbddb2ba98)), closes [#294](https://github.com/mrsimpson/agentic-office/issues/294)
* **arch:** remove the evidence row about the default theme ([7df6133](https://github.com/mrsimpson/agentic-office/commit/7df6133c18ff89ed12408c7946fa495e3cf6f69b))
* describe the new stage, ui-dev and the style sheet build ([#314](https://github.com/mrsimpson/agentic-office/issues/314)) ([c960534](https://github.com/mrsimpson/agentic-office/commit/c9605341c741d62930986afcfa122a0352fcc186))
* **ui:** describe how to get the decrypted DB fonts for THEME=db ([#322](https://github.com/mrsimpson/agentic-office/issues/322)) ([96f3494](https://github.com/mrsimpson/agentic-office/commit/96f34941b3a984ea4ba0c50a8e6714cf0cac33b4))


### Refactoring

* **ui:** drop the default theme ([5598a33](https://github.com/mrsimpson/agentic-office/commit/5598a33ff3b23e2f54b7a9ba86490003fdadf0f6))
* **ui:** embed templates and style sheets of stage and portal as files ([#306](https://github.com/mrsimpson/agentic-office/issues/306)) ([e933396](https://github.com/mrsimpson/agentic-office/commit/e9333962cc5441f8d2c8a6a8f26fdd3fd5305334)), closes [#295](https://github.com/mrsimpson/agentic-office/issues/295)

## [0.4.5](https://github.com/mrsimpson/agentic-office/compare/v0.4.4...v0.4.5) (2026-11-27)


### Features

* **client:** open the stage in the browser after join ([#292](https://github.com/mrsimpson/agentic-office/issues/292)) ([b84fc18](https://github.com/mrsimpson/agentic-office/commit/b84fc1873f769f9a07efbf4a504d623192e00c68)), closes [#291](https://github.com/mrsimpson/agentic-office/issues/291)
* **ears:** voice print for loudspeakers and an overlap hint ([#289](https://github.com/mrsimpson/agentic-office/issues/289)) ([ec60d9c](https://github.com/mrsimpson/agentic-office/commit/ec60d9cb8367ab80d4ac8e35f7692cb0a55d3a02))

## [0.4.4](https://github.com/mrsimpson/agentic-office/compare/v0.4.3...v0.4.4) (2026-11-26)


### Features

* **agentrunner:** instruct agents how to take part in a conversation ([#287](https://github.com/mrsimpson/agentic-office/issues/287)) ([fba76c0](https://github.com/mrsimpson/agentic-office/commit/fba76c09d3f32bb41d725e2bdcf98158d7e4a355))

## [0.4.3](https://github.com/mrsimpson/agentic-office/compare/v0.4.2...v0.4.3) (2026-11-25)


### Features

* run a team agent without a human with a key of its own ([#284](https://github.com/mrsimpson/agentic-office/issues/284)) ([6a4d885](https://github.com/mrsimpson/agentic-office/commit/6a4d885373a8dab643b6d2806af685d43ea29604)), closes [#278](https://github.com/mrsimpson/agentic-office/issues/278)
* **session,portal:** trim and soft-delete an ended session ([#283](https://github.com/mrsimpson/agentic-office/issues/283)) ([56b40b8](https://github.com/mrsimpson/agentic-office/commit/56b40b801648c8674f6974461cf47315996ae857))
* team agents with a token as the agent and a shared definition file ([#281](https://github.com/mrsimpson/agentic-office/issues/281)) ([5c27ad0](https://github.com/mrsimpson/agentic-office/commit/5c27ad032e46819c2857911fcd65377057ac027c))


### Documentation

* **architecture:** add runtime scenarios for team agents; stop the runner of an ended team agent ([#282](https://github.com/mrsimpson/agentic-office/issues/282)) ([dfedc0d](https://github.com/mrsimpson/agentic-office/commit/dfedc0d8ed72f40fc4028c1ee2c8a1a439eecf17)), closes [#278](https://github.com/mrsimpson/agentic-office/issues/278)
* **architecture:** propose team agents with a shared identity and no shared key ([#279](https://github.com/mrsimpson/agentic-office/issues/279)) ([5b8ac54](https://github.com/mrsimpson/agentic-office/commit/5b8ac546332090d4d75c17ba76e7c6b867d87642))
* **architecture:** state each fact once, in its owner element ([#285](https://github.com/mrsimpson/agentic-office/issues/285)) ([439496e](https://github.com/mrsimpson/agentic-office/commit/439496e1c597381167971cfe996e628b0fee54dc))

## [0.4.2](https://github.com/mrsimpson/agentic-office/compare/v0.4.1...v0.4.2) (2026-11-24)


### Features

* **agentrunner:** agents present an artifact on the stage after they worked on it ([#275](https://github.com/mrsimpson/agentic-office/issues/275)) ([6d3614b](https://github.com/mrsimpson/agentic-office/commit/6d3614b2989b86c67bb3549a582ceccc38ecc63a)), closes [#273](https://github.com/mrsimpson/agentic-office/issues/273)
* **stage:** tabs open an artifact in the own browser; a new shared focus pulses ([#276](https://github.com/mrsimpson/agentic-office/issues/276)) ([e4981e5](https://github.com/mrsimpson/agentic-office/commit/e4981e59b0838db6e9f9d32ea8ebd516af13d39c)), closes [#274](https://github.com/mrsimpson/agentic-office/issues/274)


### Bug fixes

* **client,hub:** honor XDG_CONFIG_HOME on every system and run the tests on macOS ([#269](https://github.com/mrsimpson/agentic-office/issues/269)) ([a0a7fed](https://github.com/mrsimpson/agentic-office/commit/a0a7feda52565d1b3ac77fd660bbcf88aa8da856)), closes [#266](https://github.com/mrsimpson/agentic-office/issues/266)
* **client:** restart a failed harness and deliver again what it missed ([#272](https://github.com/mrsimpson/agentic-office/issues/272)) ([ecd82fb](https://github.com/mrsimpson/agentic-office/commit/ecd82fb8bd227e95e4e50a1021f9ed02f18e8fac)), closes [#271](https://github.com/mrsimpson/agentic-office/issues/271)

## [0.4.1](https://github.com/mrsimpson/agentic-office/compare/v0.4.0...v0.4.1) (2026-11-22)


### Features

* **stage:** participants as small signs in the header, a transcript that scrolls ([#264](https://github.com/mrsimpson/agentic-office/issues/264)) ([a486af7](https://github.com/mrsimpson/agentic-office/commit/a486af71c76fea4eb5c7b55e85e3441038758b0a))


### Bug fixes

* **stage:** show the staged artifacts of the session on its stage ([#268](https://github.com/mrsimpson/agentic-office/issues/268)) ([c8ba062](https://github.com/mrsimpson/agentic-office/commit/c8ba062a3531c97cbae149c18d9ba1c1c43227fc)), closes [#267](https://github.com/mrsimpson/agentic-office/issues/267)

## [0.4.0](https://github.com/mrsimpson/agentic-office/compare/v0.3.1...v0.4.0) (2026-11-20)


### Features

* **cli,stage:** print the stage link after join and link the stage to the portal ([#260](https://github.com/mrsimpson/agentic-office/issues/260)) ([a99dafb](https://github.com/mrsimpson/agentic-office/commit/a99dafb7765d9301a27d8574201f6ba27a462ae8))
* **import:** extend an imported session with a longer version of the same conversation ([#258](https://github.com/mrsimpson/agentic-office/issues/258)) ([5c14e90](https://github.com/mrsimpson/agentic-office/commit/5c14e902ce5aa0e02bcfc1a885ec963be916968d)), closes [#257](https://github.com/mrsimpson/agentic-office/issues/257) [#51](https://github.com/mrsimpson/agentic-office/issues/51)

## [0.3.1](https://github.com/mrsimpson/agentic-office/compare/v0.3.0...v0.3.1) (2026-11-20)


### Bug fixes

* **portal:** send the origin with forms, so a browser can release a session ([#255](https://github.com/mrsimpson/agentic-office/issues/255)) ([82807df](https://github.com/mrsimpson/agentic-office/commit/82807df728da57d4a1a1a64c6fda873c5d0c683b)), closes [#254](https://github.com/mrsimpson/agentic-office/issues/254)


### Chores

* **release:** record 0.3.0, which was tagged without the release pull request ([#256](https://github.com/mrsimpson/agentic-office/issues/256)) ([6e28ea3](https://github.com/mrsimpson/agentic-office/commit/6e28ea30932f9afeb314686dc7b60688543b046d))

## [0.3.0](https://github.com/mrsimpson/agentic-office/compare/v0.2.0...v0.3.0) (2026-11-20)


### ⚠ BREAKING CHANGES

* office meeting events and every read of a session by a member who never joined it fail with not_found.
* office admin link, /admin/ and CreateAdminLink/ExchangeAdminLink are gone; use office portal link, /portal/ and CreatePortalLink/ExchangePortalLink.

### Features

* **agentrunner:** ask the agent once when its reply stayed in its chat ([#175](https://github.com/mrsimpson/agentic-office/issues/175)) ([c305c23](https://github.com/mrsimpson/agentic-office/commit/c305c23552744ce333dead9a15260ab9b7386ca1)), closes [#170](https://github.com/mrsimpson/agentic-office/issues/170)
* **agentrunner:** hand the office-memory skill to the harness ([#222](https://github.com/mrsimpson/agentic-office/issues/222)) ([ba60f33](https://github.com/mrsimpson/agentic-office/commit/ba60f33f388ef3884460ceedfa3c8f58c6956d32))
* **archive:** a staging repository per tenant ([#211](https://github.com/mrsimpson/agentic-office/issues/211)) ([2e007d6](https://github.com/mrsimpson/agentic-office/commit/2e007d64c81cc6354442f8c9883741c7f212b2ea)), closes [#199](https://github.com/mrsimpson/agentic-office/issues/199)
* **archive:** discard a staged artifact that the release kept back ([#237](https://github.com/mrsimpson/agentic-office/issues/237)) ([a188536](https://github.com/mrsimpson/agentic-office/commit/a188536cbb47df56b6e3dfdfd71532cc9bf79bda))
* **artifacts:** each type describes its files for the wiki ([#229](https://github.com/mrsimpson/agentic-office/issues/229)) ([5137616](https://github.com/mrsimpson/agentic-office/commit/513761696d596da7668bf847110ee7ab28cdc3b0))
* **cli:** help for command groups and suggestions for unknown commands ([#184](https://github.com/mrsimpson/agentic-office/issues/184)) ([10a15f0](https://github.com/mrsimpson/agentic-office/commit/10a15f0ae39ff5b0ddc4089e5c6baf31018fd073)), closes [#183](https://github.com/mrsimpson/agentic-office/issues/183)
* **documents:** front matter schema and hints for broken links ([#224](https://github.com/mrsimpson/agentic-office/issues/224)) ([dccf2bf](https://github.com/mrsimpson/agentic-office/commit/dccf2bf59c18897d5ef6eb6ef9e451cac46ed220)), closes [#205](https://github.com/mrsimpson/agentic-office/issues/205)
* **gitaccess:** push rules protect stubs; a check for documents ([#221](https://github.com/mrsimpson/agentic-office/issues/221)) ([a1f2fd8](https://github.com/mrsimpson/agentic-office/commit/a1f2fd87400be2391a4fec108749338cce0b53c4))
* list the sessions that a user may see, in the portal and the CLI (if-session-list) ([#185](https://github.com/mrsimpson/agentic-office/issues/185)) ([bca2e70](https://github.com/mrsimpson/agentic-office/commit/bca2e708522d8ec236b8cd5295d92bc81ed5f178))
* only participants, the importer, tenant admins and stage links read a session ([#189](https://github.com/mrsimpson/agentic-office/issues/189)) ([6dedccd](https://github.com/mrsimpson/agentic-office/commit/6dedccdbb74fc73c7f8962e12d5da687b2ce84ec)), closes [#187](https://github.com/mrsimpson/agentic-office/issues/187) [#179](https://github.com/mrsimpson/agentic-office/issues/179)
* **portal:** read one session: minutes, decisions, tasks, notes and transcript ([#191](https://github.com/mrsimpson/agentic-office/issues/191)) ([3b0a9a1](https://github.com/mrsimpson/agentic-office/commit/3b0a9a1eb46bdc1fadc5d15726799e15b7ff1b80)), closes [#188](https://github.com/mrsimpson/agentic-office/issues/188) [#179](https://github.com/mrsimpson/agentic-office/issues/179)
* **portal:** release status, staged artifacts, release and objection; refuse quotes off the record ([#223](https://github.com/mrsimpson/agentic-office/issues/223)) ([6550891](https://github.com/mrsimpson/agentic-office/commit/655089108a59371a348e74c88c696665bbcf9e3b))
* **portal:** show the wiki of a tenant with index, references and search ([#236](https://github.com/mrsimpson/agentic-office/issues/236)) ([8c12b47](https://github.com/mrsimpson/agentic-office/commit/8c12b473918ed4beb0a3aaff6c173b4f15ffec07)), closes [#208](https://github.com/mrsimpson/agentic-office/issues/208)
* **records:** staged minutes, notes and decisions, with stubs ([#216](https://github.com/mrsimpson/agentic-office/issues/216)) ([0a655eb](https://github.com/mrsimpson/agentic-office/commit/0a655eb6ee6e831bc1dd21a673556d6280af19df))
* **records:** store notes as Markdown with front matter and tags ([#210](https://github.com/mrsimpson/agentic-office/issues/210)) ([62a0b21](https://github.com/mrsimpson/agentic-office/commit/62a0b211640cea5db029c3539882ee0902e6537e))
* **session:** release status, release and objection, durable deadlines ([#214](https://github.com/mrsimpson/agentic-office/issues/214)) ([88a093a](https://github.com/mrsimpson/agentic-office/commit/88a093a7a0625921e2a26b3f9f79cd45721aa566))
* show the activity of agents on the stage (dec-agent-activity) ([#178](https://github.com/mrsimpson/agentic-office/issues/178)) ([3516c9e](https://github.com/mrsimpson/agentic-office/commit/3516c9ee39c2bd1c07552aeb2fd26fec28431944))
* stage documents and slide decks of a session, with stubs ([#218](https://github.com/mrsimpson/agentic-office/issues/218)) ([3771ff0](https://github.com/mrsimpson/agentic-office/commit/3771ff0ca9f054a6eeb71a5a33178d98efe1dc75))
* the portal replaces the admin view (dec-web-portal) ([#181](https://github.com/mrsimpson/agentic-office/issues/181)) ([2938f69](https://github.com/mrsimpson/agentic-office/commit/2938f690d67f977b30d1186cc4f1499d546ff89e))
* **wiki:** give the trust data of an artifact to the portal ([#247](https://github.com/mrsimpson/agentic-office/issues/247)) ([3af7d98](https://github.com/mrsimpson/agentic-office/commit/3af7d9804e525f4f8cb29a654f03e67416adc7e0)), closes [#235](https://github.com/mrsimpson/agentic-office/issues/235)
* **wiki:** wiki part with index, backlinks, broken links, search and ingest queue ([#234](https://github.com/mrsimpson/agentic-office/issues/234)) ([3fb9ed0](https://github.com/mrsimpson/agentic-office/commit/3fb9ed09d5791cc4e706f01af3616d15e8344951))


### Bug fixes

* **archive:** release replaces a path only where it holds the recorded stub ([#233](https://github.com/mrsimpson/agentic-office/issues/233)) ([9284ebd](https://github.com/mrsimpson/agentic-office/commit/9284ebd65476d554dbba3b20e1d38eb075bc3755))
* **hub:** check the start before writing, refuse a certificate that misses a host ([#186](https://github.com/mrsimpson/agentic-office/issues/186)) ([503e0d9](https://github.com/mrsimpson/agentic-office/commit/503e0d959f00169d66de640043efa236b0547c59)), closes [#182](https://github.com/mrsimpson/agentic-office/issues/182)
* **session:** refuse a release because of quotes with an error ([#232](https://github.com/mrsimpson/agentic-office/issues/232)) ([03fb05d](https://github.com/mrsimpson/agentic-office/commit/03fb05d3dcd030a16add25ef8caae9a314d7cd9f)), closes [#230](https://github.com/mrsimpson/agentic-office/issues/230)


### Documentation

* add the office-assistant skill ([3b9eb4d](https://github.com/mrsimpson/agentic-office/commit/3b9eb4ddd2fb724cb19fa763f0be3f7abc153b34))
* **architecture:** a wiki of the tenant and the release of what a session creates ([#196](https://github.com/mrsimpson/agentic-office/issues/196)) ([c5f0357](https://github.com/mrsimpson/agentic-office/commit/c5f0357d6653193092a006c66bf6e94061bd1384))
* **architecture:** model the skills as a building block ([b6757aa](https://github.com/mrsimpson/agentic-office/commit/b6757aa63d918310a8e3ea4c42c9d87761e2bc9b))
* **architecture:** name the hints in the CLI and the MCP tools ([#225](https://github.com/mrsimpson/agentic-office/issues/225)) ([8098fd7](https://github.com/mrsimpson/agentic-office/commit/8098fd76b82aa6a53695ea99ffde89bcb50cf296)), closes [#205](https://github.com/mrsimpson/agentic-office/issues/205)
* move the link example of the user guide into a code block ([#227](https://github.com/mrsimpson/agentic-office/issues/227)) ([5d7d1af](https://github.com/mrsimpson/agentic-office/commit/5d7d1af11cee2e2a52c0786de471bea160cff64d)), closes [#226](https://github.com/mrsimpson/agentic-office/issues/226)

## [0.2.0](https://github.com/mrsimpson/agentic-office/compare/v0.1.2...v0.2.0) (2026-11-16)


### ⚠ BREAKING CHANGES

* data of a hub that was created before this change is not supported, and there is no migration. Start with an empty data directory. The artifact repository of a tenant is a bare repository that starts with a first commit; the session logs lie in a second repository per tenant; every stored YAML file names its schema in a schema field; slides no longer store the rendered HTML; the answer to the sign-in with a key carries the display name of the participant.

### Features

* artifacts reach the participant's computer through Git (dec-artifact-sync) ([#145](https://github.com/mrsimpson/agentic-office/issues/145)) ([7dba1c9](https://github.com/mrsimpson/agentic-office/commit/7dba1c9d9587607cf1cf36bb0836c52a91095c26))
* **docs:** add llms.txt and a setup guide for agents; link back from the architecture ([#143](https://github.com/mrsimpson/agentic-office/issues/143)) ([800a32d](https://github.com/mrsimpson/agentic-office/commit/800a32d57270db6dc5342d6ac15df0255aa7e807))
* **docs:** publish a documentation site with the user guide, the command reference and the architecture ([#141](https://github.com/mrsimpson/agentic-office/issues/141)) ([380605c](https://github.com/mrsimpson/agentic-office/commit/380605c81730ad65b9e173bdc51b31e4d728b39f))


### Documentation

* **architecture:** accept dec-hub-profiles; a contract test uses the protocol of its interface ([#137](https://github.com/mrsimpson/agentic-office/issues/137)) ([475395b](https://github.com/mrsimpson/agentic-office/commit/475395bdf4cbc93da3ba73cc945a7bb5f09c571b)), closes [#131](https://github.com/mrsimpson/agentic-office/issues/131) [#134](https://github.com/mrsimpson/agentic-office/issues/134)
* **architecture:** keep decisions and concepts at the level of responsibility; add the arc42-language skill ([#144](https://github.com/mrsimpson/agentic-office/issues/144)) ([217b1e6](https://github.com/mrsimpson/agentic-office/commit/217b1e6c16c408dffd068d5e2143b9cadbf0105b))

## [0.1.2](https://github.com/mrsimpson/agentic-office/compare/v0.1.1...v0.1.2) (2026-11-15)


### Features

* **client:** hub, tenant and certificate in config.yaml, named hub profiles ([#132](https://github.com/mrsimpson/agentic-office/issues/132)) ([556cf78](https://github.com/mrsimpson/agentic-office/commit/556cf78059ea5a3147d87b78a76b6985c03e8723)), closes [#130](https://github.com/mrsimpson/agentic-office/issues/130)


### Documentation

* slim the README, move process and configuration to the user guide, explain every command with --help ([#135](https://github.com/mrsimpson/agentic-office/issues/135)) ([d605626](https://github.com/mrsimpson/agentic-office/commit/d6056268557e324cafa8a2b0ab979483cb087e69))

## [0.1.1](https://github.com/mrsimpson/agentic-office/compare/v0.1.0...v0.1.1) (2026-11-14)


### Features

* **hub:** add GET /healthz for container probes ([#128](https://github.com/mrsimpson/agentic-office/issues/128)) ([bb4e96c](https://github.com/mrsimpson/agentic-office/commit/bb4e96cd02c34b33edb3a544de069dbc7009ca18))

## [0.1.0](https://github.com/mrsimpson/agentic-office/compare/v0.0.4...v0.1.0) (2026-11-13)


### Features

* semantic versioning from conventional commits ([#123](https://github.com/mrsimpson/agentic-office/issues/123)) ([d671a8c](https://github.com/mrsimpson/agentic-office/commit/d671a8cf27ded3befa63d59a347fcd038549a0ab))
