<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="Cashflut" height="48">
  </picture>
</h1>

**Self-hosted finance overview for your bank accounts and your household**

[![License](https://img.shields.io/badge/license-Elastic--2.0-00656e?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/cashflut/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/cashflut/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/cashflut?label=scorecard&style=flat-square&labelColor=24292f&color=00656e)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/cashflut)

**[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="apps/landing/public/app-en-US-dark.png">
  <img src="apps/landing/public/app-en-US-light.png" alt="Cashflut Accounts showing balances and household shares">
</picture>

</div>

---

## ✨ What it is

Cashflut is a self-hosted, source available finance overview for people you admit by email address. Each person connects their banks with an own [Enable Banking](https://enablebanking.com/) application and sees accounts, balances and transactions. A household shows the accounts its members assign to it, with a share per member.

## 🚀 Run it locally

You need Git and Docker or Podman with Compose. For Podman, replace `docker compose` with `podman compose` in every command.

**Use this setup only on your own machine.** The sign-in and bank stubs accept every request. Compose uses fixed development passwords and an encryption key of zeros.

```sh
git clone https://github.com/ostendorf-cloud/cashflut.git
cd cashflut
docker compose --profile app up --build --detach
```

Open <http://localhost:3000> and choose **Sign in with Stub**. The stub signs you in as `user@example.com`. The API listens at `http://localhost:8080`. You can read the documentation at <http://localhost:3100> and visit the landing page at <http://localhost:3200>.

[Getting started](docs/01.getting-started/1.run-cashflut.md) explains how to connect the stub bank and sign in as a second person.

### Stop or reset Cashflut

Run this command to stop the services and keep your data.

```sh
docker compose --profile app down
```

**The following command deletes the local database and all uploaded files.** Run it only if you want to start over.

```sh
docker compose --profile app down --volumes
```

## ☸️ Install with Helm

A release has signed images for amd64 and arm64 and a Helm chart as OCI. The guide [Install with Helm](docs/01.getting-started/2.install-with-helm.md) has the steps.

## 📚 Documentation

The documentation is in [docs/](docs/01.getting-started/1.run-cashflut.md) and in German in [docs/de/](docs/de/01.getting-started/1.run-cashflut.md).

## 🛠️ Development

See [CONTRIBUTING.md](CONTRIBUTING.md) for setup, live reload and checks.

## 📄 License

[Elastic License 2.0](LICENSE). The legal texts of the landing page are not part of it: [NOTICE](NOTICE).
