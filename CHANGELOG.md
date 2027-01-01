# Changelog

## [1.2.1](https://github.com/autarchy-ai/starchart/compare/v1.2.0...v1.2.1) (2026-12-31)


### Bug Fixes

* scan numbered Python migration modules ([a698185](https://github.com/autarchy-ai/starchart/commit/a698185021069b616d40eed9aaf138e6bbcd679a))
* scan numbered Python migration modules ([#252](https://github.com/autarchy-ai/starchart/issues/252)) ([27445bb](https://github.com/autarchy-ai/starchart/commit/27445bbe9f5ddc0dc90f93cb3fd7280357485bbc))

## [1.2.0](https://github.com/autarchy-ai/starchart/compare/v1.1.0...v1.2.0) (2026-12-30)


### Features

* add offline architecture views ([#157](https://github.com/autarchy-ai/starchart/issues/157)) ([960e809](https://github.com/autarchy-ai/starchart/commit/960e809f476489aacc2396cf1ac40598f1f76c99))
* check system interface permissions from local import reports ([#159](https://github.com/autarchy-ai/starchart/issues/159)) ([2dbb476](https://github.com/autarchy-ai/starchart/commit/2dbb4765ee984c7ed444e9e1d099a0585ce29440))
* combine source selectors and permitted packages in rules ([#238](https://github.com/autarchy-ai/starchart/issues/238)) ([fb7ba35](https://github.com/autarchy-ai/starchart/commit/fb7ba35d9c55b904b1639808359b4d6cab1ef96a))
* compare a trial import removal or ownership change ([#185](https://github.com/autarchy-ai/starchart/issues/185)) ([b9f357c](https://github.com/autarchy-ai/starchart/commit/b9f357cbb6e277769a49df4e0531ab49cefc0397))
* compare component dependencies and explain new cycles ([#170](https://github.com/autarchy-ai/starchart/issues/170)) ([c9c7563](https://github.com/autarchy-ai/starchart/commit/c9c75636f1a38811b309413445b488cdbc668644))
* compare exported Go APIs with declared interfaces ([#225](https://github.com/autarchy-ai/starchart/issues/225)) ([73dbda3](https://github.com/autarchy-ai/starchart/commit/73dbda3aa7faf81d1f18ba0393e9fbbf13785cfc))
* derive candidate components and layers from package dependencies ([#233](https://github.com/autarchy-ai/starchart/issues/233)) ([f484692](https://github.com/autarchy-ai/starchart/commit/f48469252a6ab3b8551c27f09aaab7f2d0ef6386))
* enforce path and method prohibitions in model version 2 ([#168](https://github.com/autarchy-ai/starchart/issues/168)) ([72c4c35](https://github.com/autarchy-ai/starchart/commit/72c4c35d5d87dfd11538953cff256ed8467c65b7))
* find Go types that implement an interface ([#242](https://github.com/autarchy-ai/starchart/issues/242)) ([867849f](https://github.com/autarchy-ai/starchart/commit/867849f678c6b7d93cac0babfdd2e88bae6e5292))
* find references to proposed or changed Go declarations ([#184](https://github.com/autarchy-ai/starchart/issues/184)) ([6d54aa0](https://github.com/autarchy-ai/starchart/commit/6d54aa09071c9cddafded8918da711c61252d6c0))
* generate a model from explicit decisions ([#241](https://github.com/autarchy-ai/starchart/issues/241)) ([db54d69](https://github.com/autarchy-ai/starchart/commit/db54d69ff93945a9c1d13b90f9da7d6d6c081e1d))
* give Go import reports for system checks ([#177](https://github.com/autarchy-ai/starchart/issues/177)) ([d320fc1](https://github.com/autarchy-ai/starchart/commit/d320fc10fe0ea127bd36dcfeeb866dd11b2082a3))
* let a layer own the package at the module root ([#231](https://github.com/autarchy-ai/starchart/issues/231)) ([3f5248d](https://github.com/autarchy-ai/starchart/commit/3f5248df2cdcde10b8dfc8f4437f0545c2d049c8))
* measure component package groups and dependency direction ([#237](https://github.com/autarchy-ai/starchart/issues/237)) ([946bbf2](https://github.com/autarchy-ai/starchart/commit/946bbf21a75e04cf1e8ff42ea4d70d9f9abea0c8))
* report component cycles and reject new cycles ([#240](https://github.com/autarchy-ai/starchart/issues/240)) ([cb5b006](https://github.com/autarchy-ai/starchart/commit/cb5b0061d2bcfdf02533ea413a2d50034054cc40))
* report component dependencies that layer permissions prohibit ([#174](https://github.com/autarchy-ai/starchart/issues/174)) ([0c78034](https://github.com/autarchy-ai/starchart/commit/0c78034f82ef33e8a67b4d89542a19b2f13590b6))
* report declared dependencies that the code does not use ([#227](https://github.com/autarchy-ai/starchart/issues/227)) ([6a5446f](https://github.com/autarchy-ai/starchart/commit/6a5446f7fa76ce512ff2ea9a42468740fd7cfb68))
* report incoming and outgoing component dependencies ([#165](https://github.com/autarchy-ai/starchart/issues/165)) ([b914860](https://github.com/autarchy-ai/starchart/commit/b9148605f4c3ab662b743b642624f6fbfe0565c6))
* report packages and import sites for one Go build ([#156](https://github.com/autarchy-ai/starchart/issues/156)) ([30f2457](https://github.com/autarchy-ai/starchart/commit/30f2457311e7dd77e998984b467d0f41d4a63ebc))
* report record and code findings in the same check ([#175](https://github.com/autarchy-ai/starchart/issues/175)) ([1763d80](https://github.com/autarchy-ai/starchart/commit/1763d8019f99fedcac4dbdeee850584a35127fae))
* require a new design number for a structural change ([#176](https://github.com/autarchy-ai/starchart/issues/176)) ([9f77fb4](https://github.com/autarchy-ai/starchart/commit/9f77fb4fa2bebe09e3dd6c099b33a8f5c9bf414b))
* show import site changes in component comparisons ([#239](https://github.com/autarchy-ai/starchart/issues/239)) ([e8c64f0](https://github.com/autarchy-ai/starchart/commit/e8c64f0de98757fcceedbc6dd73a61a0a1c1f7e5))
* show source sites along import paths ([#160](https://github.com/autarchy-ai/starchart/issues/160)) ([c1bc03c](https://github.com/autarchy-ai/starchart/commit/c1bc03c061023cfcff9d6d1647f6e5c9a46fbadf))
* suggest layers and component owners from Go packages ([#163](https://github.com/autarchy-ai/starchart/issues/163)) ([4504cca](https://github.com/autarchy-ai/starchart/commit/4504ccac5906a0d53efe97888530ef4532633c0d))
* supply Python import reports with Grimp ([#169](https://github.com/autarchy-ai/starchart/issues/169)) ([c930ddf](https://github.com/autarchy-ai/starchart/commit/c930ddfa5db6b2921437c1ecc0e810403c2a4872))
* trace changed packages to owners, importers and tests ([#178](https://github.com/autarchy-ai/starchart/issues/178)) ([76f5304](https://github.com/autarchy-ai/starchart/commit/76f5304a43094e7d9da21d970a171ce17e0d4fba))
* trace Go callers and callees across packages ([#236](https://github.com/autarchy-ai/starchart/issues/236)) ([76a46d7](https://github.com/autarchy-ai/starchart/commit/76a46d71b89f01102e0632d4500a1f4ba597fa5a))
* trace Go declarations, references and direct calls ([#161](https://github.com/autarchy-ai/starchart/issues/161)) ([4710dd3](https://github.com/autarchy-ai/starchart/commit/4710dd3a92b0a990fe591569b32b7755fbed6c44))
* trace observed imports and findings in architecture views ([#164](https://github.com/autarchy-ai/starchart/issues/164)) ([7978d94](https://github.com/autarchy-ai/starchart/commit/7978d94b0022b87f021fe02d02ac701a247c3577))
* use the GitHub issue number as the design number ([#171](https://github.com/autarchy-ai/starchart/issues/171)) ([850c4dc](https://github.com/autarchy-ai/starchart/commit/850c4dca90b36344274c416f0c198033f99b0582))
* use version 2 rules, metrics, impact and views in this repository ([#226](https://github.com/autarchy-ai/starchart/issues/226)) ([4f681ea](https://github.com/autarchy-ai/starchart/commit/4f681eab4dcd06e58205378b3c3d0b77585bf5d2))


### Bug Fixes

* accept each valid Go path and symbol in model version 2 ([#188](https://github.com/autarchy-ai/starchart/issues/188)) ([5e62879](https://github.com/autarchy-ai/starchart/commit/5e62879627358dd06ebd47f481844596678ab5d2))
* accept ordinary relative paths in the model and design flags ([#187](https://github.com/autarchy-ai/starchart/issues/187)) ([e6721cb](https://github.com/autarchy-ai/starchart/commit/e6721cb61b7f8a28910a6388c8abf164547bdc04))
* apply the process rules to the schema layer ([#181](https://github.com/autarchy-ai/starchart/issues/181)) ([4581730](https://github.com/autarchy-ai/starchart/commit/45817304c6c94a99a60e092fa4cf61d815eb1702))
* check the field types of design records without a conversion ([#186](https://github.com/autarchy-ai/starchart/issues/186)) ([37257f8](https://github.com/autarchy-ai/starchart/commit/37257f85f17e6358c9c70b7ddb77d54902b0c6ba))
* compare model structures without YAML or list order ([#190](https://github.com/autarchy-ai/starchart/issues/190)) ([1a103dd](https://github.com/autarchy-ai/starchart/commit/1a103ddae9fc600d7f49434f8ee77c9adbf855d4))
* keep checking packages when cgo excludes all files ([#152](https://github.com/autarchy-ai/starchart/issues/152)) ([070e561](https://github.com/autarchy-ai/starchart/commit/070e5617c355ebdbc9bb3030e12f21263148142f))
* keep target-specific symbol uses from shared files ([#195](https://github.com/autarchy-ai/starchart/issues/195)) ([0e87f66](https://github.com/autarchy-ai/starchart/commit/0e87f6697b1eb1390c6e8531121570fbcfc3edf8))
* load Go packages with the toolchain that the module selects ([#232](https://github.com/autarchy-ai/starchart/issues/232)) ([0bbf9a0](https://github.com/autarchy-ai/starchart/commit/0bbf9a0fecab382b6bcabaf1722615c6b3668184))
* propagate command cancellation to Go package loader ([#151](https://github.com/autarchy-ai/starchart/issues/151)) ([2f6d444](https://github.com/autarchy-ai/starchart/commit/2f6d444a7aa84fa8d6fe5ede001a07ae90ffb1c3))
* read complete base design listings before comparing records ([#154](https://github.com/autarchy-ai/starchart/issues/154)) ([1fceb2c](https://github.com/autarchy-ai/starchart/commit/1fceb2cb71f32d0d65f7c801a458df88e42ab029))
* read record delimiters with CRLF or at the end of the file ([#180](https://github.com/autarchy-ai/starchart/issues/180)) ([924615f](https://github.com/autarchy-ai/starchart/commit/924615f55b5c50e0c4ce7b6f9f18a2084c08d75d))
* report consistent physical source positions ([#153](https://github.com/autarchy-ai/starchart/issues/153)) ([f792c41](https://github.com/autarchy-ai/starchart/commit/f792c4176c25bcce70b2d4b0a39f34c5660959c7))
* report physical line numbers for Go source positions ([f792c41](https://github.com/autarchy-ai/starchart/commit/f792c4176c25bcce70b2d4b0a39f34c5660959c7))
* report the Go toolchain and build tags in each inspection ([#229](https://github.com/autarchy-ai/starchart/issues/229)) ([db8e843](https://github.com/autarchy-ai/starchart/commit/db8e84396dd03d3f8e1e030fd828a774cef22f47))
* require visible text in model version 2 ([#189](https://github.com/autarchy-ai/starchart/issues/189)) ([e403172](https://github.com/autarchy-ai/starchart/commit/e403172777e6f58ce9d15fa40b3723a7434a6645))
* run govulncheck with the toolchain that go.mod selects ([#234](https://github.com/autarchy-ai/starchart/issues/234)) ([61dfd8b](https://github.com/autarchy-ai/starchart/commit/61dfd8ba2eec10b8113af7462578cbe9ee262545))


### Performance Improvements

* walk the module one time when loading other Go targets ([#197](https://github.com/autarchy-ai/starchart/issues/197)) ([a203834](https://github.com/autarchy-ai/starchart/commit/a20383419e855c50476b66c57eb9f0e78cd9f9e6))

## [1.1.0](https://github.com/OpenRAE/go-archcheck/compare/v1.0.0...v1.1.0) (2026-11-30)


### Features

* reserve design numbers with GitHub tags ([#39](https://github.com/OpenRAE/go-archcheck/issues/39)) ([1261ebe](https://github.com/OpenRAE/go-archcheck/commit/1261ebe3d0edf02d2473ee51fe953d4be3022d6e))


### Bug Fixes

* check the Go files of each port that a build constraint selects ([#50](https://github.com/OpenRAE/go-archcheck/issues/50)) ([160aae8](https://github.com/OpenRAE/go-archcheck/commit/160aae89bee21d571f5b78dd6befeab943c94331))
* match forbidden functions of the unsafe package by their qualified names ([#99](https://github.com/OpenRAE/go-archcheck/issues/99)) ([2939848](https://github.com/OpenRAE/go-archcheck/commit/2939848c243fd57f5fa1be9e3cc01597fe99aa0a))
* open a back-merge only when main contributes a change to dev ([#100](https://github.com/OpenRAE/go-archcheck/issues/100)) ([52fdde6](https://github.com/OpenRAE/go-archcheck/commit/52fdde6fbe478a51fca825b76ac3f03e5179744f))
* select the files of another port with the effective build settings of the go command ([#104](https://github.com/OpenRAE/go-archcheck/issues/104)) ([c0891df](https://github.com/OpenRAE/go-archcheck/commit/c0891dfa2024880c8e33eecbe78df2c217862bf3))

## 1.0.0 (2026-11-12)


### Features

* check a Go module against its architecture model ([ca646fc](https://github.com/OpenRAE/go-rae-archcheck/commit/ca646fca188b8203a168438e7c58333a71dbf757))
* check a Go module against its architecture model ([b84383c](https://github.com/OpenRAE/go-rae-archcheck/commit/b84383c9c7b67ae1b2f130954814e0bfed389124)), closes [#1](https://github.com/OpenRAE/go-rae-archcheck/issues/1)
* validate the model structure with its JSON schema ([62cb1fc](https://github.com/OpenRAE/go-rae-archcheck/commit/62cb1fc4d6e1241bab41cc36f6637c7678bd6cda))
* validate the model structure with its JSON schema ([89a59bf](https://github.com/OpenRAE/go-rae-archcheck/commit/89a59bf083f1f1b2888cd558c7854c0d7a63081d))
