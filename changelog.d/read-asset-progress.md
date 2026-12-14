### Added

- Add `core.ReadAssetOptions` and `core.Scope.ReadAssetWith` to report byte progress while reading bundled assets (streaming `ReadableStream` chunks on the Web and HarmonyOS, chunk progress on native targets and Android, completion progress on mini programs, and `nsgotest.AssetReader` simulation in headless tests) (#4241 by @oneo-me).
