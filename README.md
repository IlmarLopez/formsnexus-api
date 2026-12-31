# FormsNexus API

A minimal, open source form backend for static sites. Point your `<form>` at the
API and every message arrives in your inbox.

> **Status:** early development. There is nothing to deploy yet.

It is written in Go and runs on AWS Lambda, DynamoDB and SES, defined with the
AWS CDK. It only uses services that charge per use.

## Development

You need:

- [Go](https://go.dev/dl/), the version in `go.mod`
- [Node.js](https://nodejs.org/), which the AWS CDK needs to run
- [golangci-lint](https://golangci-lint.run/docs/welcome/install/), the version
  in `.golangci-lint-version`

Then:

```sh
cp .env.example .env
make -j4 check
```

`make check` generates the mocks, verifies the format, runs the linters and the
tests, and synthesizes the CloudFormation templates. It does not need an AWS
account. The first run is slow because it compiles the CDK.

## API

[`openapi.yaml`](openapi.yaml) is the contract. Any change in the API updates it
in the same commit.

## Configuration

Settings are environment variables. `make` reads them from `.env`.

| Variable | Description |
|---|---|
| `FORMSNEXUS_ALERT_EMAIL` | Receives an alert when an environment costs more than 5 USD in a month |

## Environments

| | `dev` | `prod` |
|---|---|---|
| Branch | `dev` | `main` |
| AWS account | can be shared with other apps | its own |
| Region | `us-west-2` | `us-east-1` |

Named resources end with their environment, such as `formsnexus-api-dev`. Every
resource that supports tags has the tags `app` and `environment`.

The `dev` budget only counts resources with the tag `app: formsnexus`. After the
first deployment, activate `app` as a
[cost allocation tag](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/activating-tags.html)
in the Billing console. If the account belongs to an organization, do it from
the management account. Until then, the `dev` budget sees no costs and sends no
alerts.

## License

[Apache-2.0](LICENSE). The FormsNexus name and logo are not covered by the
license.
