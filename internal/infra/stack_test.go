package infra

import (
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/assertions"
	"github.com/aws/jsii-runtime-go"
)

func newTestStack(t *testing.T, env Environment) awscdk.Stack {
	t.Helper()
	stack, err := NewStack(awscdk.NewApp(nil), Config{Environment: env, AlertEmail: "ana@example.com"})
	if err != nil {
		t.Fatalf("NewStack: %v", err)
	}
	return stack
}

func TestNewStack(t *testing.T) {
	tests := []struct {
		env    Environment
		name   string
		region string
	}{
		{Dev, "formsnexus-dev", "us-west-2"},
		{Prod, "formsnexus-prod", "us-east-1"},
	}
	for _, tt := range tests {
		t.Run(string(tt.env), func(t *testing.T) {
			stack := newTestStack(t, tt.env)
			if got := *stack.StackName(); got != tt.name {
				t.Errorf("stack name = %q, want %q", got, tt.name)
			}
			if got := *stack.Region(); got != tt.region {
				t.Errorf("region = %q, want %q", got, tt.region)
			}
			tags := *stack.Tags().TagValues()
			for key, want := range map[string]string{"app": "formsnexus", "environment": string(tt.env)} {
				if got := tags[key]; got == nil || *got != want {
					t.Errorf("tag %s = %v, want %q", key, got, want)
				}
			}
		})
	}
}

func TestNewStackInvalidConfig(t *testing.T) {
	if _, err := NewStack(awscdk.NewApp(nil), Config{}); err == nil {
		t.Error("NewStack with an empty Config succeeded, want an error")
	}
}

func TestBudget(t *testing.T) {
	tests := []struct {
		env     Environment
		name    string
		filters any
	}{
		// The dev account is shared, so only our own costs count.
		{Dev, "formsnexus-budget-dev", map[string]any{"TagKeyValue": []any{"user:app$formsnexus"}}},
		{Prod, "formsnexus-budget-prod", assertions.Match_Absent()},
	}
	for _, tt := range tests {
		t.Run(string(tt.env), func(t *testing.T) {
			template := assertions.Template_FromStack(newTestStack(t, tt.env), nil)
			template.ResourceCountIs(jsii.String("AWS::Budgets::Budget"), jsii.Number(1))
			template.HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]any{
				"Budget": map[string]any{
					"BudgetName":  tt.name,
					"BudgetType":  "COST",
					"TimeUnit":    "MONTHLY",
					"BudgetLimit": map[string]any{"Amount": 5, "Unit": "USD"},
					"CostFilters": tt.filters,
				},
				"NotificationsWithSubscribers": []any{map[string]any{
					"Notification": map[string]any{
						"NotificationType":   "ACTUAL",
						"ComparisonOperator": "GREATER_THAN",
						"Threshold":          100,
						"ThresholdType":      "PERCENTAGE",
					},
					"Subscribers": []any{map[string]any{
						"SubscriptionType": "EMAIL",
						"Address":          "ana@example.com",
					}},
				}},
			})
		})
	}
}
