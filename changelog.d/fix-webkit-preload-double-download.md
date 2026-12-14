### Fixed

- Avoid downloading the compressed WebAssembly module twice on cold WebKit loads by omitting `crossorigin` from same-origin `<link rel="preload" as="fetch">` hints and matching their `no-cors`/`include` fetch options in `nsgo.js` (#4263, #4610).
