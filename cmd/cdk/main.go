// Command cdk synthesizes the CloudFormation template of one FormsNexus
// environment. The CDK CLI runs it; choose the environment with -c env=dev or
// -c env=prod.
package main

import (
	"fmt"
	"os"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/jsii-runtime-go"

	"github.com/IlmarLopez/formsnexus-api/internal/infra"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	defer jsii.Close()

	app := awscdk.NewApp(nil)

	// A missing value yields an empty name, which ParseEnvironment rejects.
	name, _ := app.Node().TryGetContext(jsii.String("env")).(string)
	env, err := infra.ParseEnvironment(name)
	if err != nil {
		return err
	}

	_, err = infra.NewStack(app, infra.Config{
		Environment: env,
		Account:     os.Getenv("CDK_DEFAULT_ACCOUNT"),
		AlertEmail:  os.Getenv("FORMSNEXUS_ALERT_EMAIL"),
	})
	if err != nil {
		return err
	}

	app.Synth(nil)
	return nil
}
