### Fixed

- Treat condition-less WGSL `for` loops without a targeting `break` like `loop` in return-path analysis and emit unconditional loops across MSL, GLSL, HLSL, and WGSL backends (#4590).
