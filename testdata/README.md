# Reference results

`reference.json` was captured with the embedded readings model and the original
Mecari web demo core at `b4318e17e7324275c690480b051b66405d36da92`, before applying
`wasm/no-diagnostics.patch`. The same C ABI JSON wrapper and wazero were used.
These fixtures check that removing diagnostics preserves the exposed results;
they are not an independent accuracy evaluation or a native C++ reference.
