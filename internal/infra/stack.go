// Package infra defines the AWS resources of FormsNexus with the CDK.
package infra

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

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
		Tags:        &map[string]*string{"environment": jsii.String(string(cfg.Environment))},
	})

	// A budget covers the whole account, so a second one would only repeat the
	// alert.
	if cfg.Environment == Prod {
		addBudget(stack, cfg)
	}
	return stack, nil
}
