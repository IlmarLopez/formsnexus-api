package infra

import (
	"fmt"
	"net/mail"
)

// Environment is a separate deployment of FormsNexus, with its own AWS account,
// region and resources.
type Environment string

// The environments that can be deployed.
const (
	Dev  Environment = "dev"
	Prod Environment = "prod"
)

// ParseEnvironment returns the environment called name.
func ParseEnvironment(name string) (Environment, error) {
	switch env := Environment(name); env {
	case Dev, Prod:
		return env, nil
	}
	return "", fmt.Errorf("infra: unknown environment %q: use dev or prod", name)
}

// Region returns the AWS region that hosts the environment.
func (e Environment) Region() string {
	if e == Prod {
		return "us-east-1"
	}
	return "us-west-2"
}

// ResourceName returns the name of an AWS resource in the environment, such as
// formsnexus-api-dev.
func (e Environment) ResourceName(base string) string {
	return "formsnexus-" + base + "-" + string(e)
}

// Config holds the values that change from one deployment to another.
type Config struct {
	Environment Environment

	// Account is the AWS account ID. If empty, the CDK CLI decides it when
	// deploying.
	Account string

	// AlertEmail receives the budget alerts.
	AlertEmail string
}

func (c Config) validate() error {
	if _, err := ParseEnvironment(string(c.Environment)); err != nil {
		return err
	}
	// Comparing the result rejects forms such as "Ana <ana@example.com>".
	addr, err := mail.ParseAddress(c.AlertEmail)
	if err != nil || addr.Address != c.AlertEmail {
		return fmt.Errorf("infra: invalid alert email %q: set FORMSNEXUS_ALERT_EMAIL", c.AlertEmail)
	}
	return nil
}
