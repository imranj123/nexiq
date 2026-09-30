package storage

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
)

// defaultCredentials is the SDK's default chain: environment, web identity
// (EKS IRSA and other workload identity), shared files, instance role.
func defaultCredentials() (aws.CredentialsProvider, error) {
	c, err := awsconfig.LoadDefaultConfig(context.Background())
	if err != nil {
		return nil, err
	}
	return c.Credentials, nil
}
