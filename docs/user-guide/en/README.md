# reco User Guide

[日本語](../ja/README.md)

reco is a CLI that declares GitHub repository settings in YAML, shows the difference from the current settings, and changes them after your approval. This guide explains how to use reco. It is written for people who own several repositories under a personal GitHub account and are reasonably familiar with the items on the repository settings page.

## Choose by goal

If you are new to reco, read these three documents in order.

| Goal | Document |
|---|---|
| Learn what reco can do and whether it handles the settings you want to manage | [Overview](overview.md) |
| Install reco | [Installation](installation.md) |
| Try reco with one setting | [Getting Started](getting-started.md) |

Look things up in these documents as you use reco.

| Goal | Document |
|---|---|
| Learn how to write the settings you want to manage in the configuration file | [Configuration](configuration.md) |
| Look up the keys and values the configuration file accepts, and the matching items on the GitHub settings page | [Configuration Reference](configuration-reference.md) |
| Look up how to use the commands and their options | [Commands](commands.md) |
| Learn what to do after an error, or after `apply` stopped partway | [Troubleshooting](troubleshooting.md) |

Read these documents when you need them.

| Goal | Document |
|---|---|
| Run reco with a token other than the GitHub CLI token, or learn the role and permissions the token needs | [Authentication](authentication.md) |
| Add repositories, check regularly, restore a changed value, stop managing a setting, or run reco from scripts and CI | [Operations](operations.md) |
| Learn how reco keeps changes safe | [Safety](safety.md) |
| Verify that an artifact you downloaded was built by reco's release workflow | [Verification](verification.md) |
