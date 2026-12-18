# Verification

With `gh attestation verify` of the GitHub CLI (`gh`), you can verify that an artifact was built from the tag you specify by the release workflow of the reco repository.

## Verify the binary

Verify the binary you downloaded as follows before you run it.

```bash
gh attestation verify reco_0.1.1_linux_amd64 \
  --repo tmknom/reco \
  --signer-workflow tmknom/reco/.github/workflows/release.yml \
  --source-ref refs/tags/v0.1.1 \
  --deny-self-hosted-runners
```

If the command ends with exit code `0`, the verification succeeded. Match the tag in `--source-ref` to the version of the artifact you downloaded.

## Verify the container image

Verify the container image by the reference with a digest written in `container-image.txt` of the same release.

```bash
gh release download v0.1.1 --repo tmknom/reco --pattern container-image.txt
gh attestation verify "oci://$(cat container-image.txt)" \
  --repo tmknom/reco \
  --signer-workflow tmknom/reco/.github/workflows/release.yml \
  --source-ref refs/tags/v0.1.1 \
  --deny-self-hosted-runners
```

If the command ends with exit code `0`, the verification succeeded.

To use the exact image you verified, give `docker run` the reference in `container-image.txt` (in the form `ghcr.io/tmknom/reco@sha256:...`) instead of `ghcr.io/tmknom/reco:v0.1.1`.

## References

- [Release Workflow](../../contributing/release.md): The expected values for `gh attestation verify` (the section on verification by users; written in Japanese)
- [reco releases](https://github.com/tmknom/reco/releases): Where `container-image.txt` is published
