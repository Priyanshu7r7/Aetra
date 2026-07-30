package service

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3Service handles uploading compliance certificates to AWS S3 / Cloudflare R2
type S3Service struct {
	client *s3.Client
	bucket string
}

// NewS3Service initializes the S3 client if credentials are provided in the environment.
// Returns nil if no AWS config is present.
func NewS3Service() *S3Service {
	bucket := os.Getenv("AWS_S3_BUCKET")
	if bucket == "" {
		return nil
	}

	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		log.Printf("[S3] Failed to load AWS config: %v", err)
		return nil
	}

	client := s3.NewFromConfig(cfg)
	return &S3Service{
		client: client,
		bucket: bucket,
	}
}

// UploadCertificate uploads a PDF to S3 with AES256 Server-Side Encryption
func (s *S3Service) UploadCertificate(certID string, pdfBytes []byte) (string, error) {
	if s == nil || s.client == nil {
		return "", fmt.Errorf("S3 is not configured")
	}

	key := fmt.Sprintf("compliance_certificates/%s.pdf", certID)

	_, err := s.client.PutObject(context.TODO(), &s3.PutObjectInput{
		Bucket:               aws.String(s.bucket),
		Key:                  aws.String(key),
		Body:                 bytes.NewReader(pdfBytes),
		ContentType:          aws.String("application/pdf"),
		ServerSideEncryption: types.ServerSideEncryptionAes256, // Enforce GDPR Encryption at rest
	})

	if err != nil {
		return "", err
	}

	// For S3 without custom domains:
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	url := fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucket, region, key)

	return url, nil
}
