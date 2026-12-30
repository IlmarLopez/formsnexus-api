package infra

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsbudgets"
	"github.com/aws/jsii-runtime-go"
)

// monthlyBudgetUSD is the monthly cost that triggers an alert.
const monthlyBudgetUSD = 5

// addBudget emails the owner when the environment's monthly cost goes over
// monthlyBudgetUSD. It does not stop any resource.
func addBudget(stack awscdk.Stack, cfg Config) {
	// Other apps share the dev account, so its budget only counts the resources
	// tagged as ours. The tag must be active as a cost allocation tag; until
	// then this budget sees no costs.
	var filters any
	if cfg.Environment == Dev {
		filters = map[string]any{"TagKeyValue": []string{"user:app$" + appName}}
	}

	awsbudgets.NewCfnBudget(stack, jsii.String("Budget"), &awsbudgets.CfnBudgetProps{
		Budget: &awsbudgets.CfnBudget_BudgetDataProperty{
			BudgetName: jsii.String(cfg.Environment.ResourceName("budget")),
			BudgetType: jsii.String("COST"),
			TimeUnit:   jsii.String("MONTHLY"),
			BudgetLimit: &awsbudgets.CfnBudget_SpendProperty{
				Amount: jsii.Number(monthlyBudgetUSD),
				Unit:   jsii.String("USD"),
			},
			CostFilters: filters,
		},
		NotificationsWithSubscribers: &[]*awsbudgets.CfnBudget_NotificationWithSubscribersProperty{{
			Notification: &awsbudgets.CfnBudget_NotificationProperty{
				NotificationType:   jsii.String("ACTUAL"),
				ComparisonOperator: jsii.String("GREATER_THAN"),
				Threshold:          jsii.Number(100),
				ThresholdType:      jsii.String("PERCENTAGE"),
			},
			Subscribers: &[]*awsbudgets.CfnBudget_SubscriberProperty{{
				SubscriptionType: jsii.String("EMAIL"),
				Address:          jsii.String(cfg.AlertEmail),
			}},
		}},
	})
}
