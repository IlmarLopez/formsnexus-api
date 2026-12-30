// Package infra defines the AWS resources of FormsNexus with the CDK.
package infra

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

// appName is the value of the app tag, which tells apart the costs of the apps
// that share an AWS account.
const appName = "formsnexus"

// NewStack adds to scope the stack that holds every resource of the environment
// in cfg.
func NewStack(scope constructs.Construct, cfg Config) (awscdk.Stack, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	env := &awscdk.Environment{Region: jsii.String(cfg.Environment.Region())}
	if cfg.Account != "" {
		env.Account = jsii.String(cfg.Account)
	}
	name := "formsnexus-" + string(cfg.Environment)
	stack := awscdk.NewStack(scope, jsii.String(name), &awscdk.StackProps{
		Env:         env,
		Description: jsii.String("FormsNexus API, " + string(cfg.Environment) + " environment"),
		Tags: &map[string]*string{
			"app":         jsii.String(appName),
			"environment": jsii.String(string(cfg.Environment)),
		},
	})

	addBudget(stack, cfg)
	return stack, nil
}
