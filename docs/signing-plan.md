# Signing Plan

`kerminal alpha.1` ships as an unsigned Windows ZIP.

Code signing is intentionally deferred until the app reaches a broader public
alpha. Before that release, the project should:

- choose an Authenticode code-signing certificate provider
- sign `kerminal.exe` and `gorustterm_core.dll`
- timestamp signatures during CI packaging
- verify signatures before creating the release ZIP
- document expected Windows SmartScreen behavior

Unsigned alpha ZIPs must be labeled as unsigned in release notes.
