# Signing Plan

`kerminal` ships as an **unsigned** Windows ZIP. This is a deliberate decision,
reviewed 2026-07-28, not an oversight. Unsigned releases must continue to be
labelled as unsigned in `RELEASE_NOTES.md`.

## Decision

Defer code signing until there is either real download volume or revenue.
Buy nothing yet.

Three findings drove this.

**Azure Artifact Signing is unavailable to us.** Microsoft's managed signing
service (formerly "Trusted Signing", renamed to Artifact Signing) is the
cheapest, lowest-friction option — roughly $10/month, no hardware token, with an
official GitHub Action. It is restricted by jurisdiction. Per the
[Artifact Signing FAQ](https://learn.microsoft.com/en-us/azure/artifact-signing/faq):

> For Public Trust certificates, Artifact Signing is currently available to
> organizations in the USA, Canada, the European Union, and the United Kingdom,
> as well as individual developers in the USA and Canada.

The owning entity (1370) is registered in South Africa, which is not on that
list. Artifact Signing is therefore not an option regardless of price.

**An OV certificate would not fix the problem we are trying to fix.** The point
of signing is removing the Windows SmartScreen warning. OV certificates do not
grant reputation on issue; SmartScreen reputation accrues per file hash as
downloads accumulate. Early users would still see the warning. Only an
Extended Validation (EV) certificate grants immediate reputation — and Artifact
Signing explicitly does not and will not issue EV certificates, so even if we
were eligible it could not deliver day-one relief.

**The benefit does not yet exist.** kerminal has no user base. Reputation
cannot accrue without downloads, so paying for OV now buys nothing. Worse,
reputation is bound to the certificate: building it on an OV certificate and
later switching to EV resets it to zero.

## When we do sign, buy EV directly

Skip OV. Going OV first means discarding accumulated reputation at the upgrade.

**A cloud HSM is mandatory, not a preference.** Since June 2023 the CA/Browser
Forum requires code-signing private keys to live on certified hardware. Release
packaging runs on GitHub-hosted `windows-latest` runners, where a physical USB
token cannot be plugged in. Any provider we choose must keep the key in a
CA-managed cloud HSM and sign via API.

Options evaluated (prices approximate, 2026-07-28, verify before purchase):

| Provider | Type | Approx./yr | Notes |
| --- | --- | --- | --- |
| SSL.com eSigner | OV | ~$180 | 240 signatures/yr, `signtool` via eSigner CKA |
| Sectigo cloud signing | OV | ~$219 | cheapest OV entry |
| DigiCert KeyLocker | OV | ~$400 | 1 signer, 1,000 signatures |
| **DigiCert KeyLocker** | **EV** | **~$685** | the day-one SmartScreen option |

Note also that since 1 March 2026 publicly-trusted certificates expire after a
maximum of 460 days (~15 months), so renewal is roughly annual.

## Revisit triggers

Reopen this decision when any of these becomes true:

- downloads reach a volume where SmartScreen friction is measurably costing users
- kerminal is sold or bundled commercially
- a distribution channel requires a signed binary
- the owning entity gains a presence in an Artifact Signing eligible jurisdiction

## Implementation notes for when we sign

Signing is `signtool` (already present on GitHub `windows-latest` runners) or a
provider-specific action.

```powershell
signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 kerminal.exe
signtool verify /pa /v kerminal.exe
```

Requirements specific to this repository:

- **Sign both artifacts** — `kerminal.exe` *and* `gorustterm_core.dll`. The DLL
  is loaded at runtime; an unsigned DLL beside a signed executable defeats the
  purpose.
- **Timestamping (`/tr`) is mandatory.** Without it, signatures become invalid
  when the certificate expires, retroactively breaking already-distributed
  binaries.
- **Ordering in `scripts\package.ps1` matters.** Sign after the `Copy-Item`
  calls that stage the executable and DLL, but *before* the packaged-binary
  verification run and before `Compress-Archive`. The SHA256 is computed from
  the finished archive, so signing after zipping would produce a checksum
  describing an unsigned archive.
- **Add a verification assertion** alongside the existing release-hygiene checks
  (no `.pdb`, `LICENSE` present) so an unsigned artifact fails the build rather
  than shipping quietly.
- Update the package manifest's `distribution` field, currently `unsigned-zip`.

## Interim: what users see

`docs\user-manual.md` documents the workaround in its **Install** section and
lists the lack of signing under **Known Alpha Limits**:

- Right-click the ZIP, open **Properties**, tick **Unblock**, then extract.
  Doing this before extracting avoids per-file prompts afterwards.
- If Windows still warns on launch, choose **More info** then **Run anyway**.
- Verify the download against the published `.sha256` to confirm integrity,
  since an unsigned binary offers no other provenance guarantee.

That last point matters more than usual here: with no signature, the checksum is
the only way a user can confirm they got our build. Keep publishing it.

This is honest about the alpha status that `RELEASE_NOTES.md` already declares.
