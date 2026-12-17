# Contributing to Phone Mic

Small fixes, browser compatibility reports, hardware tests and translations
are welcome. For a feature that changes pairing, adds a driver or changes
network access, describe the use case in an issue before a large rewrite.

1. Start a branch from main and keep the change focused.
2. Run the checks for your platform in [Development](docs/build.md).
   Include one test that would have caught a bug you fix. For an OS-specific
   change, list what you actually tested and what still needs hardware.
3. Use synthetic audio, test-only QR codes and documentation IPs in examples.
   Keep credentials, local paths, recordings and generated installers out of Git.
4. Open a pull request explaining the change and its impact on current users.
   Include the affected platform and any permissions it needs. For visual
   changes, use a sanitized screenshot with no usable pairing information.

Use the [security policy](SECURITY.md) for private reports. Be considerate
and focus reviews on changes and evidence. Contributions are offered under
[GPL-3.0-only](LICENSE). Keep upstream notices intact. When modifying the
Mac driver, preserve the upstream snapshot and record changes in the patch,
configuration or build script.
