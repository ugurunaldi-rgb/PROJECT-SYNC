package connections

import (
	"context"
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// kmsContext binds wrapped keys to this use; KMS refuses to unwrap them under
// another context, and it shows in the customer's CloudTrail.
var kmsContext = map[string]string{"app": "project-sync", "purpose": "client-side-encryption"}

// awsKMS wraps key material with a customer-managed AWS KMS key.
type awsKMS struct {
	client *kms.Client
	keyID  string
}

func (k *awsKMS) Wrap(ctx context.Context, p []byte) ([]byte, error) {
	out, err := k.client.Encrypt(ctx, &kms.EncryptInput{KeyId: aws.String(k.keyID), Plaintext: p, EncryptionContext: kmsContext})
	if err != nil {
		return nil, err
	}
	return out.CiphertextBlob, nil
}

func (k *awsKMS) Unwrap(ctx context.Context, w []byte) ([]byte, error) {
	out, err := k.client.Decrypt(ctx, &kms.DecryptInput{KeyId: aws.String(k.keyID), CiphertextBlob: w, EncryptionContext: kmsContext})
	if err != nil {
		return nil, err
	}
	return out.Plaintext, nil
}

// validKMSKey accepts a KMS key or alias ARN.
func validKMSKey(arn string) error {
	if !strings.HasPrefix(arn, "arn:aws") || !(strings.Contains(arn, ":key/") || strings.Contains(arn, ":alias/")) {
		return errors.New("kms_key_arn must be a KMS key or alias ARN (arn:aws:kms:REGION:ACCOUNT:key/ID)")
	}
	return nil
}

// kmsRegion is the region part of a KMS ARN.
func kmsRegion(arn string) string {
	if p := strings.Split(arn, ":"); len(p) > 3 {
		return p[3]
	}
	return ""
}

// newAWSKMS builds the wrapper for meta (kms_key_arn, optional role_arn and
// external_id) with optional static base credentials.
func (m *Manager) newAWSKMS(ctx context.Context, meta map[string]string, sec Secret) (*awsKMS, error) {
	opts := []func(*config.LoadOptions) error{config.WithRegion(kmsRegion(meta["kms_key_arn"]))}
	if sec.AccessKeyID != "" {
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(sec.AccessKeyID, sec.SecretAccessKey, "")))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	if role := meta["role_arn"]; role != "" {
		p := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), role, func(o *stscreds.AssumeRoleOptions) {
			if id := meta["external_id"]; id != "" {
				o.ExternalID = aws.String(id)
			}
			o.RoleSessionName = "project-sync"
		})
		cfg.Credentials = aws.NewCredentialsCache(p)
	}
	return &awsKMS{keyID: meta["kms_key_arn"], client: kms.NewFromConfig(cfg, func(o *kms.Options) {
		if m.KMSEndpoint != "" {
			o.BaseEndpoint = aws.String(m.KMSEndpoint)
		}
	})}, nil
}
